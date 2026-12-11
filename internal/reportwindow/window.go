// Package reportwindow is a report's time window (status's and next's) in Go, rule for rule from
// bin/lib/merge.sh: the deadline (REPORT_SECONDS and report_start), within's bound for one call, the
// skip file a cut read is named in (report_read), the count of cut reads (report_cuts) and the
// skipped line (report_skipped). report_due stays with status, and the board snapshot report_start
// takes is not this package's.
//
// It is the one Go copy: next's and status's ports both read the window through it. It reads no
// environment: the wiring hands it the report's values from the environment, TMPDIR and its pid, and the time from
// internal/clock. The skip file goes through the store, so a bridged bash read that appends to it
// and the Go that reads it back see the same lines.
//
// While status still runs in bash, bash_compare_test.go runs bash's copy beside this one.
package reportwindow

import (
	"bytes"
	"errors"
	"io/fs"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// DefaultSeconds is REPORT_SECONDS when the report's seconds value is unset or not a whole number above 0.
const DefaultSeconds = 30

// secondsPattern is merge.sh's check on the report's seconds value: a whole number above 0, with no
// leading zero. A 0, a negative or a word would put the deadline at the start, so every read would
// be skipped unrun.
var secondsPattern = regexp.MustCompile(`^[1-9][0-9]*$`)

// numberPattern is the plain decimal number a bound may be: an optional sign, digits with at most one
// point, and an optional exponent. It keeps out what strconv.ParseFloat takes and within's perl
// reads otherwise: inf, nan, hex and underscores.
var numberPattern = regexp.MustCompile(`^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?$`)

// deadlineMark starts within's deadline form, `@<epoch>`, as report_read passes it.
const deadlineMark = "@"

// minLeft is the least time left at a deadline for a call to start: under a millisecond, within
// exits 142 at once and never runs it.
const minLeft = time.Millisecond

// minBound is the least a bound in seconds gives a call: within raises a smaller one to it.
const minBound = time.Second

// endDigits is how many digits after the point REPORT_END has: an epoch to the millisecond, as
// report_start's printf "%.3f" writes it. bash's SECONDS counts whole seconds, which would put a cut
// up to a second late.
const endDigits = 3

// skipPrefix starts the skip file's name in TMPDIR, as report_start names it.
const skipPrefix = "swarm-report."

// defaultTmp is the folder the skip file goes in when TMPDIR is unset or empty.
const defaultTmp = "/tmp"

// skippedLead and skippedSep make the skipped line, as report_skipped prints it.
const (
	skippedLead = "skipped (over "
	skippedMid  = " s): "
	skippedSep  = ", "
)

// Env is what the wiring reads for a report: its values as the environment has them
// ("" for unset), TMPDIR, and the process's pid, which names the skip file.
type Env struct {
	Seconds  string // the report's seconds, which REPORT_SECONDS is parsed from
	End      string // the deadline a bash report already set (its REPORT_END), which an entry it bridges keeps
	SkipFile string // the bash report's skip file (its REPORT_SKIP_FILE), which an entry it bridges appends to
	TmpDir   string // TMPDIR
	PID      int    // the process's pid
}

// Window is one report's deadline and skip file, as report_start leaves REPORT_SECONDS, REPORT_END
// and REPORT_SKIP_FILE.
type Window struct {
	Seconds  int    // REPORT_SECONDS: how long the report's reads may take, which the skipped line names
	End      string // REPORT_END: the deadline, epoch seconds to the millisecond
	SkipFile string // REPORT_SKIP_FILE: where each cut read's name goes, one a line
}

// Seconds is REPORT_SECONDS for a seconds value of v: v when it is a whole number above 0,
// else DefaultSeconds, so "", 0, -5, x and 2.5 are all 30. One too big for an int is 30 too, where
// bash would keep it.
func Seconds(v string) int {
	if !secondsPattern.MatchString(v) {
		return DefaultSeconds
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return DefaultSeconds
	}
	return n
}

// Start is report_start's window: the reads have Seconds(env.Seconds) from now, and the skip file
// is TMPDIR/swarm-report.<pid>.<end>, named for the process and the deadline so each report has its
// own. A set env.End is the deadline in place of now's, and a set env.SkipFile the skip file, as a
// bash report hands both to an entry it bridges. now comes from internal/clock. Start makes no file:
// the first cut read makes it, so a report that cuts nothing leaves none behind.
func Start(env Env, now time.Time) Window {
	w := Window{Seconds: Seconds(env.Seconds), End: env.End, SkipFile: env.SkipFile}
	if w.End == "" {
		w.End = strconv.FormatFloat(epoch(now)+float64(w.Seconds), 'f', endDigits, 64)
	}
	if w.SkipFile == "" {
		tmp := env.TmpDir
		if tmp == "" {
			tmp = defaultTmp
		}
		w.SkipFile = tmp + "/" + skipPrefix + strconv.Itoa(env.PID) + "." + w.End
	}
	return w
}

// Left is the bound for one of the report's reads at now: Bound at the window's deadline.
func (w Window) Left(now time.Time) (time.Duration, bool) {
	return Bound(deadlineMark+w.End, now)
}

// Bound is within's bound for a call at now, and whether the call runs at all. spec is `@<epoch>`, a
// deadline: the time left before it, with no floor, and a call with under a millisecond left never
// runs, as within then exits 142 at once. Otherwise spec is seconds, raised to at least 1. A spec
// that is no plain number is a deadline already passed, or 1 second: within's perl reads a word as
// 0, and Bound reads "12abc", which perl reads as 12, the same way.
func Bound(spec string, now time.Time) (time.Duration, bool) {
	if at, ok := strings.CutPrefix(spec, deadlineMark); ok {
		left := number(at) - epoch(now)
		d := duration(left)
		return d, d >= minLeft
	}
	d := duration(number(spec))
	if d < minBound {
		d = minBound
	}
	return d, true
}

// Cut is report_read's record of a read cut at the deadline, or never started past it: name, one
// line, added to the skip file. A window with no skip file records nothing.
func (w Window) Cut(store iface.Store, name string) error {
	if w.SkipFile == "" {
		return nil
	}
	return store.AppendLine(w.SkipFile, name)
}

// Cuts is report_cuts: how many reads were cut since the window started or since the last Skipped,
// the skip file's line count, 0 when there is no file. A count that changed between two calls means
// a read between them was cut. A skip file that is there but cannot be read is an error, so a caller
// that fails closed on a cut can fail closed on it too.
func (w Window) Cuts(store iface.Store) (int, error) {
	data, err := w.read(store)
	if err != nil {
		return 0, err
	}
	return bytes.Count(data, []byte("\n")), nil
}

// Skipped is report_skipped: `skipped (over <Seconds> s): <names>`, each cut read named once in the
// order it was first cut, or "" when none was. It removes the skip file, so a read cut after it is
// named alone by the next call. A skip file that cannot be read is removed all the same, and its
// error comes back with "".
func (w Window) Skipped(store iface.Store) (string, error) {
	data, err := w.read(store)
	if w.SkipFile != "" {
		if rmErr := store.Remove(w.SkipFile); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) && err == nil {
			err = rmErr
		}
	}
	if err != nil || len(data) == 0 {
		return "", err
	}
	seen := map[string]bool{}
	var names []string
	for _, n := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	joined := strings.Join(names, skippedSep)
	if joined == "" {
		return "", nil
	}
	return skippedLead + strconv.Itoa(w.Seconds) + skippedMid + joined, nil
}

// read is the skip file's bytes: none when the window has none or the file is not there.
func (w Window) read(store iface.Store) ([]byte, error) {
	if w.SkipFile == "" {
		return nil, nil
	}
	data, err := store.ReadFile(w.SkipFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// number is s as seconds when it is a plain decimal number (numberPattern), else 0.
func number(s string) float64 {
	if !numberPattern.MatchString(s) {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0 // only an exponent past a float64's range gets here
	}
	return v
}

// duration is seconds as a Duration, held inside the range a Duration can hold.
func duration(seconds float64) time.Duration {
	ns := seconds * float64(time.Second)
	switch {
	case ns >= math.MaxInt64:
		return math.MaxInt64
	case ns <= math.MinInt64:
		return math.MinInt64
	}
	return time.Duration(ns)
}

// epoch is t as epoch seconds with its fraction, as Time::HiRes::time gives it.
func epoch(t time.Time) float64 {
	return float64(t.UnixNano()) / float64(time.Second)
}
