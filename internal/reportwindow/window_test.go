package reportwindow

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// windowCases is testdata/window.json: bash's answers, which the Go must give too.
type windowCases struct {
	Seconds []secondsCase `json:"seconds"`
	Within  []withinCase  `json:"within"`
	Cuts    []cutsCase    `json:"cuts"`
}

// secondsCase is one SWARM_REPORT_SECONDS; In is nil for unset.
type secondsCase struct {
	Why  string  `json:"why"`
	In   *string `json:"in"`
	Want int     `json:"want"`
}

// withinCase is one call through within: at a deadline At seconds from now or the literal End, else
// under Seconds, running sleep Sleep (true when 0). Want is within's exit status.
type withinCase struct {
	Why     string   `json:"why"`
	At      *float64 `json:"at"`
	End     string   `json:"end"`
	Seconds string   `json:"seconds"`
	Sleep   float64  `json:"sleep"`
	Want    int      `json:"want"`
}

// cutsCase is one report: Names are the reads cut, in order; Cuts is report_cuts before and after
// each, and Line report_skipped's line.
type cutsCase struct {
	Why     string   `json:"why"`
	Seconds string   `json:"seconds"`
	Names   []string `json:"names"`
	Cuts    []int    `json:"cuts"`
	Line    string   `json:"line"`
}

// withinCutStatus is within's exit status for a call it cut, or never started.
const withinCutStatus = 142

// readWindowCases loads testdata/window.json.
func readWindowCases(t *testing.T) windowCases {
	t.Helper()
	data, err := os.ReadFile("testdata/window.json")
	if err != nil {
		t.Fatal(err)
	}
	var c windowCases
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Seconds) == 0 || len(c.Within) == 0 || len(c.Cuts) == 0 {
		t.Fatalf("testdata/window.json has an empty list: %d seconds, %d within, %d cuts cases", len(c.Seconds), len(c.Within), len(c.Cuts))
	}
	return c
}

// windowSpec is c's bound as within takes it, at now.
func windowSpec(c withinCase, now time.Time) string {
	switch {
	case c.At != nil:
		return deadlineMark + strconv.FormatFloat(epoch(now)+*c.At, 'f', endDigits, 64)
	case c.End != "":
		return deadlineMark + c.End
	}
	return c.Seconds
}

// windowStatus is the exit status the Go's bound gives c's call at now: cut when the call never
// starts or its sleep outlasts the bound, else 0, as sleep and true exit.
func windowStatus(c withinCase, now time.Time) int {
	d, run := Bound(windowSpec(c, now), now)
	if !run || d < time.Duration(c.Sleep*float64(time.Second)) {
		return withinCutStatus
	}
	return 0
}

// windowStore is a store of files held in memory, for the skip file. Its other methods are nil.
type windowStore struct {
	iface.Store
	files map[string][]byte
}

func (s *windowStore) ReadFile(p string) ([]byte, error) {
	d, ok := s.files[p]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	return d, nil
}

func (s *windowStore) AppendLine(p, line string) error {
	s.files[p] = append(s.files[p], line+"\n"...)
	return nil
}

func (s *windowStore) Remove(p string) error {
	if _, ok := s.files[p]; !ok {
		return &fs.PathError{Op: "remove", Path: p, Err: fs.ErrNotExist}
	}
	delete(s.files, p)
	return nil
}

// windowReport runs c through the Go: Cuts before and after each Cut, then Skipped, then Cuts and
// Skipped again, which must be 0 and "".
func windowReport(t *testing.T, c cutsCase, w Window) (cuts []int, line string) {
	t.Helper()
	store := &windowStore{files: map[string][]byte{}}
	count := func() int {
		n, err := w.Cuts(store)
		if err != nil {
			t.Fatalf("%s: Cuts: %v", c.Why, err)
		}
		return n
	}
	cuts = append(cuts, count())
	for _, n := range c.Names {
		if err := w.Cut(store, n); err != nil {
			t.Fatalf("%s: Cut(%q): %v", c.Why, n, err)
		}
		cuts = append(cuts, count())
	}
	line, err := w.Skipped(store)
	if err != nil {
		t.Fatalf("%s: Skipped: %v", c.Why, err)
	}
	again, err := w.Skipped(store)
	if after := count(); after != 0 || again != "" || err != nil || len(store.files) != 0 {
		t.Errorf("%s: after Skipped, Cuts = %d and Skipped = %q, %v, with files %v; want 0, \"\" and none left", c.Why, after, again, err, store.files)
	}
	return cuts, line
}

// If Seconds kept a 0, a negative, a word or a fraction, or a number with a leading zero, a want
// recorded from bash goes red here.
func TestSeconds(t *testing.T) {
	for _, c := range readWindowCases(t).Seconds {
		in := ""
		if c.In != nil {
			in = *c.In
		}
		if got := Seconds(in); got != c.Want {
			t.Errorf("Seconds(%q) (%s) = %d; want %d", in, c.Why, got, c.Want)
		}
	}
}

// If Start lost the millisecond in the deadline, put the skip file somewhere report_start does not,
// or dropped a SWARM_REPORT_END or SWARM_REPORT_SKIP_FILE a bash report handed it, a row goes red.
func TestStart(t *testing.T) {
	now := time.Unix(1700000000, 250_000_000)
	for _, c := range []struct {
		why  string
		env  Env
		want Window
	}{
		{"the default 30 s from now, in /tmp", Env{PID: 7},
			Window{Seconds: 30, End: "1700000030.250", SkipFile: "/tmp/swarm-report.7.1700000030.250"}},
		{"a word is 30 s, in TMPDIR", Env{Seconds: "x", TmpDir: "/t", PID: 7},
			Window{Seconds: 30, End: "1700000030.250", SkipFile: "/t/swarm-report.7.1700000030.250"}},
		{"45 s", Env{Seconds: "45", TmpDir: "/t", PID: 7},
			Window{Seconds: 45, End: "1700000045.250", SkipFile: "/t/swarm-report.7.1700000045.250"}},
		{"SWARM_REPORT_END set: kept, and it names the skip file", Env{Seconds: "45", End: "1600000000.125", TmpDir: "/t", PID: 7},
			Window{Seconds: 45, End: "1600000000.125", SkipFile: "/t/swarm-report.7.1600000000.125"}},
		{"SWARM_REPORT_SKIP_FILE set: kept", Env{End: "1600000000.125", SkipFile: "/b/skip", TmpDir: "/t", PID: 7},
			Window{Seconds: 30, End: "1600000000.125", SkipFile: "/b/skip"}},
	} {
		if got := Start(c.env, now); got != c.want {
			t.Errorf("Start(%+v) (%s) = %+v; want %+v", c.env, c.why, got, c.want)
		}
	}
}

// If the deadline form gave a call the floor, or ran one past its deadline, or the seconds form lost
// its 1 s floor, a within case recorded from bash goes red.
func TestWithin(t *testing.T) {
	now := time.Unix(1700000000, 0)
	for _, c := range readWindowCases(t).Within {
		if got := windowStatus(c, now); got != c.Want {
			t.Errorf("within %q sleep %g (%s): the Go's bound gives %d; bash gave %d", windowSpec(c, now), c.Sleep, c.Why, got, c.Want)
		}
	}
}

// If Bound let a call start with under a millisecond left, floored the deadline form, read a word
// as a number, or overflowed on a huge bound, a row goes red.
func TestBound(t *testing.T) {
	now := time.Unix(1700000000, 0)
	for _, c := range []struct {
		spec string
		want time.Duration
		run  bool
	}{
		{"@1700000002.500", 2500 * time.Millisecond, true},
		{"@1700000000.001953125", 1953125 * time.Nanosecond, true},
		{"@1700000000.00048828125", 488281 * time.Nanosecond, false},
		{"@1699999999", -time.Second, false},
		{"@12abc", -1700000000 * time.Second, false},
		{"@1e400", -1700000000 * time.Second, false},
		{"@1e300", math.MaxInt64, true},
		{"2.5", 2500 * time.Millisecond, true},
		{"0.2", time.Second, true},
		{"-1", time.Second, true},
		{"inf", time.Second, true},
		{"0x10", time.Second, true},
		{"1e300", math.MaxInt64, true},
	} {
		if got, run := Bound(c.spec, now); got != c.want || run != c.run {
			t.Errorf("Bound(%q) = %v, %v; want %v, %v", c.spec, got, run, c.want, c.run)
		}
	}
	w := Window{End: "1700000002.500"}
	if got, run := w.Left(now); got != 2500*time.Millisecond || !run {
		t.Errorf("Left at %s = %v, %v; want 2.5s, true", w.End, got, run)
	}
}

// If Cuts miscounted, or Skipped named a read twice, lost the order reads were first cut in, left
// the skip file behind or worded its line otherwise, a case recorded from bash goes red.
func TestCuts(t *testing.T) {
	for _, c := range readWindowCases(t).Cuts {
		w := Start(Env{Seconds: c.Seconds, TmpDir: "/t", PID: 7}, time.Unix(1700000000, 0))
		cuts, line := windowReport(t, c, w)
		if !slices.Equal(cuts, c.Cuts) || line != c.Line {
			t.Errorf("%s: cuts %v, line %q; bash gave %v, %q", c.Why, cuts, line, c.Cuts, c.Line)
		}
	}
}

// If a window with no skip file wrote one, or a skip file that cannot be read counted as no cut, a
// row goes red.
func TestSkipFileEdges(t *testing.T) {
	store := &windowStore{files: map[string][]byte{}}
	none := Window{Seconds: 30}
	if err := none.Cut(store, "gh pr"); err != nil || len(store.files) != 0 {
		t.Errorf("Cut with no skip file: %v, files %v; want nil and none", err, store.files)
	}
	if n, err := none.Cuts(store); n != 0 || err != nil {
		t.Errorf("Cuts with no skip file = %d, %v; want 0, nil", n, err)
	}
	if line, err := none.Skipped(store); line != "" || err != nil {
		t.Errorf("Skipped with no skip file = %q, %v; want \"\", nil", line, err)
	}
	bad := Window{Seconds: 30, SkipFile: "/t/skip"}
	failing := &windowFailStore{windowStore{files: map[string][]byte{"/t/skip": []byte("gh pr\n")}}}
	if _, err := bad.Cuts(failing); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Cuts on an unreadable skip file: %v; want the read's error", err)
	}
	if line, err := bad.Skipped(failing); line != "" || !errors.Is(err, fs.ErrPermission) || len(failing.files) != 0 {
		t.Errorf("Skipped on an unreadable skip file = %q, %v, files %v; want \"\", the read's error, and the file removed", line, err, failing.files)
	}
}

// windowFailStore is a windowStore whose every read fails as a file with no read permission does.
type windowFailStore struct{ windowStore }

func (s *windowFailStore) ReadFile(p string) ([]byte, error) {
	return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrPermission}
}
