package flowcost

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"
	"time"
	_ "time/tzdata" // the recorded zones, wherever the test runs

	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// rungsCase is one case of testdata/rungs.json: the per-rung block's inputs under a TZ, and what
// flow_cost.py gave for them under python3. Ups, Paired and Ended run in step: Paired[i] and
// Ended[i] are Ups[i]'s, and EndedError is the raise that stopped the run at Ended[len(Ended)].
type rungsCase struct {
	Name, TZ, Since, Until string
	Events                 string
	Rows                   []Row
	Ups                    []StepUp
	Paired                 []map[string]string
	Ended                  []string
	Reach                  []Rung
	StepUpsError           string `json:"stepups_error"`
	EndedError             string `json:"ended_error"`
	ReachError             string `json:"reach_error"`
}

// rungsStoryCases are the cases the recording must hold, so a re-recording that drops one fails.
var rungsStoryCases = []string{
	"cost_test's s-a to s-i", "cost_test's fixture with --until", "a step-up with no row yet",
	"a step-up logged after midnight whose rung started the day before", "two step-ups of one trigger",
	"a last row closed by a step-up", "an unknown model", "lines that count and lines that do not",
	"an attempts digit int() refuses", "a step-up in year 1 whose day before is out of range",
	"a step-up whose local day is out of range",
}

func rungsLoad(t *testing.T) []rungsCase {
	t.Helper()
	b, err := os.ReadFile("testdata/rungs.json")
	if err != nil {
		t.Fatal(err)
	}
	var r struct{ Cases []rungsCase }
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range r.Cases {
		names = append(names, c.Name)
	}
	if !slices.Equal(names, rungsStoryCases) {
		t.Fatalf("testdata/rungs.json holds cases %q, want %q", names, rungsStoryCases)
	}
	return r.Cases
}

// TestRungs runs each recorded case through StepUps, Paired, Ended and Reach, under the case's TZ,
// and wants what python3 gave. If someone pairs a step-up with the oldest row, lets a rung two days
// before its line pair, reads a last row closed by a step-up as failed, or sorts or rounds the reach
// table another way, a case here goes red.
func TestRungs(t *testing.T) {
	saved := time.Local
	t.Cleanup(func() { time.Local = saved })
	for _, c := range rungsLoad(t) {
		t.Run(c.Name, func(t *testing.T) {
			loc, err := time.LoadLocation(c.TZ)
			if err != nil {
				t.Fatal(err)
			}
			time.Local = loc
			ev, err := StepUps(pytext.Lines(c.Events), c.Since, c.Until)
			if rungsErr(err) != c.StepUpsError {
				t.Fatalf("StepUps error %q, want %q", rungsErr(err), c.StepUpsError)
			}
			if err != nil {
				return
			}
			if !slices.Equal(ev.Ups, c.Ups) {
				t.Fatalf("Ups\n got %+v\nwant %+v", ev.Ups, c.Ups)
			}
			rungsCheckUps(t, ev, c)
			reach, err := Reach(c.Rows, c.Since, c.Until)
			if rungsErr(err) != c.ReachError {
				t.Fatalf("Reach error %q, want %q", rungsErr(err), c.ReachError)
			}
			if !slices.Equal(reach, c.Reach) {
				t.Errorf("Reach\n got %+v\nwant %+v", reach, c.Reach)
			}
		})
	}
}

// rungsCheckUps checks Paired and Ended for each step-up in turn, until the one whose Ended raised.
func rungsCheckUps(t *testing.T, ev Events, c rungsCase) {
	t.Helper()
	for i, up := range ev.Ups {
		var mine []Row
		for _, r := range c.Rows {
			if r["slug"] == up.Slug {
				mine = append(mine, r)
			}
		}
		paired, err := ev.Paired(mine, up)
		if i >= len(c.Paired) {
			if rungsErr(err) != c.EndedError {
				t.Fatalf("Paired(%+v) error %q, want %q", up, rungsErr(err), c.EndedError)
			}
			return
		}
		if err != nil || !maps.Equal(paired, c.Paired[i]) {
			t.Errorf("Paired(%+v) = %v, %v; want %v", up, paired, err, c.Paired[i])
		}
		ended, err := ev.Ended(c.Rows, up)
		if i >= len(c.Ended) {
			if rungsErr(err) != c.EndedError {
				t.Fatalf("Ended(%+v) error %q, want %q", up, rungsErr(err), c.EndedError)
			}
			return
		}
		if err != nil || ended != c.Ended[i] {
			t.Errorf("Ended(%+v) = %q, %v; want %q", up, ended, err, c.Ended[i])
		}
	}
	if c.EndedError != "" {
		t.Errorf("no step-up failed, want %q", c.EndedError)
	}
}

func rungsErr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
