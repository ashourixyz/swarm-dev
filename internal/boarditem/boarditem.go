// Package boarditem holds finish's and drop's rules from bin/lib/board.sh: Finish (finish_item), Drop
// (drop_story), HLDUnfinished (hld_unfinished), RemoveItem (remove_item), Unstart (unstart) and
// ItemFile (item_file). They take a merged story or epic, a finished HLD or an escalated story off the
// board: on a board outside the repo through the caller's DeleteItem, and on one in it through a board
// PR that deletes the file, never in the main checkout. swarm.sh finish and drop run them
// (cmd/swarm/finish.go and drop.go).
//
// Every git call goes through iface.Repo, bounded by Board.Bound as bash's within bounded it with
// REMOVE_WAIT. What the rules do not own comes from the caller in Board's func fields: the delete, the
// board PR's start and open, origin's base branch, finish_open_prs's check of an epic's open PRs and
// the check that a fix-main story is one no build started. Each rule prints what bash printed on
// Board.Out and Board.Err, and gives a die back as its error, its text past "swarm: ".
package boarditem

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The board's folders, each with its slash, and the end of an item's file name.
const (
	storiesDir = "stories/"
	epicsDir   = "epics/"
	hldDir     = "hld/"
	storiesFor = "stories" // the board PR worktree's stories folder, as finish_open_prs is handed it
	itemExt    = ".md"
	readme     = "README.md"
)

// The front-matter keys and values the rules read.
const (
	keyStatus        = "status"
	keyPlanned       = "planned"
	keyHLD           = "hld"
	statusDraft      = "draft"
	statusSuperseded = "superseded"
)

// The verbs RemoveItem runs for, and the names a board PR's worktree and branch take.
const (
	verbFinish    = "finish"
	verbDrop      = "drop"
	boardPRTree   = "_board-"
	boardPRBranch = "board/"
	originRef     = "origin/"
	headsRef      = "refs/heads/"
	fixMainPrefix = "fix-main-"
)

// The body file's place: bash's ${TMPDIR:-/tmp}/swarm-<verb>.XXXXXX, made by mktemp. bodyNames is how
// many names bodyFile tries before it gives up, as mktemp gives up when every name it tries is taken.
const (
	defaultTmp = "/tmp"
	bodyPrefix = "swarm-"
	bodyNames  = 1000
)

// minBound is within's floor: a bound under a second runs for one.
const minBound = time.Second

// space is bash's [:space:] for ASCII.
const space = " \t\n\v\f\r"

// dieMark is what die prints before its text, and what Board.warn prints before each line of a read
// that failed or a step's die.
const dieMark = "swarm: "

// Slug is item_file's slug, and finish's and drop's: a-z, 0-9 and -, nothing else.
var Slug = regexp.MustCompile(`^[a-z0-9-]+$`)

// Board is the board the rules act on, and what they take from the caller.
type Board struct {
	// Reader reads the board's files: its Store, Board and ProjectDir are bash's BOARD and PROJECT_DIR.
	Reader frontmatter.Reader
	// InRepo is bash's BOARD_IN_REPO = 1: the board is in the project's repo, so a delete is a board PR.
	InRepo bool
	// Repo runs each git call.
	Repo iface.Repo
	// Bound is REMOVE_WAIT: how long each git call may run, at least a second, as within had it.
	Bound time.Duration
	// TmpDir is bash's TMPDIR, where the board PR's body file goes; empty is /tmp.
	TmpDir string
	// Out and Err are bash's stdout and stderr.
	Out, Err io.Writer

	// DeleteItem is delete_item <file>: it takes the file off a board outside the repo and gives the
	// line it prints, or fails with its die text.
	DeleteItem func(file string) (line string, err error)
	// Start is `board_pr start <name>`: it makes the board PR's worktree and gives its path, or fails
	// with its die text.
	Start func(name string) (worktree string, err error)
	// Open is `board_pr open <name> <title> <body file>`: it commits, pushes and opens the PR, or
	// pushes to the one open, and gives its URL, or fails with its die text.
	Open func(name, title, body string) (url string, err error)
	// Base is `base_for <project>`: origin's base branch, fetched; its error is base_for's die text.
	Base func() (string, error)
	// OpenPRs is `finish_open_prs <epic> [<stories dir>]`: an error while one of the epic's story PRs
	// is open, or whether one is cannot be told, its text what die prints for it past "swarm: ". The
	// stories dir is "" for a board outside the repo.
	OpenPRs func(epic, stories string) error
	// FixUnbuilt is `fix_main_wrote <slug> && fix_unstarted <short sha>`: swarm.sh wrote the fix-main
	// story slug, and no build has started it.
	FixUnbuilt func(slug string) bool
}

// ItemFile is `item_file <slug>`: the board's stories/<slug>.md when it is a regular file (bash's -f,
// its symlinks followed), else its epics/<slug>.md, else none. With none it gives "" and the line
// item_file dies with: "bad slug '<slug>'" for a slug Slug refuses, and "no story or epic '<slug>' in
// <board>" for one the board lacks.
func ItemFile(st iface.Store, board, slug string) (file, msg string) {
	if !Slug.MatchString(slug) {
		return "", "bad slug '" + slug + "'"
	}
	for _, dir := range []string{storiesDir, epicsDir} {
		if f := board + "/" + dir + slug + itemExt; st.IsFile(f) {
			return f, ""
		}
	}
	return "", "no story or epic '" + slug + "' in " + board
}

// Finish is `finish <slug>`: it takes a merged story or epic off the board, or a finished HLD
// (<board>/hld/<slug>.md, when no story or epic has the slug), through RemoveItem. An HLD HLDUnfinished
// names a reason for is refused before any board PR starts, and an earlier run's finish worktree and
// branch go with it (Unstart), closing a PR that would still delete it. An epic file on the board that
// cannot be read refuses the HLD too, as it may be one of the HLD's. On a board outside the repo,
// an epic one of whose story PRs is open is refused (OpenPRs); on one in it, RemoveItem checks that.
func (b Board) Finish(slug string) error {
	if !Slug.MatchString(slug) {
		return errors.New("bad slug '" + slug + "'")
	}
	st, board := b.Reader.Store, b.Reader.Board
	f := board + "/" + hldDir + slug + itemExt
	if st.IsFile(board+"/"+storiesDir+slug+itemExt) || st.IsFile(board+"/"+epicsDir+slug+itemExt) || !st.IsFile(f) {
		file, msg := ItemFile(st, board, slug)
		if msg != "" {
			return errors.New(msg)
		}
		if b.under(file, epicsDir) && !b.InRepo {
			if err := b.OpenPRs(slug, ""); err != nil {
				return err
			}
		}
		return b.RemoveItem(verbFinish, slug, file, "")
	}
	epics, err := hld.PlanBoard{Reader: b.Reader, InRepo: b.InRepo}.Epics(slug, false)
	if err != nil { // an epic that cannot be read may be one of the HLD's
		return errors.New(verbFinish + ": cannot tell whether the HLD " + slug + " still has epics on the board, so it stays: " + err.Error())
	}
	left := ""
	for _, e := range epics {
		left += " " + itemSlug(e)
	}
	text, _ := st.ReadFile(f)
	if why := HLDUnfinished(slug, text, left); why != "" {
		if boardstate.HLDPROpen(st, b.Reader.ProjectDir, slug, verbFinish) {
			b.Unstart(verbFinish + "-" + slug)
			why += "; " + boardPRBranch + verbFinish + "-" + slug + " and its worktree are removed (an open PR on it closes)"
		}
		return errors.New(verbFinish + ": " + why)
	}
	return b.RemoveItem(verbFinish, slug, f, "")
}

// Drop is `drop <slug> <reason>`: the lead drops an escalated story (boardstate.IsEscalated), taking it
// off the board as Finish does, through RemoveItem. A fix-main story swarm.sh wrote that no build has
// started (FixUnbuilt) goes through DeleteItem, with no board PR, since git ignores it in the repo.
// Any other story is refused.
func (b Board) Drop(slug, reason string) error {
	f := b.Reader.Board + "/" + storiesDir + slug + itemExt
	switch {
	case slug == "":
		return errors.New("drop: <slug> is missing: swarm.sh drop <slug> <reason>")
	case strings.Trim(reason, space) == "":
		return errors.New("drop: <reason> is missing: swarm.sh drop " + slug + " <reason>")
	case !Slug.MatchString(slug):
		return errors.New("drop: bad slug '" + slug + "'")
	case !b.Reader.Store.IsFile(f):
		return errors.New("drop: no story " + f)
	}
	if strings.HasPrefix(slug, fixMainPrefix) && b.FixUnbuilt(slug) {
		if err := b.deleteItem(f); err != nil {
			return err
		}
		b.say("dropped: " + slug)
		return nil
	}
	escalated, err := boardstate.IsEscalated(b.Reader, f)
	b.warn(err)
	if !escalated {
		return errors.New("drop: " + slug + " is not an escalated story (ready, kind: lead, with escalated_from:), nor a fix-main story no build has started, so it is not dropped")
	}
	if err := b.RemoveItem(verbDrop, slug, f, reason); err != nil {
		return err
	}
	b.say("dropped: " + slug)
	return nil
}

// HLDUnfinished is `hld_unfinished <hld> <its text> <epics>`: why finish refuses the HLD name, or "".
// It is a draft (the user's), superseded (another HLD replaced it, and the user removes it), has no
// planned: (so it was never planned), or epics (the slugs whose hld: names it, each after a space) is
// not empty. text is read as bash's $( ) and <<< hand it on: its trailing newlines cut, then one put
// back.
func HLDUnfinished(name string, text []byte, epics string) string {
	t := []byte(strings.TrimRight(string(text), "\n") + "\n")
	switch fmText(t, keyStatus) {
	case statusDraft:
		return "the HLD " + name + " is a draft, the user's; run /hld " + name
	case statusSuperseded:
		return "the HLD " + name + " is superseded: another HLD replaced it, and the user removes it"
	}
	if strings.Trim(graph.SlugList(fmText(t, keyPlanned)), space) == "" {
		return "the HLD " + name + " has no planned:, so it was never planned; run /plan-hld " + name
	}
	if epics != "" {
		return "the HLD " + name + " still has epics on the board:" + epics
	}
	return ""
}

// RemoveItem is `remove_item <verb> <slug> <file> [<reason>]`: finish's and drop's delete of file. A
// board outside the repo goes through DeleteItem; one in it through the board PR <verb>-<slug> (Start,
// then Open), never the main checkout, and a second run pushes to that PR. It prints the PR and the
// merge --board that lands it. A file that is not on origin's base (an unmerged board PR adds it) is
// refused, and so is an HLD HLDUnfinished names a reason for as origin's base has it, or an epic one of
// whose story PRs is open as the base's stories have it; either refusal also clears away an earlier
// run's worktree and branch, closing its PR. A git read of the HLD or its epics there that fails is
// refused too, as it says nothing of them, and an earlier run's PR is then left. Any other run that
// fails clears away the worktree and branch it started (Unstart), so the next run starts clean.
func (b Board) RemoveItem(verb, slug, file, why string) error {
	if !b.InRepo {
		return b.deleteItem(file)
	}
	st, project := b.Reader.Store, b.Reader.ProjectDir
	rel := strings.TrimPrefix(file, project+"/")
	name := verb + "-" + slug
	wt := boardstate.WorktreeFor(project, boardPRTree+name)
	fresh := false
	if info, err := st.Stat(wt); err != nil || !info.IsDir() {
		if wt, err = b.Start(name); err != nil {
			b.warn(err)
			return errors.New(verb + ": cannot start the board PR " + name)
		}
		fresh = true
		if !st.IsFile(wt + "/" + rel) {
			b.Unstart(name)
			return errors.New(verb + ": " + rel + " is not on " + originRef + b.baseOrNone() +
				" (is it in a board PR that has not merged?), so no board PR can delete it; merge that first")
		}
	}
	if b.under(file, hldDir) {
		if err := b.hldOnBase(verb, slug, rel, fresh); err != nil {
			return err
		}
	}
	// An epic is checked as origin's base has it too: a story planned there and not yet pulled, whose
	// PR is open, refuses it. A refusal unstarts an earlier run's worktree too: its PR would still
	// delete the epic.
	if verb == verbFinish && b.under(file, epicsDir) {
		if err := b.OpenPRs(slug, wt+"/"+cutLast(rel, epicsDir)+storiesFor); err != nil {
			b.Unstart(name)
			msg := err.Error()
			if !fresh {
				msg += "; " + boardPRBranch + name + " and its worktree are removed (an open PR on it closes)"
			}
			return errors.New(msg)
		}
	}
	// An earlier run's worktree has the file deleted already; its PR is open, so a failure leaves it.
	if _, err := st.Stat(wt + "/" + rel); err == nil {
		res, ok := b.git(wt, "rm", "-q", "--", rel)
		b.passOn(res)
		if !ok {
			b.unstartFresh(fresh, name)
			return errors.New(verb + ": git rm " + rel + " failed in " + wt)
		}
	}
	return b.open(verb, slug, why, rel, name, fresh)
}

// hldOnBase is remove_item's check of an HLD as origin's base has it, the truth: an epic merged there,
// or the HLD changed there, and not yet pulled, refuses it. It reads origin/<base> itself with git
// show, never the worktree (an earlier run may have started it before such a merge) nor git archive
// (export-ignore hides files). A refusal unstarts an earlier run's worktree too: its PR would still
// delete the HLD. A read that fails or runs past Bound refuses with its own line, and unstarts only a
// worktree this run started (fresh), since it says nothing of an earlier run's PR.
func (b Board) hldOnBase(verb, slug, rel string, fresh bool) error {
	name := verb + "-" + slug
	base, err := b.Base()
	if err != nil {
		return err
	}
	ref := originRef + base
	unread := func(err error) error {
		b.unstartFresh(fresh, name)
		return errors.New(verb + ": cannot tell whether the HLD " + slug + " is finished on " + ref + ", so it stays: " + err.Error())
	}
	there, err := b.read("ls-tree", "--name-only", ref, "--", rel)
	if err != nil {
		return unread(err)
	}
	if there == "" {
		b.Unstart(name)
		return errors.New(verb + ": " + rel + " is already gone from " + ref + "; " + boardPRBranch + name + " and its worktree are removed")
	}
	text, err := b.read("show", ref+":"+rel)
	if err != nil {
		return unread(err)
	}
	epics, err := b.baseEpics(ref, rel, slug)
	if err != nil {
		return unread(err)
	}
	if why := HLDUnfinished(slug, []byte(text), epics); why != "" {
		b.Unstart(name)
		return errors.New(verb + ": on " + ref + ", " + why + "; " + boardPRBranch + name +
			" and its worktree are removed (an open PR on it closes), pull first")
	}
	return nil
}

// baseEpics is the slugs, each after a space, of the epics on ref, in the epics folder beside the
// HLD's (rel's), whose hld: (graph.SlugList of it) is slug: ls-tree's .md files there, their README
// aside, each read with git show. The error is the first of those reads that failed.
func (b Board) baseEpics(ref, rel, slug string) (string, error) {
	files, err := b.read("ls-tree", "--name-only", ref, "--", cutLast(rel, hldDir)+epicsDir)
	if err != nil {
		return "", err
	}
	left := ""
	for _, p := range readLines(files) {
		if !strings.HasSuffix(p, itemExt) || path.Base(p) == readme {
			continue
		}
		text, err := b.read("show", ref+":"+p)
		if err != nil {
			return "", err
		}
		hld := strings.TrimRight(graph.SlugList(fmText([]byte(text), keyHLD)), "\n")
		if hld == slug {
			left += " " + itemSlug(p)
		}
	}
	return left, nil
}

// open is remove_item's end: it writes the board PR's body to a file of its own under TmpDir, opens
// the PR (Open) and removes the file, then prints the PR and the merge --board that lands it.
func (b Board) open(verb, slug, why, rel, name string, fresh bool) error {
	title := "Finish " + slug
	if verb != verbFinish {
		title = "Drop " + slug + ": " + why
	}
	run := verb + " " + slug
	if why != "" {
		run += " " + why
	}
	body, err := b.bodyFile(verb, "Takes "+slug+" off the board (`swarm.sh "+run+"`).\n")
	if err != nil {
		_, _ = fmt.Fprintln(b.Err, err)
		b.unstartFresh(fresh, name)
		return errors.New(verb + ": mktemp failed")
	}
	url, err := b.Open(name, title, body)
	_ = b.Reader.Store.Remove(body)
	if err != nil {
		b.warn(err)
		b.unstartFresh(fresh, name)
		return errors.New(verb + ": cannot open the board PR " + name)
	}
	b.say("deleted: " + rel + " in the board PR " + url)
	b.say("land it: swarm.sh merge --board " + url)
	return nil
}

// bodyFile is mktemp's ${TMPDIR:-/tmp}/swarm-<verb>.XXXXXX holding text: the first of swarm-<verb>.1,
// .2 and on that is free, made with CreateExclusive, so no file there is written through.
func (b Board) bodyFile(verb, text string) (string, error) {
	dir := b.TmpDir
	if dir == "" {
		dir = defaultTmp
	}
	for n := 1; n <= bodyNames; n++ {
		p := dir + "/" + bodyPrefix + verb + "." + strconv.Itoa(n)
		err := b.Reader.Store.CreateExclusive(p, []byte(text))
		if err == nil {
			return p, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("cannot make %s: %w", p, err)
		}
	}
	return "", fmt.Errorf("%s already holds %d swarm-%s files", dir, bodyNames, verb)
}

// Unstart is `unstart <name>`: it undoes a board PR start whose PR never opened: its worktree,
// board/<name> here, and board/<name> on origin if Open pushed it before gh failed. Best effort: it
// runs on the way to a die, and a git call past Bound counts as one that failed.
func (b Board) Unstart(name string) {
	project := b.Reader.ProjectDir
	branch := boardPRBranch + name
	b.git(project, "worktree", "remove", "--force", boardstate.WorktreeFor(project, boardPRTree+name))
	b.git(project, "branch", "-q", "-D", branch)
	if _, ok := b.git(project, "ls-remote", "--exit-code", "origin", headsRef+branch); ok {
		b.git(project, "push", "-q", "origin", "--delete", branch)
	}
}

// unstartFresh unstarts name when this run started it: an earlier run's worktree has an open PR.
func (b Board) unstartFresh(fresh bool, name string) {
	if fresh {
		b.Unstart(name)
	}
}

// deleteItem is delete_item <file>, its line printed.
func (b Board) deleteItem(file string) error {
	line, err := b.DeleteItem(file)
	if err != nil {
		return err
	}
	if line != "" {
		b.say(line)
	}
	return nil
}

// baseOrNone is $(base_for ...) inside a die's text: the base, or "" with base_for's die printed.
func (b Board) baseOrNone() string {
	base, err := b.Base()
	b.warn(err)
	return base
}

// git runs git -C dir args within Bound (a second at least), and reports whether it exited 0 in time.
// A git that could not start gives an empty result.
func (b Board) git(dir string, args ...string) (iface.GitResult, bool) {
	res, err := b.Repo.Run(iface.GitCall{Dir: dir, Bound: max(b.Bound, minBound), Args: args})
	if err != nil {
		return iface.GitResult{}, false
	}
	return res, !res.TimedOut && res.Code == 0
}

// read runs git args in the project and gives what it printed, its stderr passed on. The error names
// the read: git could not start, failed or ran past Bound.
func (b Board) read(args ...string) (string, error) {
	res, ok := b.git(b.Reader.ProjectDir, args...)
	b.passOn(res)
	if !ok {
		return "", errors.New("git " + strings.Join(args, " ") + " failed or timed out")
	}
	return res.Stdout, nil
}

// passOn writes git's stderr to Err, as bash left it on the terminal.
func (b Board) passOn(res iface.GitResult) {
	_, _ = io.WriteString(b.Err, res.Stderr)
}

// under reports whether file is in the board's folder dir.
func (b Board) under(file, dir string) bool {
	return strings.HasPrefix(file, b.Reader.Board+"/"+dir)
}

// say prints line on Out.
func (b Board) say(line string) {
	_, _ = io.WriteString(b.Out, line+"\n")
}

// warn prints err on Err, each line after "swarm: ", as a read bash took as no value, or a step's die,
// printed it; nil prints nothing, and so does an error with no text: a step that stopped as set -e
// stops bash, which has said on Err all it had to say.
func (b Board) warn(err error) {
	if err == nil || err.Error() == "" {
		return
	}
	for _, l := range strings.Split(err.Error(), "\n") {
		_, _ = io.WriteString(b.Err, dieMark+l+"\n")
	}
}

// fmText is `$(get_fm - <key> <<< "$text")`, with t the here-string's bytes.
func fmText(t []byte, key string) string {
	out, _, _ := frontmatter.Reader{}.GetFMText(t, key)
	return strings.TrimRight(string(out), "\n")
}

// cutLast is bash's ${s%<part>*}: s less its shortest end that starts with part, so up to the last
// part; s as it is when part is not in it.
func cutLast(s, part string) string {
	if i := strings.LastIndex(s, part); i >= 0 {
		return s[:i]
	}
	return s
}

// itemSlug is `basename <file> .md`: the file's last part, less a .md that is not the whole of it.
func itemSlug(file string) string {
	base := path.Base(file)
	if base == itemExt {
		return base
	}
	return strings.TrimSuffix(base, itemExt)
}

// readLines is `while IFS= read -r p` over out: each line, and none for a last one with no newline,
// which read skips.
func readLines(out string) []string {
	i := strings.LastIndexByte(out, '\n')
	if i < 0 {
		return nil
	}
	return strings.Split(out[:i], "\n")
}
