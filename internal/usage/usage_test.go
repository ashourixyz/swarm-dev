package usage

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"
)

// memStore is a Store in memory. A file's mtime is fresh unless the test sets an older one.
type memStore struct {
	files  map[string][]byte
	mtimes map[string]time.Time
}

// freshMtime is the mtime a file gets when its test names none: after every time the tests use.
var freshMtime = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func newMem() *memStore {
	return &memStore{files: map[string][]byte{}, mtimes: map[string]time.Time{}}
}

func (m *memStore) WalkFiles(dir, suffix string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	for p := range m.files {
		if strings.HasPrefix(p, dir+"/") && strings.HasSuffix(p, suffix) {
			out[p] = freshMtime
			if t, ok := m.mtimes[p]; ok {
				out[p] = t
			}
		}
	}
	return out, nil
}

func (m *memStore) ReadFile(path string) ([]byte, error) {
	if b, ok := m.files[path]; ok {
		return b, nil
	}
	return nil, fs.ErrNotExist
}

func (m *memStore) MkdirAll(string) error { return nil }

func (m *memStore) WriteLine(path, line string) error {
	m.files[path] = []byte(line + "\n")
	return nil
}

// rename moves oldpath over newpath, as usage_warned's mv -f does.
func (m *memStore) rename(t *testing.T, oldpath, newpath string) {
	t.Helper()
	b, ok := m.files[oldpath]
	if !ok {
		t.Fatalf("no %s to move", oldpath)
	}
	m.files[newpath] = b
	delete(m.files, oldpath)
}

// at is an ISO time in UTC as epoch seconds.
func at(t *testing.T, s string) float64 {
	t.Helper()
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatal(err)
	}
	return float64(v.UnixMicro()) / 1e6
}

// turnLine is one assistant line of a session log. report.Prices put 1M input tokens at 4 USD on
// Opus and 10 on Fable.
func turnLine(ts, id, model string, input int) string {
	return fmt.Sprintf(`{"timestamp":"%s","type":"assistant","message":{"id":"%s","model":"%s","usage":{"input_tokens":%d,"output_tokens":0}}}`+"\n",
		ts, id, model, input)
}

const (
	projects = "/c/projects"
	state    = "/c/state"
	opus     = "claude-opus-5-5"
	fable    = "claude-fable-5-2"
	million  = 1000000
	// theReading is a /usage reading on 2026-11-12: 30% of the week and 20% of Fable's own limit.
	theReading = "# /usage on 2026-11-12\n2026-11-12T12:00Z 2026-11-17T09:00Z 30 20\n"
	badReading = "2026-11-12T12:00Z 30 20\n"
	theNow     = "2026-11-14T12:00:00Z"
)

// logs is the fixed-clock logs tests/usage_estimate_test.sh once ran usage_estimate.py over: a turn
// before the week, a turn logged on two lines, a line with no usage, and turns before and after the
// reading, one set in a subagent's log.
func logs() *memStore {
	m := newMem()
	m.files[projects+"/-proj/s1.jsonl"] = []byte(turnLine("2026-11-09T12:00:00.000Z", "old", opus, 10*million) +
		turnLine("2026-11-11T10:00:00.000Z", "o1", opus, million) +
		turnLine("2026-11-11T10:00:00.500Z", "o1", opus, million) +
		`{"timestamp":"2026-11-11T10:30:00.000Z","type":"user","message":{"content":"no usage here"}}` + "\n" +
		turnLine("2026-11-11T11:00:00.000Z", "f1", fable, million) +
		turnLine("2026-11-13T10:00:00.000Z", "o2", opus, million))
	m.files[projects+"/-proj/s1/subagents/a.jsonl"] = []byte(turnLine("2026-11-13T11:00:00.000Z", "f2", fable, million) +
		turnLine("2026-11-13T12:00:00.000Z", "f3", fable, million))
	return m
}

// reading reads text as a reading file.
func reading(t *testing.T, m *memStore, text string) (*Reading, string) {
	t.Helper()
	m.files["/c/reading"] = []byte(text)
	r, problem, err := ReadReading(m, "/c/reading")
	if err != nil {
		t.Fatal(err)
	}
	return r, problem
}

// If the fit of Fable's weight apart from the rest breaks, or a message id counts twice, the
// estimate moves off the JSON form's figures and this goes red. At the reading, 4 USD on Opus and 10
// on Fable gave 30% and 20%: Fable 2% per USD of its limit, 0.8 of the week, and Opus the rest, 5.5.
func TestEstimateCalibrated(t *testing.T) {
	m := logs()
	r, _ := reading(t, m, theReading)
	got := Estimate(m, projects, r, at(t, theNow))
	want := Result{Week: 68.0, Fable: 60.0, WeekStart: "2026-11-10T09:00+00:00", Calibrated: "2026-11-12T12:00+00:00",
		WeightFable: 0.8, WeightOther: 5.5}
	if got != want {
		t.Errorf("Estimate = %+v, want %+v", got, want)
	}
}

// Without a reading the week runs from Monday 00:00 UTC and every model counts at its price against
// the guessed limits: (40 + 8 + 30) / 20 and 30 / 8. o1 counted twice would make the week 4.1.
func TestEstimateUncalibrated(t *testing.T) {
	m := logs()
	got := Estimate(m, projects, nil, at(t, theNow))
	want := Result{Week: 3.9, Fable: 3.8, WeekStart: "2026-11-09T00:00+00:00", WeightFable: 0.05, WeightOther: 0.05}
	if got != want {
		t.Errorf("Estimate = %+v, want %+v", got, want)
	}
}

// A 0% Fable reading keeps Fable's guessed limit, and a reading of this week with no logs before it
// is the base the spend since adds to.
func TestEstimateReadingEdges(t *testing.T) {
	m := logs()
	r, _ := reading(t, m, "2026-11-12T12:00Z 2026-11-17T09:00Z 30 0\n")
	if got := Estimate(m, projects, r, at(t, theNow)); got.Fable != 2.5 || got.WeightFable != 0.05 {
		t.Errorf("a 0%% Fable reading: fable %v weight %v, want 2.5 0.05", got.Fable, got.WeightFable)
	}
	r, _ = reading(t, m, "2026-11-11T09:30Z 2026-11-17T09:00Z 90 20\n")
	if got := Estimate(m, projects, r, at(t, theNow)); got.Week != 91.9 || got.Fable != 23.8 {
		t.Errorf("a reading with no logs before it: %v %v, want 91.9 23.8", got.Week, got.Fable)
	}
}

// If the mtime skip or the "usage" prefilter goes, a log older than the window, or a line whose
// usage key is written with an escape, is counted and the week moves off 3.9.
func TestEstimateSkips(t *testing.T) {
	m := logs()
	old := projects + "/-proj/old.jsonl"
	m.files[old] = []byte(turnLine("2026-11-13T09:00:00.000Z", "stale", opus, 100*million))
	m.mtimes[old] = time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)
	m.files[projects+"/-proj/esc.jsonl"] = []byte(strings.Replace(turnLine("2026-11-13T09:00:00.000Z", "esc", opus, 100*million),
		`"usage"`, `"\u0075sage"`, 1))
	if got := Estimate(m, projects, nil, at(t, theNow)); got.Week != 3.9 {
		t.Errorf("week = %v, want 3.9 with the stale log and the escaped line skipped", got.Week)
	}
}

func TestReadReading(t *testing.T) {
	m := newMem()
	r, problem := reading(t, m, theReading)
	want := Reading{ReadAt: at(t, "2026-11-12T12:00:00Z"), Resets: at(t, "2026-11-17T09:00:00Z"), Week: 30, Fable: 20}
	if r == nil || *r != want || problem != "" {
		t.Errorf("ReadReading = %+v %q, want %+v", r, problem, want)
	}
	for _, text := range []string{badReading, "2026-11-12T12:00Z 2026-11-17T09:00Z 30 101\n", "2026-11-12T12:00Z 2026-11-17T09:00Z 30 20 5\n"} {
		r, problem = reading(t, m, "\n# a comment\n"+text)
		wantProblem := "swarm: warning: /c/reading:3: " + readingForm
		if r != nil || problem != wantProblem {
			t.Errorf("ReadReading of %q = %+v %q, want nil %q", text, r, problem, wantProblem)
		}
	}
	if r, problem, err := ReadReading(m, "/c/none"); r != nil || problem != "" || err != nil {
		t.Errorf("a missing reading gave %+v %q %v", r, problem, err)
	}
	m.files["/c/reading"] = []byte("2026-11-12T12:00Z \xff\n")
	if _, _, err := ReadReading(m, "/c/reading"); !errors.Is(err, ErrNotText) {
		t.Errorf("a reading that is not UTF-8 gave %v, want ErrNotText", err)
	}
}

// warnAt polls --warn at now with the shell test's reading.
func warnAt(t *testing.T, m *memStore, r *Reading, pct float64, now string) Warned {
	t.Helper()
	w, err := Warn(m, WarnArgs{Projects: projects, State: state, Reading: r, Percent: pct}, at(t, now))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// At the reset (2026-11-17 09:00 UTC) a line estimated a quarter second before it holds only that
// week once wait --lead moves usage-pending to usage-warned. A usage-pending rounded to the second
// would read as the next week and hold nothing, so the poll at 0.100 s before would print again.
func TestWarnAtTheReset(t *testing.T) {
	m := logs()
	m.files[projects+"/-proj/s2.jsonl"] = []byte(turnLine("2026-11-17T09:00:00.050Z", "f4", fable, million))
	r, _ := reading(t, m, theReading)
	if w := warnAt(t, m, r, 1, "2026-11-17T08:59:59.750Z"); !strings.HasPrefix(w.Line, "usage: estimate ") {
		t.Fatalf("0.250 s before the reset printed %q, want a usage: line", w.Line)
	}
	if got := string(m.files[state+"/usage-pending"]); got != "1794905999.75\n" {
		t.Errorf("usage-pending = %q, want the estimate's time unrounded", got)
	}
	m.rename(t, state+"/usage-pending", state+"/usage-warned")
	if w := warnAt(t, m, r, 1, "2026-11-17T08:59:59.900Z"); w != (Warned{}) {
		t.Errorf("0.100 s before the reset printed %+v, want nothing", w)
	}
	w := warnAt(t, m, r, 1, "2026-11-17T09:00:00.100Z")
	if !strings.HasPrefix(w.Line, "usage: estimate ") || !strings.Contains(w.Line, " of the week from 2026-11-17 ") {
		t.Errorf("0.100 s after the reset printed %q, want the new week's line", w.Line)
	}
}

// A share past the percent prints the whole line, and leaves its estimate's time pending.
func TestWarnLine(t *testing.T) {
	m := logs()
	r, _ := reading(t, m, theReading)
	w := warnAt(t, m, r, 60, theNow)
	want := "usage: estimate 68% of the week from 2026-11-10 and 60% of Fable's own limit, at or past usage_warn_percent 60 " +
		"(calibrated 2026-11-12T12:00+00:00; /usage is the truth), exit: check /usage, as nothing stops on this"
	if w.Line != want || w.Warning != "" {
		t.Errorf("Warn = %+v, want line %q", w, want)
	}
	if got := string(m.files[state+"/usage-pending"]); got != "1794657600.0\n" {
		t.Errorf("usage-pending = %q", got)
	}
	if got := string(m.files[state+"/usage-at"]); got != "1794657600\n" {
		t.Errorf("usage-at = %q", got)
	}
	if w := warnAt(t, newMem(), nil, 61, theNow); w != (Warned{}) {
		t.Errorf("a share under the percent printed %+v", w)
	}
}

// A line printed uncalibrated holds the week a reading then gives, though the reading moves the week's start
// from Monday to its reset less a week. If usage-warned were weighed against anything but the week that
// holds now, the lead would hear twice in one week, or, for a line printed before that week began, not at all.
func TestWarnUncalibratedThenCalibrated(t *testing.T) {
	m := logs()
	if w := warnAt(t, m, nil, 3, theNow); !strings.Contains(w.Line, " of the week from 2026-11-09 ") || !strings.Contains(w.Line, "(uncalibrated, ") {
		t.Fatalf("with no reading Warn printed %q, want Monday's uncalibrated line", w.Line)
	}
	m.rename(t, state+"/usage-pending", state+"/usage-warned")
	r, _ := reading(t, m, theReading)
	if w := warnAt(t, m, r, 3, "2026-11-14T13:00:00Z"); w != (Warned{}) {
		t.Errorf("a reading added after the week's line gave %+v, want nothing", w)
	}
	// Printed in Monday's week, an hour before the reading's week starts at 2026-11-10 09:00 UTC.
	if err := m.WriteLine(state+"/usage-warned", floatRepr(at(t, "2026-11-10T08:00:00Z"))); err != nil {
		t.Fatal(err)
	}
	if w := warnAt(t, m, r, 3, "2026-11-14T13:00:00Z"); !strings.Contains(w.Line, " of the week from 2026-11-10 ") {
		t.Errorf("a line printed in an earlier week left %+v, want this week's line", w)
	}
}

// A malformed reading warns only on a read of the logs: once per --every, and not at all once the
// week's line has printed. Ignoring the gap, or usage-warned, warns on every poll.
func TestWarnHolds(t *testing.T) {
	m := logs()
	r, problem := reading(t, m, badReading)
	poll := func(now string) Warned {
		t.Helper()
		w, err := Warn(m, WarnArgs{Projects: projects, State: state, Reading: r, Problem: problem, Percent: 99, Every: 600}, at(t, now))
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	if w := poll(theNow); w.Warning != problem || problem == "" {
		t.Errorf("a read with a malformed reading warned %q, want %q", w.Warning, problem)
	}
	if w := poll("2026-11-14T12:09:59Z"); w != (Warned{}) {
		t.Errorf("a poll inside --every gave %+v, want nothing", w)
	}
	if w := poll("2026-11-14T12:10:00Z"); w.Warning != problem {
		t.Errorf("a poll --every after the read warned %q, want %q", w.Warning, problem)
	}
	delete(m.files, state+"/usage-at")
	m.files[state+"/usage-warned"] = []byte("1794654000.0\n") // 2026-11-14 11:00 UTC, inside the week
	if w := poll("2026-11-14T13:00:00Z"); w != (Warned{}) {
		t.Errorf("a poll after the week's line printed gave %+v, want nothing", w)
	}
	if _, read := m.files[state+"/usage-at"]; read {
		t.Error("a poll after the week's line printed read the logs")
	}
}

// usage-at holds the read's time floored to the second: rounded, a poll at .9 s would leave a time ahead of
// a poll at .95 s, which would read as under an Every of 0 and skip its read.
func TestWarnAtFloored(t *testing.T) {
	m := logs()
	r, problem := reading(t, m, badReading)
	n := at(t, theNow)
	for _, now := range []float64{n + 0.9, n + 0.95} {
		w, err := Warn(m, WarnArgs{Projects: projects, State: state, Reading: r, Problem: problem, Percent: 99}, now)
		if err != nil {
			t.Fatal(err)
		}
		if w.Warning != problem || problem == "" {
			t.Errorf("a poll at %.2f with Every 0 warned %q, want %q", now, w.Warning, problem)
		}
	}
	if got := string(m.files[state+"/usage-at"]); got != "1794657600\n" {
		t.Errorf("usage-at = %q, want the read's second, floored", got)
	}
}

// pySum's values are what Python 3.14's sum() gives for the same items: the first float is added
// plainly, and floats and ints after it are compensated.
func TestPySum(t *testing.T) {
	i, f := func(v int64) pyNum { return pyNum{isInt: true, i: v} }, func(v float64) pyNum { return pyNum{f: v} }
	for _, c := range []struct {
		items []pyNum
		want  string
	}{
		{[]pyNum{f(0.1), f(0.2), f(0.3)}, "0.6"},
		{[]pyNum{f(1e16), f(1), i(1)}, "1.0000000000000002e+16"},
		{[]pyNum{i(1), f(1e16), f(1)}, "1e+16"},
		{[]pyNum{i(2), i(3), f(1e16), f(1)}, "1.0000000000000004e+16"},
		{[]pyNum{i(2), i(3)}, "5.0"},
		{[]pyNum{i(9e18), i(9e18), f(0)}, "1.8e+19"},
	} {
		var s pySum
		for _, x := range c.items {
			s.add(x)
		}
		if got := floatRepr(s.value()); got != c.want {
			t.Errorf("sum of %v = %s, want %s", c.items, got, c.want)
		}
	}
}

func TestFloatForms(t *testing.T) {
	for _, c := range []struct {
		f             float64
		repr, g, zero string
	}{
		{1794905999.75, "1794905999.75", "1.79491e+09", "1794906000"},
		{60, "60.0", "60", "60"},
		{0.5, "0.5", "0.5", "0"},
		{2.5, "2.5", "2.5", "2"},
		{1e-05, "1e-05", "1e-05", "0"},
		{1e16, "1e+16", "1e+16", "10000000000000000"},
	} {
		if got := floatRepr(c.f); got != c.repr {
			t.Errorf("floatRepr(%v) = %s, want %s", c.f, got, c.repr)
		}
		if got := pyG(c.f); got != c.g {
			t.Errorf("pyG(%v) = %s, want %s", c.f, got, c.g)
		}
		if got := fixed(c.f, 0); got != c.zero {
			t.Errorf("fixed(%v, 0) = %s, want %s", c.f, got, c.zero)
		}
	}
}
