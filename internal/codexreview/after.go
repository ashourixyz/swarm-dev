package codexreview

import (
	"bytes"
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// AfterTailLines is how many of a failed codex's last lines KeepTail keeps, bin/swarm.sh's
// CODEX_TAIL_LINES.
const AfterTailLines = 20

// afterTailStamp is the layout of the tail file's dated header, date -u +%Y-%m-%dT%H:%M:%SZ.
const afterTailStamp = "2006-01-02T15:04:05Z"

// The kinds of limit that stopped codex, as codex_limit and the poll's unreachable check name them.
const (
	AfterUsage       = "usage"
	AfterRate        = "rate"
	AfterUnreachable = "unreachable"
)

// The ways a run ends, codex= on codex-review's own events.tsv line (codex_end).
const (
	AfterReviewed = "reviewed"
	AfterFailed   = "failed"
	AfterPrompted = "prompted"
	AfterSkipped  = "skipped"
)

// AfterTail is what KeepTail keeps: the project, the story codex-review runs for, or else the base the file is
// named for, codex's log and exit, the caller's pid for the temp file's name, and the time for the header.
type AfterTail struct {
	Project string
	Story   string
	Base    string
	Log     string
	Exit    int
	Pid     int
	Now     time.Time
}

// KeepTail is codex_keep_tail: it keeps a failed codex's last AfterTailLines lines in
// <project>/.swarm/codex/<story, or base with each byte not in [A-Za-z0-9.-] a dash>.tail, under a line
// with the time and the exit, replacing the last one. It writes <file>.<pid>.tmp at 0600 and renames it
// into place, so two runs that fail together each replace the file whole. A folder it makes is 0700, as
// mkdir -p under umask 077 made it. A file it cannot keep gives the warning it returns, never a failure;
// it returns "" once the file is in place.
func KeepTail(s iface.Store, t AfterTail) string {
	name := t.Story
	if name == "" {
		name = afterSafeName(t.Base)
	}
	dir := filepath.Join(t.Project, ".swarm", "codex")
	file := filepath.Join(dir, name+".tail")
	if afterKeep(s, t, dir, file) != nil {
		return "swarm: could not keep codex's last lines in " + file
	}
	return ""
}

// afterKeep makes the folders, writes the temp file and renames it over file, removing the temp file
// when the rename fails.
func afterKeep(s iface.Store, t AfterTail, dir, file string) error {
	for _, d := range []string{filepath.Dir(dir), dir} {
		if _, err := s.Stat(d); errors.Is(err, fs.ErrNotExist) {
			if err := s.MakePrivateDir(d); err != nil {
				return err
			}
		}
	}
	log, err := s.ReadFile(t.Log)
	if err != nil {
		return err
	}
	head := "# " + t.Now.UTC().Format(afterTailStamp) + " codex exited " + strconv.Itoa(t.Exit) +
		"; its last " + strconv.Itoa(AfterTailLines) + " lines:\n"
	tmp := file + "." + strconv.Itoa(t.Pid) + ".tmp"
	if err := s.WritePrivate(tmp, append([]byte(head), afterLastLines(log, AfterTailLines)...)); err != nil {
		_ = s.Remove(tmp)
		return err
	}
	if err := s.Rename(tmp, file); err != nil {
		_ = s.Remove(tmp)
		return err
	}
	return nil
}

// afterSafeName is ${1//[^A-Za-z0-9.-]/-} under LC_ALL=C: each byte outside the set becomes a dash.
func afterSafeName(base string) string {
	b := []byte(base)
	for i, c := range b {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-'
		if !ok {
			b[i] = '-'
		}
	}
	return string(b)
}

// afterLastLines is tail -n n: the last n lines of b, a last line with no newline counted as one.
func afterLastLines(b []byte, n int) []byte {
	end := len(b)
	if end > 0 && b[end-1] == '\n' {
		end--
	}
	i := end
	for seen := 0; i > 0; i-- {
		if b[i-1] == '\n' {
			if seen++; seen == n {
				break
			}
		}
	}
	return bytes.Clone(b[i:])
}

// AfterRun is what codex_review knows once a run of codex has ended.
type AfterRun struct {
	Exit       int    // codex's exit code
	Limit      string // AfterUsage, AfterRate, AfterUnreachable, or "" for none; "" whenever Exit is 0
	Asked      string // codex's first approval or input request line (Asked), "" for none
	Findings   int    // how many finding lines the log holds (Findings), when FindingsOK
	FindingsOK bool   // false when the log could not be read
	Left       int    // seconds left of codex's budget
	Retried    bool   // this run is the rate limit's one retry
	Fallback   bool   // fallback_reviewer names a model
	// RetrySeconds and FallbackMinSeconds are CODEX_RETRY_SECONDS and FALLBACK_MIN_SECONDS, their
	// overrides applied by the caller.
	RetrySeconds       int
	FallbackMinSeconds int
}

// AfterStep is what codex-review does next, in this order: keep the tail, log the incident, then retry,
// start the fallback, or end with End's fields, Message and Exit.
type AfterStep struct {
	KeepTail bool     // keep codex's last lines (KeepTail)
	Incident string   // the incident line's outcome for target codex-<story or base>, "" for none
	Retry    bool     // wait RetrySeconds (codex_retry_wait) and run codex once more
	Fallback bool     // start the fallback reviewer with what is left and codex's exit
	End      []string // codex-review's own event fields, codex= and on a review findings= ("" for no count)
	Message  string   // the stderr line, without die's "swarm: " when Die
	Die      bool     // end as die does, exit 1
	Exit     int
}

// After is the table codex_review runs after each run of codex (bin/swarm.sh's lines from the first
// codex_keep_tail to the loop's last return): prompted, reviewed or failed when no limit stopped codex;
// otherwise the incident, one rate-limit retry while Left covers RetrySeconds and FallbackMinSeconds
// (never on the retry), the fallback, or the skip.
func After(r AfterRun) AfterStep {
	st := AfterStep{KeepTail: r.Exit != 0}
	if r.Limit == "" {
		return afterNoLimit(r, st)
	}
	if r.Limit == AfterUnreachable {
		st.Incident = "codex-unreachable"
		if !r.Fallback {
			return afterSkip(st, "codex skipped: unreachable", true, 1)
		}
	} else if !r.Retried || r.Limit != AfterRate {
		// A rate limit on the retry is the first one still: it gets no incident of its own.
		st.Incident = "codex-limit: " + r.Limit + " limit"
	}
	if !r.Retried && r.Limit == AfterRate && r.Left >= r.RetrySeconds+r.FallbackMinSeconds {
		st.Retry = true
		return st
	}
	if r.Fallback {
		st.Fallback = true
		return st
	}
	return afterSkip(st, "", false, r.Exit)
}

// afterNoLimit is the rows for a run no limit stopped: prompted, reviewed or failed.
func afterNoLimit(r AfterRun, st AfterStep) AfterStep {
	if r.Asked != "" {
		st.KeepTail = true
		st.End = []string{"codex=" + AfterPrompted}
		st.Message = "codex did not review: it asked for approval or input, which codex-review never gives (" + r.Asked + ")"
		st.Die, st.Exit = true, 1
		return st
	}
	if r.Exit != 0 {
		st.End = []string{"codex=" + AfterFailed}
		st.Message = "codex did not review: codex exited " + strconv.Itoa(r.Exit)
		st.Exit = r.Exit
		return st
	}
	count := ""
	if r.FindingsOK {
		count = strconv.Itoa(r.Findings)
	}
	st.End = []string{"codex=" + AfterReviewed, "findings=" + count}
	return st
}

// afterSkip ends the run skipped, with msg on stderr when there is one.
func afterSkip(st AfterStep, msg string, die bool, exit int) AfterStep {
	st.End = []string{"codex=" + AfterSkipped}
	st.Message, st.Die, st.Exit = msg, die, exit
	return st
}
