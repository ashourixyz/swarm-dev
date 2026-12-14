package leadqueue

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // the recorded zone, wherever the test runs

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// waitsRecordedZone is the TZ python3 ran under when testdata/waits.json was recorded.
const waitsRecordedZone = "America/New_York"

// waitsRecording is testdata/waits.json: each case's inputs and what flow_lead_queue.py printed for
// them, with the board's answers for every slug its events name.
type waitsRecording struct {
	Recorded struct{ Python, TZ string }
	Cases    []waitsCase
}

type waitsCase struct {
	Name, Merge, Since, Until string
	Events                    *string // nil where the case has no events file
	Stop                      float64
	Stdout                    []string
	Board                     map[string]waitsAnswers
}

// waitsAnswers is what the Python's board reads gave for one slug.
type waitsAnswers struct {
	StillKept     bool `json:"still_kept"`
	StillOther    bool `json:"still_other"`
	Blocked       bool `json:"blocked"`
	BlockedHeldBy bool `json:"blocked_held_by"`
	CostsMoney    bool `json:"costs_money"`
}

// waitsStoryCases are the cases the recording must hold, so a re-recording that drops one fails.
var waitsStoryCases = []string{
	"kept lines and closes", "kept children", "reviews under merge agent", "enter, leave and the stop",
	"a leaving time of the epoch reads as none", "fractions round half to even", "no events file",
}

// waitsFakeBoard answers each board read from the recording, and fails a read of a slug the
// recording has no answers for, or one listed in fail.
type waitsFakeBoard struct {
	answers map[string]waitsAnswers
	fail    string
}

var errWaitsFake = errors.New("the board read failed")

func (b waitsFakeBoard) get(slug string) (waitsAnswers, error) {
	a, ok := b.answers[slug]
	if !ok || slug == b.fail {
		return a, errWaitsFake
	}
	return a, nil
}

func (b waitsFakeBoard) StillWaiting(slug, what string) (bool, error) {
	a, err := b.get(slug)
	if what == waitsKept {
		return a.StillKept, err
	}
	return a.StillOther, err
}

func (b waitsFakeBoard) BlockedNow(slug string, heldBy bool) (bool, error) {
	a, err := b.get(slug)
	if heldBy {
		return a.BlockedHeldBy, err
	}
	return a.Blocked, err
}

// CostsMoney gives the recording's bool as a readable value: the recording has no unknown story.
func (b waitsFakeBoard) CostsMoney(slug string) (BoardCosts, error) {
	a, err := b.get(slug)
	if a.CostsMoney {
		return BoardCostsMoney, err
	}
	return BoardCostsNone, err
}

// waitsLoad reads the recording and sets time.Local to the zone it was made in, until the test ends.
func waitsLoad(t *testing.T) waitsRecording {
	t.Helper()
	b, err := os.ReadFile("testdata/waits.json")
	if err != nil {
		t.Fatal(err)
	}
	var r waitsRecording
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if r.Recorded.TZ != waitsRecordedZone {
		t.Fatalf("waits.json was recorded under TZ=%s, want %s", r.Recorded.TZ, waitsRecordedZone)
	}
	zone, err := time.LoadLocation(waitsRecordedZone)
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = saved })
	return r
}

// waitsLater is a now past every case's stop, so Stop gives the day after --until.
var waitsLater = time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)

// waitsRun runs the Go over c as the section will: the events read from a file, the stop, then
// both tables, with board as the board.
func waitsRun(t *testing.T, c waitsCase, board waitsBoard) ([]string, error) {
	t.Helper()
	events := filepath.Join(t.TempDir(), "events.tsv")
	if c.Events != nil {
		if err := os.WriteFile(events, []byte(*c.Events), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	text, err := ReadEvents(store.Files{}, events)
	if err != nil {
		t.Fatal(err)
	}
	stop, err := Stop(c.Until, waitsLater)
	if err != nil {
		t.Fatal(err)
	}
	if stop != c.Stop {
		t.Errorf("Stop(%s) is %v, python3 %v", c.Until, stop, c.Stop)
	}
	w, err := NewWaits(WaitsInput{Rows: ParseEvents(text), Board: board, Merge: c.Merge, Stop: stop, Since: c.Since, Until: c.Until})
	if err != nil {
		return nil, err
	}
	days, err := w.DayTable()
	if err != nil {
		return nil, err
	}
	closing, err := w.ClosingRow()
	if err != nil {
		return nil, err
	}
	return append(days, closing...), nil
}

func TestWaitsRecordingHoldsTheStoryCases(t *testing.T) {
	r := waitsLoad(t)
	var names []string
	for _, c := range r.Cases {
		names = append(names, c.Name)
	}
	for _, want := range waitsStoryCases {
		if !slices.Contains(names, want) {
			t.Errorf("testdata/waits.json has no case %q", want)
		}
	}
}

// TestWaitsAsPython goes red when the Go's tables differ from what flow_lead_queue.py printed for
// the same events and board: a merge line that ends a wait, a keeping close counted as the drop,
// an item that left after the stop not open there, and every other rule a case holds.
func TestWaitsAsPython(t *testing.T) {
	r := waitsLoad(t)
	t.Logf("recorded with python3 %s under TZ=%s", r.Recorded.Python, r.Recorded.TZ)
	for _, c := range r.Cases {
		t.Run(c.Name, func(t *testing.T) {
			got, err := waitsRun(t, c, waitsFakeBoard{answers: c.Board})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, c.Stdout) {
				t.Errorf("the Go printed\n%q\npython3 printed\n%q", got, c.Stdout)
			}
		})
	}
}

// TestWaitsBoardErrorFails goes red if a failed board read is swallowed: the Python raises there,
// and the section must fail in place of printing a table.
func TestWaitsBoardErrorFails(t *testing.T) {
	r := waitsLoad(t)
	for _, c := range r.Cases {
		if c.Name != "enter, leave and the stop" {
			continue
		}
		if _, err := waitsRun(t, c, waitsFakeBoard{answers: c.Board, fail: "s1"}); !errors.Is(err, errWaitsFake) {
			t.Errorf("a failed StillWaiting read gave %v, want the board's error", err)
		}
		return
	}
	t.Fatal("no case enter, leave and the stop")
}

// TestWaitsStopTakesNow goes red if Stop ignores now: before the day after --until, now is the stop,
// as time.time() is in the Python's min.
func TestWaitsStopTakesNow(t *testing.T) {
	waitsLoad(t)
	now := time.Date(2026, 10, 1, 12, 0, 0, 500_000_000, time.UTC)
	got, err := Stop("2026-10-01", now)
	if want := 1790856000.5; err != nil || got != want {
		t.Errorf("Stop(2026-10-01, %s) is %v (%v), want %v", now, got, err, want)
	}
	if _, err := Stop("2026-13-01", now); err == nil {
		t.Error("Stop read --until 2026-13-01 as a date")
	}
}

// TestWaitsReadEventsMissing goes red if a missing events.tsv fails the section, where the Python
// reads it as no rows, or if a file that is there but cannot be read reads as none.
func TestWaitsReadEventsMissing(t *testing.T) {
	dir := t.TempDir()
	if text, err := ReadEvents(store.Files{}, filepath.Join(dir, "events.tsv")); text != "" || err != nil {
		t.Errorf("a missing events.tsv read as %q, %v; want no text and no error", text, err)
	}
	if _, err := ReadEvents(store.Files{}, dir); err == nil {
		t.Error("a folder named as events.tsv read with no error, where Python's open raises")
	}
}

// waitsCostsBoard answers CostsMoney from costs, and says no item still waits nor is blocked.
type waitsCostsBoard map[string]BoardCosts

func (waitsCostsBoard) StillWaiting(string, string) (bool, error)    { return false, nil }
func (waitsCostsBoard) BlockedNow(string, bool) (bool, error)        { return false, nil }
func (b waitsCostsBoard) CostsMoney(slug string) (BoardCosts, error) { return b[slug], nil }

// waitsCostsRows is one review and its finish an hour later for each of the three stories.
const waitsCostsRows = "2026-10-01T10:00:00Z\treview\tcheap\t-\tok\n2026-10-01T11:00:00Z\tfinish\tcheap\t-\tok\n" +
	"2026-10-01T10:00:00Z\treview\tdear\t-\tok\n2026-10-01T11:00:00Z\tfinish\tdear\t-\tok\n" +
	"2026-10-01T10:00:00Z\treview\tgone\t-\tok\n2026-10-01T11:00:00Z\tfinish\tgone\t-\tok\n"

// If merge_costs = on stops lifting a readable money story's review wait under merge = agent, or
// lifts an unknown story's too, or changes anything under merge = human, a case here goes red.
func TestWaitsMergeCosts(t *testing.T) {
	board := waitsCostsBoard{"cheap": BoardCostsNone, "dear": BoardCostsMoney, "gone": BoardCostsUnknown}
	for _, c := range []struct {
		merge, costs string
		want         []string // the slugs whose review waits, sorted
	}{
		{"agent", "on", []string{"gone"}},
		{"agent", "off", []string{"dear", "gone"}},
		{"agent", "", []string{"dear", "gone"}},
		{"human", "on", []string{"cheap", "dear", "gone"}},
		{"human", "off", []string{"cheap", "dear", "gone"}},
		{"human", "", []string{"cheap", "dear", "gone"}},
	} {
		t.Run(c.merge+" merge_costs="+c.costs, func(t *testing.T) {
			s := &waitsState{in: WaitsInput{Rows: ParseEvents(waitsCostsRows), Board: board, Merge: c.merge, MergeCosts: c.costs},
				waiting: map[string]waitsOpen{}, keeping: map[string]bool{}, dropped: map[string]float64{}}
			last := waitsLast(s.in.Rows)
			for n, f := range s.in.Rows {
				if err := s.step(n, f, last); err != nil {
					t.Fatal(err)
				}
			}
			var got []string
			for _, d := range s.done {
				got = append(got, strings.TrimPrefix(d.name, waitsEnter[waitsReview]+waitsCmdSep))
			}
			slices.Sort(got)
			if !slices.Equal(got, c.want) {
				t.Errorf("the reviews that waited are %q, want %q", got, c.want)
			}
		})
	}
}
