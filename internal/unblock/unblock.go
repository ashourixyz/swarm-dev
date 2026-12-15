// Package unblock holds the rules of bin/lib/board.sh's unblock and unblock_startable, with the
// readers they call: stacked_on (bin/lib/merge.sh), open_pr, build_exists, story_base and
// clash_parent. The binary's unblock entry (cmd/swarm/unblock.go) runs Unblock and Startable, and
// its _reader forms open-pr, build-exists and clash-parent (cmd/swarm/reader_unblock.go) run OpenPR,
// BuildExists and ClashParent for bash's callers. Its _reader form parent-branch
// (cmd/swarm/reader_open_pr.go) runs ParentBranch for stack_start (bin/lib/build.sh): the PR and
// branch a stacked story starts on for each parent.
//
// The board is read through internal/frontmatter's Reader, its graph through internal/graph, and the
// stories unblock visits come from internal/unblockscan's Scan, as bash's loop takes them from the
// binary's _unblock-scan. git runs through iface.Repo, gh through iface.CodeHost, each bounded by
// Board.Wait (bash's UNBLOCK_WAIT, which the caller passes in, so no SWARM_ name is read here). gh is
// cut at Board.Ctx's deadline, the walk's own (UNBLOCK_SECONDS); the caller gives a Repo that cuts git
// there too. Once that deadline has passed, the walk stops at its next step with ErrStopped, before
// any state write it has not begun, and Board.At has last been told where it was.
//
// What this package does not own comes in as funcs the caller gives: Set (state_set), and next's
// board_ready, last_event and worktree_for, which have no Go package of their own yet. The epic
// port-next adds them (its stories next-ready-go, next-story-reads-go and next-epic-reads-go); the
// caller then passes those.
//
// A front-matter read that fails stops the walk with its error, where bash prints the error and reads
// no value. A git or gh run that fails, or passes its bound, is a no, as bash reads one.
//
// Each front-matter key is written out where it is read, so tests/port_fields_test.sh finds the
// reader that docs/port/fields.tsv names.
package unblock

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
	"github.com/redscaresu/swarm-dev/internal/unblockscan"
)

// The board's folders and the item files' suffix, as bin/lib/board.sh names them.
const (
	storiesDir  = "/stories/"
	epicsDir    = "/epics/"
	itemSuffix  = ".md"
	stateFolder = "/.swarm/board-state/stories" // BOARD_STATE_DIR/stories, under the project
)

// The statuses the rules compare against; heldStatus is _clashes' status for a story with a held_by:.
const (
	statusBlocked = "blocked"
	statusReady   = "ready"
	statusReview  = "review"
	heldStatus    = "held"
)

// The words of unblock_startable's argument and of board_ready's epic column.
const (
	Backlog = "--backlog" // unblock_startable's form for the stories with no epic
	noEpic  = "-"         // board_ready's epic column for a story with no epic
)

// What the lines and the event say.
const (
	eventCommand  = "unblock"
	readyPrefix   = "ready: "
	startPrefix   = "startable: "
	stackedPrefix = "stacked on "
	baseUnknown   = "<base>" // story_base's answer when the base cannot be told
	// reopenedEvent is last_event's answer when reconcile reopened a story whose PR closed unmerged.
	reopenedEvent = "reconcile\tok (reopened)"
)

// The git and gh words open_pr and build_exists run.
const (
	storyBranch = "story/"
	headsRef    = "refs/heads/"
	originName  = "origin"
	originRef   = "refs/remotes/origin/" // where the last fetch left origin's branches
	prURLFilter = ".[0].url // empty"
)

// listSep is what bash's unquoted for splits a slug list at: IFS's space, tab and newline.
const listSep = " \t\n"

// ErrStopped is the walk's error once Ctx's deadline has passed: bash's unblock_stop, whose line the
// caller prints, naming the last place At was given.
var ErrStopped = errors.New("unblock: the walk's deadline passed")

// What At is told while the walk reads the whole board, as bash's UNBLOCK_AT names it.
const (
	atScan  = "the board (its scan)"
	atHolds = "the lead's holds (events.tsv)"
	atReady = "the board (board_ready)"
)

// Stack is stacked_on's answer.
type Stack int

// The three answers StackedOn gives, as stacked_on's exit codes 0, 1 and 2.
const (
	Stacked    Stack = iota // the story can start on its open deps
	NotStacked              // it cannot: it waits
	BuildThere              // only a build already there (its worktree, story/<slug> or origin's) is in the way
)

// Ready is one board_ready line: a story next would build now whose build has not started, and its
// epic, or "-" for none.
type Ready struct {
	Slug, Epic string
}

// Board is what the rules read and run. Reader names the board and project and reads through its
// Store; ReposDir is the repos_dir setting, Branches the base_branches setting and StackOnClash the
// stack_on_clash setting being on. Wait bounds each git and gh run (UNBLOCK_WAIT). Out gets the lines,
// Events the unblock lines, with the time Now gives.
type Board struct {
	Reader       frontmatter.Reader
	Repo         iface.Repo
	Host         iface.CodeHost
	ReposDir     string
	Branches     string
	StackOnClash bool
	Wait         time.Duration
	Out          io.Writer
	Events       *events.Appender
	Now          func() time.Time
	// Set is state_set <story> <key> <value>...: it writes every key it is given in one write.
	Set func(story string, pairs ...string) error
	// WorktreeFor is worktree_for <repo-dir> <slug>: the folder a story's build checks out to.
	WorktreeFor func(repoDir, slug string) string
	// BoardReady is board_ready, read after Unblock's writes.
	BoardReady func() ([]Ready, error)
	// LastEvent is last_event <slug>: the command and outcome of its last events.tsv line, tab-separated.
	LastEvent func(slug string) (string, error)
	// Ctx bounds the walk: each gh and git run ends at its deadline, if it has one, and the walk
	// stops with ErrStopped at its next step once Ctx is done. nil is context.Background().
	Ctx context.Context
	// At is told what the walk reads now, a story file or the board, as bash's UNBLOCK_AT was set;
	// nil tells nobody.
	At func(what string)
}

// Unblock is unblock: each blocked story Scan names, read again in case another agent moved it since,
// is readied when every dep is closed, or when StackedOn lets it start on its open ones. One that only
// a build already there keeps from it gets a `not stacked:` line instead. A story with held_by: keeps
// it while its worktree is there, and its line says to merge the base in and review it again; with the
// worktree gone, held_by: and prs: go with the same write. For each story it readies it calls Set once
// with every key, logs `unblock <slug>` and prints `ready: <slug>`, with why in brackets, in that order.
// An event that cannot be logged is dropped, as record_event drops it. A read or a Set that fails
// stops it with that error.
//
// Once Ctx is done it stops with ErrStopped before its next story, after a read it cut short and
// after a Set, which it never cuts.
func (b Board) Unblock() error {
	g := graph.Graph{Reader: b.Reader, Repo: b.Repo}
	b.at(atScan)
	rows, err := unblockscan.Scan(unblockscan.Board{Reader: b.Reader, Planned: g.EpicPlanned})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := b.stopped(); err != nil {
			return err
		}
		b.at(b.storyFile(row.Slug))
		if err := b.visit(row); err != nil {
			return err
		}
	}
	return nil
}

// visit is unblock's loop body for one story Scan names.
func (b Board) visit(row unblockscan.Row) error {
	story := b.storyFile(row.Slug)
	status, err := b.fm(story, "status")
	if err != nil || status != statusBlocked {
		return err
	}
	var pairs []string
	why := ""
	held, err := b.getFM(story, "held_by")
	switch {
	case err != nil:
		return err
	case row.Open != "":
		on, st, err := b.StackedOn(story, row.Open)
		if err != nil {
			return err
		}
		if err := b.stopped(); err != nil {
			return err // a cut read is no answer, so it says nothing of the story
		}
		if st == BuildThere {
			b.say("not stacked: " + row.Slug + " (its worktree or " + storyBranch + row.Slug + " is already there, so it cannot start on " +
				row.Open + "; remove them, or let it wait until they merge)")
		}
		if st != Stacked {
			return nil
		}
		why = stackedPrefix + on
	case held != "":
		if src, err := b.repoDir(story); err == nil && b.isDir(b.WorktreeFor(src, row.Slug)) {
			why = "held: merge origin/" + b.StoryBase(story) + ", review again"
		} else {
			pairs = []string{"held_by", "", "prs", ""}
		}
	}
	if err := b.stopped(); err != nil {
		return err // a read past the deadline (the base read) is no answer to write on
	}
	if err := b.Set(story, append(pairs, "status", statusReady)...); err != nil {
		return err
	}
	if err := b.stopped(); err != nil {
		return err // the write is done, and the deadline passed during it: no event and no line
	}
	_ = b.Events.Append(b.Now(), eventCommand, row.Slug, "")
	if why != "" {
		why = " (" + why + ")"
	}
	b.say(readyPrefix + row.Slug + why)
	return nil
}

// Startable is unblock_startable <want>: Unblock, then a `startable: <slug>` line for each story
// BoardReady names of epic <want>, or with no epic for Backlog, whether or not Unblock readied it. An
// epic with no file has finished, so after Unblock nothing is. A story under the lead's hold is never
// printed. A line ends (stacked on <parents>) while depends_on has open stories, or, with none, for
// the one story ClashParent names; and (its PR <url> was closed unmerged) when the story's last event
// is reconcile's reopen. A story not reopened whose build another machine started (StartedElsewhere)
// gets ElsewhereLine in place of its startable line, so no conductor builds it afresh over that build.
// An events.tsv that is there but cannot be read stops it before any line. Once Ctx is done it stops with ErrStopped, as Unblock does, before its next story.
func (b Board) Startable(want string) error {
	if err := b.Unblock(); err != nil {
		return err
	}
	epic := want
	if want == Backlog {
		epic = noEpic
	} else if !b.Reader.Store.IsFile(b.Reader.Board + epicsDir + want + itemSuffix) {
		return nil
	}
	b.at(atHolds)
	log := b.Reader.ProjectDir + "/" + events.LogFile
	data, err := b.Reader.Store.ReadFile(log)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New("unblock: the lead's holds in " + log + " could not be read, so no story is printed startable")
	}
	held := map[string]bool{}
	for _, h := range hold.Leads(data) {
		held[h.Slug] = true
	}
	b.at(atReady)
	ready, err := b.BoardReady()
	if err != nil {
		return err
	}
	for _, r := range ready {
		if r.Epic != epic || held[r.Slug] {
			continue
		}
		if err := b.stopped(); err != nil {
			return err
		}
		b.at(b.storyFile(r.Slug))
		line, err := b.startLine(r.Slug)
		if err != nil {
			return err
		}
		if err := b.stopped(); err != nil {
			return err // a read it cut gives no bracket to trust
		}
		b.say(line)
	}
	return nil
}

// startLine is Startable's line for one story: startable, with its bracket, or, when the story was not
// reopened and StartedElsewhere holds in its repo, the started elsewhere line in its place.
func (b Board) startLine(slug string) (string, error) {
	f := b.storyFile(slug)
	last, err := b.LastEvent(slug)
	if err != nil {
		return "", err
	}
	if last != reopenedEvent {
		if src, err := b.repoDir(f); err == nil && b.StartedElsewhere(src, slug) {
			return ElsewhereLine(slug), nil
		}
	}
	why, err := b.startWhy(f, last)
	return startPrefix + slug + why, err
}

// ElsewhereLine is what a caller says for a story StartedElsewhere holds for, starting nothing.
func ElsewhereLine(slug string) string {
	return "started elsewhere: " + originName + "/" + storyBranch + slug + " has no worktree here"
}

// startWhy is a startable line's bracket for story file f, whose last event is last, with its leading
// space, or "" for none.
func (b Board) startWhy(f, last string) (string, error) {
	open, err := graph.Graph{Reader: b.Reader, Repo: b.Repo}.OpenParents(f)
	if err != nil {
		return "", err
	}
	if open == "" {
		if open, err = b.ClashParent(f); err != nil {
			return "", err
		}
	}
	why := ""
	if open != "" {
		why = stackedPrefix + open
	}
	if last == reopenedEvent {
		raw, _, err := b.Reader.FM(f, "prs")
		if err != nil {
			return "", err
		}
		why = "its PR" + spaced(string(raw)) + " was closed unmerged"
	}
	if why == "" {
		return "", nil
	}
	return " (" + why + ")", nil
}

// spaced is `sed 's/^./ &/'` over fm's output in a $( ): a space before each line that is not empty,
// the trailing newlines gone.
func spaced(raw string) string {
	lines := strings.Split(raw, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = " " + l
		}
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// StackedOn is stacked_on <story> <open>: Stacked with <open> when the story can start on them, each
// a story in the story's own repo, ready or in review, with an open PR (review's prs:, else OpenPR).
// NotStacked otherwise, a gh failure too, and for a story with held_by:, which waits until its parents
// finish. BuildThere when only a build already there (BuildExists) is in the way.
func (b Board) StackedOn(story, open string) (string, Stack, error) {
	held, err := b.getFM(story, "held_by")
	if err != nil || held != "" {
		return "", NotStacked, err
	}
	src, err := b.repoDir(story)
	if err != nil {
		return "", NotStacked, nil
	}
	for _, p := range strings.FieldsFunc(open, isSep) {
		f := b.storyFile(p)
		if !b.Reader.Store.IsFile(f) {
			return "", NotStacked, nil
		}
		if psrc, err := b.repoDir(f); err != nil || psrc != src {
			return "", NotStacked, nil
		}
		status, err := b.fm(f, "status")
		if err != nil {
			return "", NotStacked, err
		}
		switch status {
		case statusReview:
			prs, err := b.fm(f, "prs")
			if err != nil {
				return "", NotStacked, err
			}
			if prs != "" {
				continue
			}
		case statusReady:
		default:
			return "", NotStacked, nil
		}
		if _, ok := b.OpenPR(src, p); !ok {
			return "", NotStacked, nil
		}
	}
	if b.BuildExists(src, slugOf(story)) {
		return "", BuildThere, nil
	}
	return open, Stacked, nil
}

// ClashParent is clash_parent <story>: with StackOnClash, the one story a ready <story> starts stacked
// on in place of waiting for it to merge, or "". That is when <story> has no open deps, no held_by: and
// no build yet, and of the stories whose touches clash with its own (touchesrows.Clashes) exactly one
// is running: in review, held, or ready with its build started in its own repo, one whose repo cannot
// be found counting as started. StackedOn must then let it start on that one. A board the clash read
// cannot read gives "", as a failing _clashes does.
func (b Board) ClashParent(story string) (string, error) {
	if !b.StackOnClash {
		return "", nil
	}
	deps, err := graph.StoryDeps(b.Reader, story)
	if err != nil {
		return "", err
	}
	open, err := graph.Graph{Reader: b.Reader, Repo: b.Repo}.OpenDeps(deps)
	if err != nil || open != "" {
		return "", err
	}
	held, err := b.getFM(story, "held_by")
	if err != nil || held != "" {
		return "", err
	}
	if _, err := b.repoDir(story); err != nil {
		return "", nil
	}
	tb := touchesrows.Board{Stories: b.Reader.Board + strings.TrimSuffix(storiesDir, "/"), State: b.Reader.ProjectDir + stateFolder,
		Project: b.Reader.ProjectDir, Repos: b.ReposDir}
	rows, err := touchesrows.Clashes(b.Reader.Store, tb, slugOf(story))
	if err != nil {
		return "", nil
	}
	running := ""
	for _, r := range rows {
		switch r.Status {
		case statusReview, heldStatus:
		case statusReady:
			if osrc, err := b.repoDir(b.storyFile(r.Slug)); err == nil && !b.BuildExists(osrc, r.Slug) {
				continue
			}
		default:
			continue
		}
		if running != "" {
			return "", nil
		}
		running = r.Slug
	}
	if running == "" {
		return "", nil
	}
	on, st, err := b.StackedOn(story, running)
	if err != nil || st != Stacked {
		return "", err
	}
	return on, nil
}

// OpenPR is open_pr <repo-dir> <slug>: the URL of the open PR on story/<slug> in the repo's origin,
// and true; false when there is none, or git or gh fails or runs past Wait, or gh past Ctx's deadline.
func (b Board) OpenPR(dir, slug string) (string, bool) {
	pr, err := b.openPR(dir, slug)
	return pr, err == nil && pr != ""
}

// errOpenPR is openPR's error: the git or gh call failed, or ran past its bound.
var errOpenPR = errors.New("unblock: cannot list the open PR on the story's branch")

// openPR is OpenPR's read: the URL, "" when there is none, or errOpenPR when git or gh fails or runs
// past Wait, or gh past Ctx's deadline.
func (b Board) openPR(dir, slug string) (string, error) {
	r, err := b.Repo.Run(iface.GitCall{Dir: dir, Bound: b.Wait, Args: []string{"remote", "get-url", originName}})
	if err != nil || r.TimedOut || r.Code != 0 {
		return "", errOpenPR
	}
	url := strings.TrimRight(r.Stdout, "\n")
	ctx, cancel := context.WithTimeout(b.ctx(), b.Wait)
	defer cancel()
	res := b.Host.Run(ctx, "pr", "list", "-R", url, "--head", storyBranch+slug, "--state", "open", "--json", "url", "--jq", prURLFilter)
	if res.NoStart != nil || res.CutShort || res.Exit != 0 {
		return "", errOpenPR
	}
	return strings.TrimRight(string(res.Stdout), "\n"), nil
}

// BuildExists is build_exists <repo-dir> <slug>: true while a story's build is there, its worktree
// (WorktreeFor) or a branch story/<slug>, or has started on another machine: origin/story/<slug> as
// the last fetch left it (a local ref read, no gh call). A show-ref past Wait counts as no branch, as
// one that fails.
func (b Board) BuildExists(dir, slug string) bool {
	return b.buildHere(dir, slug) || b.hasRef(dir, originRef+storyBranch+slug)
}

// StartedElsewhere is true when origin has story/<slug> and dir has neither the story's worktree nor
// its local branch: a build another machine started, which a fresh build here would replace.
func (b Board) StartedElsewhere(dir, slug string) bool {
	return !b.buildHere(dir, slug) && b.hasRef(dir, originRef+storyBranch+slug)
}

// buildHere is the story's worktree or its local story/<slug> branch in dir.
func (b Board) buildHere(dir, slug string) bool {
	if _, err := b.Reader.Store.Stat(b.WorktreeFor(dir, slug)); err == nil {
		return true
	}
	return b.hasRef(dir, headsRef+storyBranch+slug)
}

// hasRef is `git show-ref -q --verify <ref>` in dir exiting 0 within Wait.
func (b Board) hasRef(dir, ref string) bool {
	r, err := b.Repo.Run(iface.GitCall{Dir: dir, Bound: b.Wait, Args: []string{"show-ref", "-q", "--verify", ref}})
	return err == nil && !r.TimedOut && r.Code == 0
}

// StoryBase is story_base <story>: the base its repo's stories start from and merge into (base.Pick),
// or <base> when that cannot be told. What the base read prints goes nowhere, as story_base drops its
// stderr.
func (b Board) StoryBase(story string) string {
	src, err := b.repoDir(story)
	if err != nil {
		return baseUnknown
	}
	br, err := base.Pick(base.Input{Repo: b.Repo, Dir: src, Branches: b.Branches, Stdout: io.Discard, Stderr: io.Discard})
	if err != nil {
		return baseUnknown
	}
	return br
}

// repoDir is repo_dir over the item's repo: (base.RepoDir); its error is RepoDir's, or the read's.
func (b Board) repoDir(item string) (string, error) {
	repo, err := b.fm(item, "repo")
	if err != nil {
		return "", err
	}
	return base.RepoDir(b.Reader.Store, b.Reader.ProjectDir, b.ReposDir, repo)
}

// fm is `$(fm <item> <key>)`: Reader.FM's value with its trailing newlines gone.
func (b Board) fm(item, key string) (string, error) {
	out, _, err := b.Reader.FM(item, key)
	return strings.TrimRight(string(out), "\n"), err
}

// getFM is `$(get_fm <item> <key>)`: Reader.GetFM's value with its trailing newlines gone.
func (b Board) getFM(item, key string) (string, error) {
	out, _, err := b.Reader.GetFM(item, key)
	return strings.TrimRight(string(out), "\n"), err
}

// isDir is bash's -d: p is a folder, its symlinks followed.
func (b Board) isDir(p string) bool {
	info, err := b.Reader.Store.Stat(p)
	return err == nil && info.IsDir()
}

// ctx is Ctx, or context.Background() for none.
func (b Board) ctx() context.Context {
	if b.Ctx == nil {
		return context.Background()
	}
	return b.Ctx
}

// stopped is ErrStopped once Ctx is done, else nil.
func (b Board) stopped() error {
	if b.ctx().Err() != nil {
		return ErrStopped
	}
	return nil
}

// at tells At what the walk reads now.
func (b Board) at(what string) {
	if b.At != nil {
		b.At(what)
	}
}

// say prints one line on Out; a write that fails is dropped, as echo's is under bash's unblock.
func (b Board) say(line string) { _, _ = io.WriteString(b.Out, line+"\n") }

// storyFile is the board's file for a story slug, BOARD/stories/<slug>.md.
func (b Board) storyFile(slug string) string { return b.Reader.Board + storiesDir + slug + itemSuffix }

// slugOf is a story file's slug: its name without .md.
func slugOf(story string) string {
	return strings.TrimSuffix(story[strings.LastIndexByte(story, '/')+1:], itemSuffix)
}

// isSep reports whether r is one of listSep's characters.
func isSep(r rune) bool { return strings.ContainsRune(listSep, r) }
