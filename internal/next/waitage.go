package next

// waitage.go is since when each thing that waits on the user has waited, read from the records the
// swarm already keeps: the board-state files, events.tsv and git. It writes nothing. A time none of
// them holds is the zero time, which WaitAgeWords says as "age not known", never as 0 or as an older
// record's time.

import (
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// WaitAgeUnknown is what WaitAgeWords says for a time no record holds.
const WaitAgeUnknown = "age not known"

// The events.tsv commands and outcomes the ages read, beside holds.go's.
const (
	waitageKept     = "kept"
	waitageUnblock  = "unblock"
	waitageHeld     = "held:"
	waitageURLSeps  = " ();," // what stands around a PR URL in an outcome
	waitageColAt    = 0
	waitageDay      = 24 * time.Hour
	waitageNotRepo  = "not a git repository" // git's words for a board outside git, under LC_ALL=C
	waitageNoCommit = "does not have any commits yet"
	waitageOrigin   = "refs/remotes/origin/"
	waitageCommit   = "\x00" // starts each commit's line in the log, as no diff line does
	waitageOldFile  = "--- "
	waitageNewFile  = "+++ "
	waitageNoFile   = "/dev/null" // the new file of a deletion
	waitageHunkHead = "@@ "
)

// waitageMoves are the commands, less any :<cause>, that can move a story's status in the board state.
var waitageMoves = []string{waitageUnblock, "reset", "reconcile", holdEvReview, waitageKept, "close", "escalated", "held"}

// waitageLogArgs is the one git log Items reads: each commit that changed a line starting status: or
// kind:, newest first, as its time and its diff. The whole file is the diff's context, so each side's
// front matter is read as the board reads it, and a status: line in an item's body is no status.
// A deletion is read too, and a move as a deletion and a new file, so a file that takes a gone one's
// name never gets its age, and a moved file's age counts from the move.
var waitageLogArgs = []string{"-c", "core.quotePath=false", "log", "--format=%x00%ct", "-p", "-U1000000",
	"-G^(status|kind):", "--no-renames", "--relative", "--no-prefix", "--no-color", "--no-ext-diff",
	"--no-textconv", "--no-show-signature", "--text", "--", readyStories, readyEpics, waitHLDs}

// WaitAges is what the ages are read from: the board, its state files and events.tsv through Reader,
// and git through Repo, each run killed once Bound passes. Now is the time the ages are read at: a
// record dated after it is not known. Each method gives a time for every name it was asked for, the
// zero time when it is not known, and the reads that failed as its error, for stderr.
type WaitAges struct {
	Reader frontmatter.Reader
	Repo   iface.Repo
	Bound  time.Duration
	Now    time.Time
}

// WaitAgeWords is how long a wait that began at since has lasted at now, rounded down: "12 min", "3 h"
// or "2 d", and "1 min" for one under a minute. A zero since, or one after now, is WaitAgeUnknown.
func WaitAgeWords(since, now time.Time) string {
	age := now.Sub(since)
	switch {
	case since.IsZero() || age < 0:
		return WaitAgeUnknown
	case age < time.Hour:
		return strconv.Itoa(max(1, int(age/time.Minute))) + " min"
	case age < waitageDay:
		return strconv.Itoa(int(age/time.Hour)) + " h"
	}
	return strconv.Itoa(int(age/waitageDay)) + " d"
}

// PRs is since when each PR, by its whole URL, has been in the wait it is in now. holds is
// ProtectedHolds' text, so a hold counts here only while it does there. A PR it names waits since that
// hold began. Any other waits since the newest of its ok review lines and kept lines in events.tsv, or
// with neither, since its newest merge line whose outcome is held:.
func (w WaitAges) PRs(urls []string, holds string) (map[string]time.Time, error) {
	held, heldErr := w.holdTimes(holds)
	rows, rowsErr := w.events()
	reviewed, merges := map[string]time.Time{}, map[string]time.Time{}
	for _, row := range rows {
		out, into := eventsoutcome.Outcome(row), reviewed
		switch cmd := holdCol(row, holdColCommand); {
		case (cmd == holdEvReview || cmd == waitageKept) && strings.HasPrefix(out, holdEvOK):
		case cmd == holdEvMerge && strings.HasPrefix(out, waitageHeld):
			into = merges
		default:
			continue
		}
		at := waitageRowTime(row)
		for _, u := range append(strings.FieldsFunc(out, waitageURLSep), holdCol(row, holdColTarget)) {
			if at.After(into[u]) {
				into[u] = at
			}
		}
	}
	ages := make(map[string]time.Time, len(urls))
	for _, u := range urls {
		at, ok := held[u]
		if !ok {
			at, ok = reviewed[u]
		}
		if !ok {
			at = merges[u]
		}
		ages[u] = w.known(at)
	}
	return ages, errors.Join(heldErr, rowsErr)
}

func waitageURLSep(r rune) bool { return strings.ContainsRune(waitageURLSeps, r) }

// holdTimes is when each PR holds names was held, from the protected: entries whose line is in holds.
// One whose entry or time cannot be read is there with the zero time, so an older record is never
// given for it.
func (w WaitAges) holdTimes(holds string) (map[string]time.Time, error) {
	lines := strings.Split(strings.TrimSuffix(holds, "\n"), "\n")
	times := map[string]time.Time{}
	for _, l := range lines {
		if u, _, ok := strings.Cut(l, " "); ok {
			times[u] = time.Time{}
		}
	}
	if len(times) == 0 {
		return times, nil
	}
	files, err := ProtectedHoldsDeps{Store: w.Reader.Store, Board: w.Reader.Board, ProjectDir: w.Reader.ProjectDir}.stateFiles()
	errs := []error{err}
	for _, f := range files {
		b, err := w.Reader.Store.ReadFile(f)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, l := range strings.Split(string(b), "\n") {
			v, ok := strings.CutPrefix(l, mergeRowsKey)
			if !ok {
				continue
			}
			for _, e := range strings.Split(strings.TrimLeft(v, " "), mergeRowsSep) {
				var line strings.Builder
				mergeRowsEntries(&line, e, false, nil, nil)
				if line.Len() == 0 || !slices.Contains(lines, strings.TrimSuffix(line.String(), "\n")) {
					continue
				}
				word := mergeRowsWords(e)
				if at := waitageUnix(word[2]); at.After(times[word[0]]) {
					times[word[0]] = at
				}
			}
		}
	}
	return times, errors.Join(errs...)
}

// Items is since when each board item, by its file, has had the status it has now: the time of the
// newest commit that changed it, from one git log for them all. A ready story that an unblock line
// later than its commits readied waits since that line. It is not known for a file no commit changed the
// status of, a status or kind git has not committed, a kind changed after the status (that change may
// be what made the item the user's), and a status the board state holds or an event moved with no
// unblock line to date it. A board outside git gives no error.
func (w WaitAges) Items(files []string) (map[string]time.Time, error) {
	ages := make(map[string]time.Time, len(files))
	for _, f := range files {
		ages[f] = time.Time{}
	}
	if len(files) == 0 {
		return ages, nil
	}
	rows, err := w.events()
	if err != nil {
		return ages, err // a move no one can see would leave an older commit's time
	}
	log, err := w.git(w.Reader.Board, waitageLogArgs)
	if err != nil || log == "" {
		return ages, err
	}
	changes, moves := w.changes(log), waitageLastMoves(rows)
	var errs []error
	for _, f := range files {
		rel := strings.TrimPrefix(f, w.Reader.Board+"/")
		var move []string
		if strings.HasPrefix(rel, readyStories+"/") {
			move = moves[readySlug(f)]
		}
		at, err := w.item(f, changes[rel], move)
		errs = append(errs, err)
		ages[f] = w.known(at)
	}
	return ages, errors.Join(errs...)
}

// item is Items' rule for one file, its change in git and the last event that moved its status.
func (w WaitAges) item(file string, c waitageChange, move []string) (time.Time, error) {
	data, err := w.Reader.Store.ReadFile(file)
	if err != nil {
		return time.Time{}, err
	}
	status, _, statusErr := w.Reader.GetFM(file, readyKeyStatus)
	kind, _, kindErr := w.Reader.GetFM(file, readyKeyKind)
	if err := errors.Join(statusErr, kindErr); err != nil {
		return time.Time{}, err
	}
	fileStatus := w.text(string(data), readyKeyStatus)
	if c.at.IsZero() || c.status != fileStatus || c.kind != waitageValue(kind) {
		return time.Time{}, nil
	}
	moved := waitageRowTime(move)
	switch {
	case waitageValue(status) == readyReady && holdCol(move, holdColCommand) == waitageUnblock &&
		moved.After(c.at) && moved.After(c.kindAt):
		return moved, nil
	case waitageValue(status) != fileStatus, moved.After(c.at), !c.kindAt.IsZero():
		return time.Time{}, nil
	}
	return c.at, nil
}

// waitageChange is what git says of one board file: the status and kind last committed, when that status
// was, and when the kind changed after it (zero when it did not).
type waitageChange struct {
	status, kind string
	at, kindAt   time.Time
}

// changes reads waitageLogArgs' log, newest commit first, as each file's change, by its path under the
// board.
func (w WaitAges) changes(log string) map[string]waitageChange {
	changes := map[string]waitageChange{}
	var at time.Time
	file := ""
	for log != "" {
		var line string
		line, log, _ = strings.Cut(log, "\n")
		switch {
		case strings.HasPrefix(line, waitageCommit):
			at = waitageUnix(line[len(waitageCommit):])
		case strings.HasPrefix(line, waitageOldFile), strings.HasPrefix(line, waitageNewFile):
			// The old name comes first, and stays for a deletion.
			if name := strings.TrimSuffix(line[len(waitageNewFile):], "\t"); name != waitageNoFile {
				file = name
			}
		case strings.HasPrefix(line, waitageHunkHead):
			var was, is string
			was, is, log = waitageSides(log)
			c, seen := changes[file]
			if !c.at.IsZero() {
				continue
			}
			if !seen {
				c.kind = w.text(is, readyKeyKind)
			}
			if s := w.text(is, readyKeyStatus); s != w.text(was, readyKeyStatus) {
				c.status, c.at = s, at
			} else if c.kindAt.IsZero() && w.text(is, readyKeyKind) != w.text(was, readyKeyKind) {
				c.kindAt = at
			}
			changes[file] = c
		}
	}
	return changes
}

// waitageSides is the file before and after the change whose one hunk log starts with, and the log past
// it. A hunk line starts with a space, +, - or \, or is empty under diff.suppressBlankEmpty; what
// follows a hunk starts with none of them.
func waitageSides(log string) (was, is, rest string) {
	var before, after strings.Builder
	for log != "" && strings.IndexByte(" +-\\\n", log[0]) >= 0 {
		var line string
		line, log, _ = strings.Cut(log, "\n")
		mark := byte(' ')
		if line != "" {
			mark, line = line[0], line[1:]
		}
		if mark == ' ' || mark == '-' {
			before.WriteString(line + "\n")
		}
		if mark == ' ' || mark == '+' {
			after.WriteString(line + "\n")
		}
	}
	return before.String(), after.String(), log
}

// Branches is the commit time of each branch's ref on origin, as the last fetch left it, from one git
// for-each-ref for them all: when a row with a branch and no PR was last pushed to. A branch with no
// such ref is not known.
func (w WaitAges) Branches(branches []string) (map[string]time.Time, error) {
	ages := make(map[string]time.Time, len(branches))
	args := []string{"for-each-ref", "--format=%(refname) %(committerdate:unix)"}
	for _, b := range branches {
		ages[b] = time.Time{}
		args = append(args, waitageOrigin+b)
	}
	if len(branches) == 0 {
		return ages, nil // for-each-ref with no name lists every ref
	}
	out, err := w.git(w.Reader.ProjectDir, args)
	for _, l := range strings.Split(out, "\n") {
		ref, at, _ := strings.Cut(l, " ")
		b := strings.TrimPrefix(ref, waitageOrigin)
		if _, asked := ages[b]; asked {
			ages[b] = w.known(waitageUnix(at))
		}
	}
	return ages, err
}

// git is the stdout of one git run in dir, "" with no error when dir is in no git repository, or in one with no
// commit yet.
func (w WaitAges) git(dir string, args []string) (string, error) {
	got, err := w.Repo.Run(iface.GitCall{Dir: dir, Env: []string{"LC_ALL=C"}, Bound: w.Bound, Args: args})
	switch {
	case err != nil:
		return "", errors.New("how long items have waited: git could not run: " + err.Error())
	case got.TimedOut:
		return "", errors.New("how long items have waited: git did not end within " + w.Bound.String())
	case got.Code != 0 && (strings.Contains(got.Stderr, waitageNotRepo) || strings.Contains(got.Stderr, waitageNoCommit)):
		return "", nil
	case got.Code != 0:
		why, _, _ := strings.Cut(strings.TrimSpace(got.Stderr), "\n")
		return "", errors.New("how long items have waited: git exited " + strconv.Itoa(got.Code) + ": " + why)
	}
	return got.Stdout, nil
}

// events is events.tsv's rows, none for a project that has no such file yet.
func (w WaitAges) events() ([][]string, error) {
	b, err := w.Reader.Store.ReadFile(w.Reader.ProjectDir + holdEventsLog)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return FrontEventRows(b), err
}

// waitageLastMoves is the last row of each target whose command can have moved its status: one of
// waitageMoves that went ok, or a review that held the story.
func waitageLastMoves(rows [][]string) map[string][]string {
	last := map[string][]string{}
	for _, row := range rows {
		cmd, _, _ := strings.Cut(holdCol(row, holdColCommand), ":")
		out := eventsoutcome.Outcome(row)
		if slices.Contains(waitageMoves, cmd) && (strings.HasPrefix(out, holdEvOK) || strings.HasPrefix(out, waitageHeld)) {
			last[holdCol(row, holdColTarget)] = row
		}
	}
	return last
}

// known is at, or the zero time when it is after Now.
func (w WaitAges) known(at time.Time) time.Time {
	if at.After(w.Now) {
		return time.Time{}
	}
	return at
}

// text is the front matter's value for key in an item's text.
func (w WaitAges) text(item, key string) string {
	v, _, _ := w.Reader.GetFMText([]byte(item), key) // its error is always nil
	return waitageValue(v)
}

func waitageValue(v []byte) string { return strings.TrimRight(string(v), "\n") }

// waitageRowTime is an events.tsv row's time, the zero time for one that is no time.
func waitageRowTime(row []string) time.Time {
	at, _ := time.Parse(time.RFC3339, holdCol(row, waitageColAt))
	return at
}

// waitageUnix is the time of a count of seconds, the zero time for one that is no positive number.
func waitageUnix(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	return time.Unix(n, 0)
}
