package boardpull

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// PullMove is one key KeyMoves gives. With given false it is a key whose Value moves into the item's
// state (key_moves' <key><tab><value>); with given true it is a status or prs whose uncommitted Value
// the pull drops for Incoming, an empty one as (none) (key_moves given's three columns).
type PullMove struct{ Key, Value, Incoming string }

// PullIn is what Pull reads and runs through. Every path is from the project's root, as git status
// prints it. The funcs are bash's helpers, which the caller gives (Keys has the first four):
//   - KeysOnly is keys_only <path>: the tracked file's edit changes only SET_FM_KEYS lines.
//   - KeyMoves is key_moves <path> [given]: its error is key_moves' failure (HEAD's file unread, or
//     the upstream's read cut at LocalBound).
//   - KeysMeetBase is keys_meet_base <path>: meet is its 0, no meet its 1, and the error its 2.
//   - BoardStory is board_story <path>: the slug when the path is one story file on the board, else "".
//   - OnBoard is on_board_paths, merge.OnBoard, given the path and BoardPaths.
//   - StateSet is state_set <item> <pairs>, <item> absolute: when it fails it says why on stderr itself,
//     as state_set's die does.
//   - Record is record_event: one events.tsv line, its failure ignored as record_event ignores it.
type PullIn struct {
	Repo           iface.Repo
	Store          iface.Store
	Stdout, Stderr io.Writer
	NetBound       time.Duration // the fetch's bound
	LocalBound     time.Duration // every other git call's
	Project        string        // PROJECT_DIR
	BoardRel       string        // board_rel: "" for a board at the root, else the board's path with a trailing /
	BoardPaths     []string      // board_paths, for a board at the root
	KeysOnly       func(path string) bool
	KeyMoves       func(path string, given bool) ([]PullMove, error)
	KeysMeetBase   func(path string) (meet bool, err error)
	BoardStory     func(path string) string
	OnBoard        func(path string, board []string) bool
	StateSet       func(item string, pairs []frontmatter.Pair) error
	Record         func(command, target, outcome string, fields ...string)
}

// The paths and words Pull shares with bash.
const (
	pullStopFile  = "/.swarm/pull-failed" // under PROJECT_DIR: the last stop's outcome, until a pull goes in
	pullStateDir  = "/.swarm/board-state/"
	pullStopWord  = "pull-failed: "
	pullUpstream  = "@{upstream}"
	pullNoBlob    = "-" // blob_of's word for no file
	pullItemSufix = ".md"
)

// pullFolders are the board folders whose items keep swarm.sh's keys in state.
var pullFolders = []string{"stories/", "epics/"}

// Pull is pull_board_repo: it pulls the main checkout fast-forward, touching no edit. It is nil once it
// has fetched and there is nothing to pull, or the pull went in. Otherwise it changed nothing, and its
// error is bash's PULL_WHY: why, and what to do before reconcile runs again. It stops when it cannot fetch,
// the pull cannot fast-forward (local commits), or a tracked file the incoming commits change is
// changed here too; that stop logs a pull-failed incident once while the same stop lasts (pullStopFile).
// A story or epic whose edit is only to swarm.sh's keys (KeysOnly) has them moved into its state and
// is checked out, unless KeysMeetBase meets it, which stops the pull as a changed file does. Untracked
// board files with the incoming bytes are removed. When the merge fails, every change is put back.
// Once the pull is in, each given key KeyMoves named gets its line and its key-dropped incident.
func Pull(in PullIn) error {
	if _, ok := in.pullGit(in.NetBound, "fetch", "-q"); !ok {
		return errors.New("cannot fetch; pull it by hand")
	}
	if _, ok := in.pullGit(in.LocalBound, "merge-base", "--is-ancestor", pullUpstream, "HEAD"); ok {
		return nil
	}
	if _, ok := in.pullGit(in.LocalBound, "merge-base", "--is-ancestor", "HEAD", pullUpstream); !ok {
		log, _ := in.pullGit(in.LocalBound, "log", "--format=%h", pullUpstream+"..HEAD")
		return fmt.Errorf("it has commits the base does not (%s), so it cannot fast-forward; pull it by hand", pullPaste(log))
	}
	sorted, err := in.pullSort()
	if err != nil {
		return err
	}
	if len(sorted.stop)+len(sorted.meet) > 0 {
		return in.pullStop(sorted.stop, sorted.meet)
	}
	if err := in.pullIn(sorted.keys); err != nil {
		return err
	}
	_ = in.Store.Remove(in.Project + pullStopFile)
	for _, g := range sorted.given {
		_, _ = fmt.Fprintf(in.Stdout, "reconcile: %s: the pull's %s: %s replaced your uncommitted %s: %s; set it again if you meant it\n",
			g.path, g.Key, g.Incoming, g.Key, g.Value)
		in.pullIncident("key-dropped: "+g.path+" "+g.Key+": "+g.Value+" -> "+g.Incoming, in.BoardStory(g.path))
	}
	return nil
}

// pullGiven is a given key of the file at path.
type pullGiven struct {
	PullMove
	path string
}

// pullSorted is each tracked change the pull touches, sorted: stop and meet stop it, keys move into
// state, and given are the keys the pull will drop.
type pullSorted struct {
	stop, meet, keys []string
	given            []pullGiven
}

// pullSort sorts each tracked change the incoming commits touch, as pull_board_repo's status loop
// does. Its error is the why of a key check that could not tell.
func (in PullIn) pullSort() (pullSorted, error) {
	var s pullSorted
	diff, _ := in.pullGit(in.LocalBound, "diff", "--name-only", "--no-renames", "HEAD", pullUpstream)
	incoming := map[string]bool{}
	for l := range strings.SplitSeq(strings.TrimRight(diff, "\n"), "\n") {
		incoming[l] = true
	}
	status, _ := in.pullGit(in.LocalBound, "status", "--porcelain", "--untracked-files=no")
	for _, line := range pullLines(status) {
		p := ""
		if len(line) > 3 {
			p = line[3:]
		}
		if !incoming[p] {
			continue // the pull leaves it alone
		}
		if !strings.HasPrefix(line, " M") || !in.pullItem(p) || !in.KeysOnly(p) {
			s.stop = append(s.stop, p)
			continue
		}
		meet, err := in.KeysMeetBase(p)
		switch {
		case err != nil:
			return s, fmt.Errorf("cannot read %s at HEAD and upstream to check its keys, so every edit stays; pull it by hand", p)
		case meet:
			s.meet = append(s.meet, p)
		default:
			s.keys = append(s.keys, p)
			given, _ := in.KeyMoves(p, true)
			for _, g := range given {
				s.given = append(s.given, pullGiven{g, p})
			}
		}
	}
	return s, nil
}

// pullItem reports whether p is under the board's stories or epics folder.
func (in PullIn) pullItem(p string) bool {
	for _, f := range pullFolders {
		if strings.HasPrefix(p, in.BoardRel+f) {
			return true
		}
	}
	return false
}

// pullStop logs the stop's pull-failed incident, unless pullStopFile already holds the same stop, and
// gives its why: the board files, the other files and the meet files, in bash's words.
func (in PullIn) pullStop(stop, meet []string) error {
	o := pullStopWord + strings.Join(stop, " ")
	if len(stop) > 0 && len(meet) > 0 {
		o += " "
	}
	o += strings.Join(meet, " ")
	stopFile := in.Project + pullStopFile
	last, _ := in.Store.ReadFile(stopFile)
	if strings.TrimRight(string(last), "\n") != o {
		in.pullIncident(o, in.BoardStory(strings.TrimPrefix(o, pullStopWord)))
		_ = in.Store.WriteLine(stopFile, o)
	}
	var board, other []string
	for _, p := range stop {
		if in.pullOnBoard(p) {
			board = append(board, p)
		} else {
			other = append(other, p)
		}
	}
	var why []string
	if len(board) > 0 {
		why = append(why, "board files are changed here: "+strings.Join(board, " ")+"; land each edit through swarm.sh board-pr, or check the file out to drop it")
	}
	if len(other) > 0 {
		why = append(why, "files outside the board are changed here: "+strings.Join(other, " ")+"; commit or move each change")
	}
	if len(meet) > 0 {
		why = append(why, "swarm.sh's keys are changed here in "+strings.Join(meet, " ")+", and the incoming commits change its depends_on or the same keys; check each file out, and once the pull is in, set its keys again through swarm.sh")
	}
	return errors.New(strings.Join(why, "; "))
}

// pullOnBoard is in_board: p is under the board's folder or, for a board at the root, on its paths.
func (in PullIn) pullOnBoard(p string) bool {
	if in.BoardRel != "" {
		return strings.HasPrefix(p, in.BoardRel)
	}
	return in.OnBoard(p, in.BoardPaths)
}

// pullIn moves each keys file's keys into its state, removes each untracked board file that holds the
// incoming bytes, and merges fast-forward. When a step fails it puts every change back and gives why.
func (in PullIn) pullIn(keys []string) error {
	var undo []pullUndo // each file changed and the blob it was, for pullPutBack
	for _, p := range keys {
		item := in.Project + "/" + p
		b, ok := in.pullBlob(item)
		if ok {
			undo = append(undo, pullUndo{item, b})
			state := in.pullState(p)
			b, ok = in.pullBlob(state)
			if ok {
				undo = append(undo, pullUndo{state, b})
				ok = in.pullKeysToState(p)
			}
		}
		if !ok {
			in.pullPutBack(undo)
			return fmt.Errorf("cannot move swarm.sh's keys in %s into its board state, so every edit stays; fix what the error above names", p)
		}
	}
	others, _ := in.pullGit(in.LocalBound, "ls-files", "--others", "--exclude-standard", "--", in.pullBoard())
	for _, p := range pullLines(others) {
		blob, ok := in.pullGit(in.LocalBound, "rev-parse", "-q", "--verify", pullUpstream+":"+p)
		if !ok {
			continue
		}
		blob = strings.TrimRight(blob, "\n")
		file := in.Project + "/" + p
		want, ok := in.pullGit(in.LocalBound, "cat-file", "blob", blob)
		have, err := in.Store.ReadFile(file)
		if !ok || err != nil || string(have) != want {
			continue
		}
		undo = append(undo, pullUndo{file, blob})
		if err := in.Store.Remove(file); err != nil {
			_, _ = fmt.Fprintln(in.Stderr, "rm: "+err.Error())
		}
	}
	// Fast-forward to the upstream fetched above, which every check here read: a pull would fetch again.
	res, err := in.Repo.Run(iface.GitCall{Dir: in.Project, Bound: in.LocalBound, Args: []string{"merge", "-q", "--ff-only", pullUpstream}})
	if err == nil && !res.TimedOut && res.Code == 0 {
		return nil
	}
	in.pullPutBack(undo)
	out := strings.ReplaceAll(res.Stdout+res.Stderr, "\t", " ")
	return fmt.Errorf("git refused the pull (%s); fix what it names", pullPaste(out))
}

// pullUndo is one file Pull changed and the blob that holds what it was, or pullNoBlob for none.
type pullUndo struct{ file, blob string }

// pullKeysToState is keys_to_state <p>: it moves each of KeyMoves' keys into the item's state, with
// HEAD's value as its base, and checks the file out, so fm reads it as before. It reports whether
// every step worked; the caller puts the file and its state back when one did not.
func (in PullIn) pullKeysToState(p string) bool {
	moves, err := in.KeyMoves(p, false)
	if err != nil {
		return false
	}
	var pairs []frontmatter.Pair
	for _, m := range moves {
		if m.Key != "" {
			pairs = append(pairs, frontmatter.Pair{Key: m.Key, Value: m.Value})
		}
	}
	if _, ok := in.pullGit(in.LocalBound, "checkout", "-q", "--", p); !ok {
		return false
	}
	if len(pairs) > 0 && in.StateSet(in.Project+"/"+p, pairs) != nil {
		return false
	}
	if len(pairs) > 0 {
		_, _ = fmt.Fprintf(in.Stdout, "reconcile: %s changed only swarm.sh's own keys; they are in its board state now, and the file is checked out\n", p)
	} else {
		_, _ = fmt.Fprintf(in.Stdout, "reconcile: %s changed only swarm.sh's own keys, which the pull replaces; the file is checked out\n", p)
	}
	return true
}

// pullState is state_name's STATE_PATH for the item p, a path under a board folder: "" unless p is
// a .md file right in stories or epics.
func (in PullIn) pullState(p string) string {
	for _, f := range pullFolders {
		name, ok := strings.CutPrefix(p, in.BoardRel+f)
		if ok && !strings.Contains(name, "/") && strings.HasSuffix(name, pullItemSufix) {
			return in.Project + pullStateDir + f + strings.TrimSuffix(name, pullItemSufix)
		}
	}
	return ""
}

// pullBlob is blob_of <file>: the id of file's bytes, written to git's object store, or pullNoBlob
// when there is no file. ok is false when git could not write it.
func (in PullIn) pullBlob(file string) (string, bool) {
	if file == "" || !in.Store.IsFile(file) {
		return pullNoBlob, true
	}
	id, ok := in.pullGit(in.LocalBound, "hash-object", "-w", "--no-filters", "--", file)
	return strings.TrimRight(id, "\n"), ok
}

// pullPutBack is put_back: it writes each file back from its blob in git's object store, or removes it
// for pullNoBlob. A file it cannot write back it names on stderr, with the blob that still holds it.
func (in PullIn) pullPutBack(undo []pullUndo) {
	for _, u := range undo {
		if u.blob == pullNoBlob {
			_ = in.Store.Remove(u.file)
			continue
		}
		bytes, ok := in.pullGit(in.LocalBound, "cat-file", "blob", u.blob)
		if err := in.Store.WriteFile(u.file, []byte(bytes)); err != nil || !ok {
			_, _ = fmt.Fprintf(in.Stderr, "reconcile: cannot put %s back; git's blob %s holds it: git cat-file blob %s > %s\n", u.file, u.blob, u.blob, u.file)
		}
	}
}

// pullBoard is BOARD, from BoardRel: the project for a board at the root, else the board's folder.
func (in PullIn) pullBoard() string {
	rel := strings.TrimSuffix(in.BoardRel, "/")
	switch {
	case in.BoardRel == "":
		return in.Project
	case filepath.IsAbs(rel):
		return rel
	}
	return in.Project + "/" + rel
}

// pullIncident is record_incident - <outcome> <slug>: an incident line on no agent, with slug= when
// there is a slug.
func (in PullIn) pullIncident(outcome, slug string) {
	var fields []string
	if slug != "" {
		fields = append(fields, "slug="+slug)
	}
	in.Record("incident", "-", outcome, fields...)
}

// pullGit runs git -C PROJECT_DIR args within bound, its stderr on in.Stderr as bash leaves it on the
// terminal, and gives its stdout and whether it exited 0 within bound.
func (in PullIn) pullGit(bound time.Duration, args ...string) (string, bool) {
	res, err := in.Repo.Run(iface.GitCall{Dir: in.Project, Bound: bound, Args: args})
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, "git: "+err.Error())
		return "", false
	}
	_, _ = io.WriteString(in.Stderr, res.Stderr)
	return res.Stdout, !res.TimedOut && res.Code == 0
}

// pullLines is a while-read loop's lines of out: each line a newline ends, so a last line with none is
// not read.
func pullLines(out string) []string {
	lines := strings.Split(out, "\n")
	return lines[:len(lines)-1]
}

// pullPaste is $(paste -sd' ' <<< "$(cmd)"): out's lines joined by spaces, its trailing newlines gone.
func pullPaste(out string) string {
	return strings.ReplaceAll(strings.TrimRight(out, "\n"), "\n", " ")
}
