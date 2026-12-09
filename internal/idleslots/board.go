// Package idleslots holds the rules of flow's idle_slots section, which bin/lib/flow_idle_slots.py was. This
// file holds what it reads off the board: its git calls and their one warning, the board's default
// branch, whether a story is one next would build, a story's front matter on the board or in the
// commit that deleted it, and the names a build or an event may be keyed by. Files are read
// through iface.Store and git runs through iface.Repo.
package idleslots

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/recurring"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// The board's folders, its story and epic files' extension, and the front matter values read here.
const (
	boardStories = "stories"
	boardEpics   = "epics"
	boardExt     = ".md"
	boardReady   = "ready"  // the status a story next would build has
	boardActive  = "active" // the status an epic whose stories next builds has
)

// The names Recorded drops, and the forms of a conduct event's target.
const (
	boardReadme        = "README"    // the board's stories/README.md, which is no story
	boardNoName        = "-"         // an event with no target
	boardConductPrefix = "conduct-"  // the agent name of an epic's conductor
	boardBacklog       = "--backlog" // the backlog conductor's conduct target, keyed elsewhere
)

// The event commands Recorded reads: close (any close:<how>), conduct, and those logged under the
// slug the command was given.
const (
	boardClose   = "close"
	boardConduct = "conduct"
)

// boardSlugEvents are the commands whose target is the slug they were given, so a record.
var boardSlugEvents = []string{"unblock", "reset", "reset:held", "reconcile", "review", "kept"}

// boardGitBound is how long each git call here may run before it is killed: recurring's bound, as
// the Python's calls have none and Repo.Run needs one.
const boardGitBound = recurring.GitSeconds * time.Second

// boardSPrefixed is a name agent_name may have given an added s: an s, a digit, then its form.
var boardSPrefixed = regexp.MustCompile(`^s[0-9][a-z0-9_-]*$`)

// boardAgentForm is the form agent_name gives every name: a letter, then letters, digits, _ and -.
var boardAgentForm = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// Board is the board idle_slots reads. Dir is the board folder the caller reads from the
// environment, "" when none is set. State is the board-state folder swarm.sh writes beside
// events.tsv, with the stories' state files under its stories/ and the epics' under its epics/. Warner is idle_slots' one warning, which the caller also
// hands BoardLogAt's failures, so the warning prints once across all of idle_slots' git calls; it
// must not be nil.
type Board struct {
	Store  iface.Store
	Repo   iface.Repo
	Dir    string
	State  string
	Warner *recurring.Warner

	ref     string // Ref's answer, once read
	refRead bool
}

// Git is idle_slots' git(*args, quiet): git -C <Dir> with args, bounded by recurring.GitSeconds. It
// gives git's stdout as text mode reads it with bad UTF-8 replaced, or "" when git exits non-zero or
// is cut short. Unless quiet, that failure goes to the Warner, as what it read is then left out.
// The error is the repo's, for a git that could not start, where Python raises.
func (b *Board) Git(quiet bool, args ...string) (string, error) {
	got, err := b.Repo.Run(iface.GitCall{Dir: b.Dir, Bound: boardGitBound, Args: args})
	if err != nil {
		return "", err
	}
	if got.Code == 0 && !got.TimedOut {
		return pytext.Text([]byte(got.Stdout), pytext.DecodeReplace), nil
	}
	if !quiet {
		b.Warner.Warn(boardFailure(args, got))
	}
	return "", nil
}

// Ref is idle_slots' board_ref: the board's default branch, origin/HEAD when it verifies, else HEAD,
// else "" (no commit yet, or no git repo). It reads recurring.BoardRef, whose `git rev-parse
// --git-dir` fails on a board that is no git repo; that failure goes to the Warner. The answer is
// read once and kept, as lru_cache keeps it. The error is the repo's, for a git that could not
// start, and is not kept.
func (b *Board) Ref() (string, error) {
	if b.refRead {
		return b.ref, nil
	}
	ref, err := recurring.BoardRef(b.Repo, b.Dir)
	var failed *recurring.GitError
	if err != nil && !errors.As(err, &failed) {
		return "", err
	}
	b.Warner.Warn(err)
	b.ref, b.refRead = ref, true
	return ref, nil
}

// Buildable is idle_slots' buildable, as board.sh's buildable_story: fm's status is ready, its kind
// is none or one of kinds (the agent kinds the caller reads from the environment, split on
// whitespace as Python's str.split splits it), and it has no epic, or one whose epic file is on the board with status active under
// the epics' state files, as touchesrows.Front reads them. The error is Front's, for an epic file
// that is there but cannot be read.
func (b *Board) Buildable(fm map[string]string, kinds string) (bool, error) {
	if fm["status"] != boardReady || !boardKindIn(fm["kind"], kinds) {
		return false, nil
	}
	if fm["epic"] == "" {
		return true, nil
	}
	f := boardJoin(boardJoin(b.Dir, boardEpics), fm["epic"]+boardExt)
	if !b.Store.IsFile(f) {
		return false, nil
	}
	epic, err := touchesrows.Front(b.Store, f, boardJoin(b.State, boardEpics))
	if err != nil {
		return false, err
	}
	return epic["status"] == boardActive, nil
}

// boardKindIn reports whether kind is none or one of kinds' words.
func boardKindIn(kind, kinds string) bool {
	if kind == "" {
		return true
	}
	for _, k := range strings.FieldsFunc(kinds, boardIsSpace) {
		if k == kind {
			return true
		}
	}
	return false
}

// Story is idle_slots' story(slug), as story_text finds a story: its front matter through
// touchesrows.Front under the stories' state files while its file is on the board; else as the
// commit that deleted stories/<slug>.md left it, the newest such commit on HEAD, its values trimmed;
// else none. Its two git calls are not quiet. The error is Front's or the repo's.
func (b *Board) Story(slug string) (map[string]string, error) {
	f := boardJoin(boardJoin(b.Dir, boardStories), slug+boardExt)
	if b.Store.IsFile(f) {
		return touchesrows.Front(b.Store, f, boardJoin(b.State, boardStories))
	}
	path := boardStories + "/" + slug + boardExt
	commit, err := b.Git(false, "log", "--diff-filter=D", "-1", "--format=%H", "--", path)
	if err != nil {
		return nil, err
	}
	commit = strings.TrimFunc(commit, boardIsSpace)
	if commit == "" {
		return map[string]string{}, nil
	}
	text, err := b.Git(false, "show", commit+"^:./"+path)
	if err != nil {
		return nil, err
	}
	fm := touchesrows.FrontText(text)
	for k, v := range fm {
		fm[k] = strings.TrimFunc(v, boardIsSpace)
	}
	return fm, nil
}

// BoardRow is what Recorded reads of one agents.tsv row, as outcomes gives it: its slug and its
// started time, "" when it has none.
type BoardRow struct {
	Slug    string
	Started string
}

// BoardEvent is what Recorded reads of one ok events.tsv line: its command and its target.
type BoardEvent struct {
	Command string
	Target  string
}

// Records is the names a build or an event may be keyed by: Names, the records, sorted; Under, each
// agent name to the records report.AgentName gives it, sorted; and the cut each record is known by.
type Records struct {
	Names []string
	Under map[string][]string
	cuts  map[string]string
}

// Full is idle_slots' full(n): the one record whose agent name n is, or n itself when none or two
// records have it.
func (r Records) Full(n string) string {
	if c := r.cuts[n]; c != "" {
		return c
	}
	return n
}

// Recorded is idle_slots' recorded names, each whole as it was written: the stories on the board
// and the briefs in the briefs folder (each <name>.md with no dot in its name); the stories HEAD's
// history deleted, read only for a close target or a row's slug that may be a cut (AgentNameMax
// long) or start with agent_name's added s; conduct-<epic> for each conduct event but the
// backlog's; each started row's slug that is no agent name; and the targets of the events a command
// logs under the slug it was given. README and - are none. events are the ok events, in file order.
// The history read is quiet. The error is the store's, or the repo's for a git that could not start.
func (b *Board) Recorded(briefs string, rows []BoardRow, events []BoardEvent) (Records, error) {
	dirs := []string{briefs}
	if b.Dir != "" {
		dirs = []string{boardJoin(b.Dir, boardStories), briefs}
	}
	var names []string
	for _, d := range dirs {
		paths, err := b.Store.Glob(d, "*"+boardExt)
		if err != nil {
			return Records{}, err
		}
		for _, p := range paths {
			if n := boardStem(p); !strings.Contains(n, ".") {
				names = append(names, n)
			}
		}
	}
	deleted, err := b.boardDeleted(rows, events)
	if err != nil {
		return Records{}, err
	}
	names = append(names, deleted...)
	for _, e := range events {
		switch {
		case e.Command == boardConduct && e.Target != boardBacklog:
			names = append(names, boardConductPrefix+e.Target)
		case boardIn(e.Command, boardSlugEvents):
			names = append(names, e.Target)
		}
	}
	for _, r := range rows {
		if r.Started != "" && report.AgentName(r.Slug) != r.Slug {
			names = append(names, r.Slug)
		}
	}
	return boardRecords(names), nil
}

// boardDeleted is the stories HEAD's history deleted that a close target or a row's slug may name:
// for a name of agent_name's form AgentNameMax long, every story it starts; for one with an added s,
// its story and the story without the s, and every story that starts with it without the s when it
// is AgentNameMax long. With no such name, or no board, git is not run.
func (b *Board) boardDeleted(rows []BoardRow, events []BoardEvent) ([]string, error) {
	paths := map[string]bool{}
	add := func(n string) {
		if boardSPrefixed.MatchString(n) {
			paths[boardStories+"/"+n+boardExt] = true
			paths[boardStories+"/"+n[1:]+boardExt] = true
			if len(n) == report.AgentNameMax {
				paths[boardStories+"/"+n[1:]+"*"+boardExt] = true
			}
		}
		if boardAgentForm.MatchString(n) && len(n) == report.AgentNameMax {
			paths[boardStories+"/"+n+"*"+boardExt] = true
		}
	}
	for _, e := range events {
		if cmd, _, _ := strings.Cut(e.Command, ":"); cmd == boardClose {
			add(e.Target)
		}
	}
	for _, r := range rows {
		add(r.Slug)
	}
	if b.Dir == "" || len(paths) == 0 {
		return nil, nil
	}
	args := []string{"log", "--diff-filter=D", "--name-only", "--format=", "--"}
	for p := range paths {
		args = append(args, p)
	}
	sort.Strings(args[len(args)-len(paths):])
	out, err := b.Git(true, args...)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, f := range strings.FieldsFunc(out, boardIsSpace) {
		if strings.HasSuffix(f, boardExt) {
			names = append(names, boardStem(f))
		}
	}
	return names, nil
}

// boardRecords is names as a set without README and -, with the cut of each (report.CutRecords) and
// the records under each agent name.
func boardRecords(names []string) Records {
	set := map[string]bool{}
	for _, n := range names {
		if n != boardReadme && n != boardNoName {
			set[n] = true
		}
	}
	r := Records{Names: make([]string, 0, len(set)), Under: map[string][]string{}}
	for n := range set {
		r.Names = append(r.Names, n)
	}
	sort.Strings(r.Names)
	for _, n := range r.Names {
		c := report.AgentName(n)
		r.Under[c] = append(r.Under[c], n)
	}
	r.cuts = report.CutRecords(r.Names)
	return r
}

// boardIn reports whether s is one of list.
func boardIn(s string, list []string) bool {
	for _, l := range list {
		if l == s {
			return true
		}
	}
	return false
}

// boardStem is os.path.basename(p)[:-3] for a p that ends in .md: its file name without the .md.
func boardStem(p string) string {
	name := p[strings.LastIndex(p, "/")+1:]
	return name[:len(name)-len(boardExt)]
}

// boardJoin is os.path.join(a, b): b alone when it starts with /, else a and b with one / between,
// none added after an a that is empty or ends in /.
func boardJoin(a, b string) string {
	switch {
	case strings.HasPrefix(b, "/"):
		return b
	case a == "" || strings.HasSuffix(a, "/"):
		return a + b
	}
	return a + "/" + b
}

// boardFailure is the recurring.GitError for a git here that exited non-zero or was cut short,
// with idle_slots' reason, as recurring's own git calls give it.
func boardFailure(args []string, got iface.GitResult) *recurring.GitError {
	if got.TimedOut {
		return &recurring.GitError{Args: args, Code: got.Code, Why: fmt.Sprintf("timed out after %d s", recurring.GitSeconds), TimedOut: true}
	}
	return &recurring.GitError{Args: args, Code: got.Code, Why: boardWhy(got.Code, got.Stderr)}
}

// boardWhy is idle_slots' reason for a failed git: (stderr.strip().splitlines() or ["exit N"])[0],
// with stderr read as UTF-8 with bad bytes replaced and newlines as text mode reads them. It is the
// rule recurring's gitWhy holds for the git calls there, which that package does not export.
func boardWhy(code int, stderr string) string {
	text := strings.TrimFunc(pytext.Text([]byte(stderr), pytext.DecodeReplace), boardIsSpace)
	if i := strings.IndexFunc(text, boardIsLineBreak); i >= 0 {
		text = text[:i]
	}
	if text == "" {
		return fmt.Sprintf("exit %d", code)
	}
	return text
}

// boardIsSpace reports whether Python's str.isspace, and so str.strip and str.split, takes r as
// whitespace: Go's unicode.IsSpace and the four separators 0x1c to 0x1f.
func boardIsSpace(r rune) bool {
	return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f
}

// boardIsLineBreak reports whether Python's str.splitlines ends a line at r. Text mode has already
// made each \r a \n.
func boardIsLineBreak(r rune) bool {
	return strings.ContainsRune("\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029", r)
}
