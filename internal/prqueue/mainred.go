package prqueue

// mainred.go is bin/lib/lifecycle.sh's main_red_lines, rule for rule: the lead queue's `main-red:`
// lines, one per red base, each with the exit that fix-main-<short sha> stands at. The binary's
// _main-red-lines entry runs it (cmd/swarm/lead_lines.go), and the lead queue's _lead-queue runs that
// in-process (cmd/swarm/lead_queue.go). It
// reads LEAD_BASES, LEAD_FIXES and the board through the store, never gh.
//
// red_mains' rows and main_red's pick are data the caller passes in, read before the entry starts, as
// bash reads them before its loop. ci_data is a func the caller gives.
//
// Inputs the Go reads differently, none of which a run writes: a repo, base or sha with a backslash,
// whose escapes awk's -v reads when it looks the head up in LEAD_FIXES; and a sha with a byte past
// ASCII, which bash under a UTF-8 locale cuts to seven characters where the Go cuts seven bytes.
//
// Two rules the bash never had. A LEAD_FIXES row with no run running, FixBound past its head's first red
// read and its last start, reads as failed (mainredFixAge), where bash waited on a run that never came.
// And a logged red with no story gives way to the base's newer head (mainredNewer), where bash said to
// fix the base by hand while the merged fix's own checks still ran.

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/next"
)

const (
	mainredShort    = 7              // the characters of a sha a line and a story's slug name
	mainredSlug     = "fix-main-"    // a fix-main story's slug, before its short sha
	mainredStories  = "/stories/"    // the board's story folder, between BOARD and the slug
	mainredSuffix   = ".md"          // a story file's suffix
	mainredRed      = "red"          // a LEAD_BASES row's verdict for a red head
	mainredHeldFor  = "held_for"     // the key that holds a story for the lead
	mainredStatus   = "status"       // the key a story's status is under
	mainredReview   = "review"       // the status of a story whose PR waits on review
	mainredFailed   = "failed"       // LEAD_FIXES' state once every fix-main run failed
	mainredSkip     = "skip"         // LEAD_FIXES' state for a head red only on checks the base does not require
	mainredRun      = "run"          // LEAD_FIXES' state for a head whose run the last poll saw running
	mainredFixAt    = 3              // LEAD_FIXES' column for when the head first read red, counted from 0
	mainredFixStart = 6              // LEAD_FIXES' column for when its last run started, 0 for none
	mainredFixState = 7              // LEAD_FIXES' state column, counted from 0: awk's $8
	mainredBaseSHA  = 2              // LEAD_BASES' head column, counted from 0
	mainredVerdict  = 3              // LEAD_BASES' verdict column, counted from 0
	mainredReadAt   = 4              // LEAD_BASES' column for when the head first read so, counted from 0
	mainredChecksAt = 5              // LEAD_BASES' first checks column, counted from 0: awk's $6
	mainredLine     = "main-red: "   // the line's kind
	mainredExit     = "), exit: "    // between the checks and the exit
	mainredIFS      = " \t\n"        // bash's default IFS, which read splits on
	mainredBlanks   = " \t\n"        // what awk's default FS splits on
	mainredLogDir   = ".swarm/lead/" // where a fix-main run's log is, under the project
)

// mainredPendingMax is how long a newer head may read pending and still hide the red before it. A head
// with no check run reads pending too, and one that never gets any would hide the red for good.
const mainredPendingMax = 2 * time.Hour

// MainRedReads is what MainRedLines reads. Ready's Graph.Reader reads the board's front matter and,
// through its Store, LEAD_BASES, LEAD_FIXES and whether a story file is there; Ready itself answers
// buildable_story and one_off_started. BasesFile is LEAD_BASES and FixesFile LEAD_FIXES. CIData is
// `ci_data <<< "<checks>"` as $( ) gives it: the checks, with the here-string's newline, cut fit to
// quote, with the trailing newlines dropped.
type MainRedReads struct {
	Ready     next.ReadyDeps
	BasesFile string
	FixesFile string
	CIData    func(checks string) string
	// Now dates a LEAD_BASES row's pending head (mainredPendingMax) and, with FixBound, a LEAD_FIXES
	// row: FixBound is how long a fix-main run may live (leadstart.FixSeconds), and a row whose run is
	// not running that is older reads as failed.
	Now      func() time.Time
	FixBound time.Duration
}

// MainRedLines is main_red_lines: `main-red: <short sha> <owner/repo> <base> (<red checks>), exit:
// <exit>`, one line per red base. reds is "$(red_mains)", the red mains no main-green has cleared,
// `<sha> <owner/repo> <base> <checks>` a row; pick is "$(main_red)", whose first word is the sha of the
// red main next builds the fix of first.
//
// The rows are each of reds, then each LEAD_BASES row read red whose `<owner/repo> <base>` no row of
// reds names. A row with no base is skipped. One with no story on the board gives way to the base's
// newer head (mainredNewer): no line while that head is pending, and that head's own line once it is
// red. The exit follows fix-main-<short sha>'s story file:
//   - with no file, LEAD_FIXES' state for the head: failed, a run going or due, or skip or none; a run
//     due whose row is FixBound old has no run writing the story, and reads as failed (mainredFixAge);
//   - held_for: set, or escalated: it waits on the lead;
//   - its build begun (next's OneOffStarted) or in review: wait for it to merge;
//   - buildable (next's BuildableStory): next names it first, or after the pick's when pick is
//     another sha;
//   - otherwise it is not one next builds.
//
// A front-matter read that fails is one bash prints an error for and reads as no value: the rule goes
// on with "" for it, and every such error comes back, joined, beside the lines. LEAD_BASES and
// LEAD_FIXES are read as bash's 2>/dev/null reads them: one that cannot be read is empty, with no error.
func (r MainRedReads) MainRedLines(reds, pick string) ([]string, error) {
	pick, _, _ = strings.Cut(pick, " ")
	st := r.Ready.Graph.Reader.Store
	board := r.Ready.Graph.Reader.Board
	fixes, bases := mainredRead(r, r.FixesFile), mainredRead(r, r.BasesFile)
	storyOf := func(sha string) (slug, file string, there bool) {
		slug = mainredSlug + mainredCut(sha)
		file = board + mainredStories + slug + mainredSuffix
		info, err := st.Stat(file)
		return slug, file, err == nil && info.Mode().IsRegular()
	}
	var out []string
	var errs []error
	for _, row := range mainredRows(reds, bases) {
		sha, repo, base, checks := mainredSplit(row)
		if base == "" {
			continue
		}
		slug, file, there := storyOf(sha)
		if !there {
			var pending bool
			if sha, checks, pending = r.mainredNewer(bases, repo, base, sha, checks); pending {
				continue
			}
			slug, file, there = storyOf(sha)
		}
		short := mainredCut(sha)
		var exit string
		if !there {
			exit = mainredNoStory(r.mainredFixAge(mainredFixRow(fixes, repo, base, sha)), short, base)
		} else {
			var err error
			exit, err = r.mainredStory(file, slug, sha, pick)
			if err != nil {
				errs = append(errs, err)
			}
		}
		out = append(out, mainredLine+short+" "+repo+" "+base+" ("+r.CIData(checks)+mainredExit+exit)
	}
	return out, errors.Join(errs...)
}

// mainredNewer is the head the line of a red with no story is for, and its checks. LEAD_BASES' row for
// the base holds the head the last heads pass read. Where that is another commit than sha, it is what
// was merged since, the red's own fix as a rule: pending is true while it reads pending, for
// mainredPendingMax, and a red one takes the line. Any other row leaves sha and its checks as they are.
func (r MainRedReads) mainredNewer(bases, repo, base, sha, checks string) (head, headChecks string, pending bool) {
	for _, line := range strings.Split(bases, "\n") {
		f := mainredFields(line)
		if mainredField(f, 0) != repo || mainredField(f, 1) != base {
			continue
		}
		switch now := mainredField(f, mainredBaseSHA); {
		case now == sha:
		case mainredField(f, mainredVerdict) == mainredRed:
			return now, strings.Join(f[min(mainredChecksAt, len(f)):], " "), false
		case mainredField(f, mainredVerdict) == basesPending:
			at, err := strconv.ParseInt(mainredField(f, mainredReadAt), 10, 64)
			return sha, checks, err == nil && r.Now().Sub(time.Unix(at, 0)) < mainredPendingMax
		}
		break
	}
	return sha, checks, false
}

// mainredStory is the exit for a head whose fix-main story file is there, read in bash's order, each
// test stopping at the first that holds.
func (r MainRedReads) mainredStory(file, slug, sha, pick string) (string, error) {
	rd := r.Ready.Graph.Reader
	var errs []error
	note := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	held, _, err := rd.GetFM(file, mainredHeldFor)
	note(err)
	waits := strings.TrimRight(string(held), "\n") != ""
	if !waits {
		esc, err := boardstate.IsEscalated(rd, file)
		note(err)
		waits = esc
	}
	if waits {
		return slug + " waits on the lead: handle its held: or escalated: line", errors.Join(errs...)
	}
	started, err := r.Ready.OneOffStarted(slug)
	note(err)
	if !started {
		status, _, err := rd.FM(file, mainredStatus)
		note(err)
		started = strings.TrimRight(string(status), "\n") == mainredReview
	}
	if started {
		return "wait for " + slug + ", whose build has started, to merge", errors.Join(errs...)
	}
	buildable, err := r.Ready.BuildableStory(file)
	note(err)
	switch {
	case !buildable:
		return slug + " is not one next builds: check its status and kind", errors.Join(errs...)
	case pick == "" || pick == sha:
		return "build " + slug + ", which next names first", errors.Join(errs...)
	default:
		return "build " + slug + ", which next names after " + mainredSlug + mainredCut(pick), errors.Join(errs...)
	}
}

// mainredNoStory is the exit for a head with no fix-main story, by its LEAD_FIXES state: what
// main_red_fix wrote for that head this poll, as mainredFixAge reads it.
func mainredNoStory(state, short, base string) string {
	slug := mainredSlug + short
	switch {
	case state == mainredFailed:
		return "read " + mainredLogDir + slug + ".log, as no run wrote " + slug + ", then fix " + base + " by hand"
	case state != "" && state != mainredSkip:
		return "wait for " + slug + ", which a fix-main run is writing and next then names first"
	default:
		return "fix " + base + " by hand, as no fix-main story covers it yet"
	}
}

// mainredRead is path's text, or "" when it cannot be read, as awk with 2>/dev/null reads it.
func mainredRead(r MainRedReads, path string) string {
	b, err := r.Ready.Graph.Reader.Store.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

// mainredRows is the loop's input: printf '%s\n' "${reds}", each line as it is, then awk's rows from
// LEAD_BASES: `<sha> <owner/repo> <base> <checks>` for each row whose verdict is red and whose
// `<owner/repo> <base>` no line of reds with a field names, its checks (fields 6 on) joined by single
// spaces.
func mainredRows(reds, bases string) []string {
	rows := strings.Split(reds, "\n")
	logged := map[string]bool{}
	for _, line := range rows {
		f := mainredFields(line)
		if len(f) > 0 {
			logged[mainredField(f, 1)+" "+mainredField(f, 2)] = true
		}
	}
	for _, line := range strings.Split(bases, "\n") {
		f := mainredFields(line)
		if mainredField(f, mainredVerdict) != mainredRed || logged[mainredField(f, 0)+" "+mainredField(f, 1)] {
			continue
		}
		c := ""
		for _, w := range f[min(mainredChecksAt, len(f)):] {
			c += " " + w
		}
		rows = append(rows, mainredField(f, mainredBaseSHA)+" "+mainredField(f, 0)+" "+mainredField(f, 1)+c)
	}
	return rows
}

// mainredFixRow is LEAD_FIXES' row for the head, the fields of the first row whose first three are
// repo, base and sha, or nil.
func mainredFixRow(fixes, repo, base, sha string) []string {
	for _, line := range strings.Split(fixes, "\n") {
		f := mainredFields(line)
		if mainredField(f, 0) == repo && mainredField(f, 1) == base && mainredField(f, 2) == sha {
			return f
		}
	}
	return nil
}

// mainredFixAge is the row's state, awk's $8, or failed for a row whose run is not running (a state
// but run, skip or failed) once FixBound has passed since the later of the head's first red read and
// its last run's start. Nothing writes the story then: a run that ended with none, or a start that a
// merge, an unnamed repo or an unread process list held back, poll after poll. A row whose first red
// read is no epoch keeps its state.
func (r MainRedReads) mainredFixAge(f []string) string {
	state := mainredField(f, mainredFixState)
	if state == "" || state == mainredRun || state == mainredSkip || state == mainredFailed {
		return state
	}
	at, err := strconv.ParseInt(mainredField(f, mainredFixAt), 10, 64)
	if err != nil {
		return state
	}
	started, _ := strconv.ParseInt(mainredField(f, mainredFixStart), 10, 64)
	if r.Now().Sub(time.Unix(max(at, started), 0)) < r.FixBound {
		return state
	}
	return mainredFailed
}

// mainredFields is line split as awk's default FS splits it.
func mainredFields(line string) []string {
	return strings.FieldsFunc(line, func(c rune) bool { return strings.ContainsRune(mainredBlanks, c) })
}

// mainredField is awk's $(i+1): f's field i, or "" past its last.
func mainredField(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

// mainredSplit is `read -r sha repo base checks` over line: three words split by IFS, then the rest
// with its IFS blanks cut from both ends.
func mainredSplit(line string) (sha, repo, base, checks string) {
	rest := line
	word := func() string {
		rest = strings.TrimLeft(rest, mainredIFS)
		i := strings.IndexAny(rest, mainredIFS)
		if i < 0 {
			w := rest
			rest = ""
			return w
		}
		w := rest[:i]
		rest = rest[i:]
		return w
	}
	sha, repo, base = word(), word(), word()
	return sha, repo, base, strings.Trim(rest, mainredIFS)
}

// mainredCut is ${s:0:7}.
func mainredCut(s string) string {
	if len(s) > mainredShort {
		return s[:mainredShort]
	}
	return s
}
