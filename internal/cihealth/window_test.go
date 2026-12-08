package cihealth

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// windowFile holds the cases, each with what flow_ci_health.py's window_runs and list_runs gave on
// each pass, recorded once by python3 (the version it names) over the same scripted gh and cache.
const windowFile = "testdata/window.json"

// windowCase is one case: the clock's pin (SWARM_DASH_NOW), the cache's files before the first pass,
// gh's scripted answers, and the steps each pass runs. Each pass is a new State, as a new flow run
// is, over the same cache and the answers the passes before it left.
type windowCase struct {
	Name    string            `json:"name"`
	Now     int64             `json:"now"`
	Seed    map[string]string `json:"seed"`
	Answers []readsAnswer     `json:"answers"`
	Steps   []windowStepIn    `json:"steps"`
	Want    []windowPass      `json:"want"`
}

// windowStepIn is one step: Do names it (window_runs, list_runs, or spend, which sets FLAKY_SPENT
// to Times), and the rest are its arguments.
type windowStepIn struct {
	Do      string `json:"do"`
	Repo    string `json:"repo"`
	Created string `json:"created"`
	Ask     string `json:"ask"`
	Times   int    `json:"times"`
}

// windowPass is what one pass gave: each step's result and lines as json.dumps wrote them, the gh
// calls in order with the seconds each was given, the cache's files after, ERROR, LIMIT and
// FLAKY_SPENT.
type windowPass struct {
	Results []string          `json:"results"`
	Calls   []readsCall       `json:"calls"`
	Tree    map[string]string `json:"tree"`
	Error   string            `json:"error"`
	Limit   string            `json:"limit"`
	Spent   int               `json:"spent"`
}

// If the run listing drifts from flow_ci_health.py's, a step's result or lines, the call log, the
// cache files, ERROR, LIMIT or the cap's count stops matching what python3 recorded, and this goes
// red. Among them, it goes red when:
//   - the relist starts at the newest cached day alone, or a fresh cache is not asked for the window;
//   - a range cut at GitHub's limit is saved as complete (no hole), or a hole is not listed first;
//   - a Stop is swallowed, or a listing left part way moves next on;
//   - a run still in progress, or a rerun of a cached run, is kept as done, or a stale queued run
//     holds the next listing back;
//   - the runs past RunDays, or a hole before them, are kept;
//   - a page's total, its runs or the created filter are read as Go reads them, not as Python does.
func TestWindowAsPythonRecorded(t *testing.T) {
	raw, err := os.ReadFile(windowFile)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Python string       `json:"python"`
		Cases  []windowCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Cases) == 0 {
		t.Fatalf("%s holds no cases", windowFile)
	}
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) { windowRunCase(t, c) })
	}
}

func windowRunCase(t *testing.T, c windowCase) {
	root := t.TempDir()
	t.Setenv("SWARM_GH_CACHE", root)
	t.Setenv("SWARM_GH_FRESH", "")
	t.Setenv("SWARM_DASH_NOW", strconv.FormatInt(c.Now, 10))
	for rel, text := range c.Seed {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.Want) == 0 {
		t.Fatal("the case has no recorded pass")
	}
	host := &readsHost{answers: slices.Clone(c.Answers)}
	for pass, want := range c.Want {
		mark := len(host.calls)
		st := NewState(&report.GH{Host: host, Store: store.Files{}}, store.Files{})
		for i, s := range c.Steps {
			if got := windowStep(t, st, s); i >= len(want.Results) || got != want.Results[i] {
				t.Errorf("pass %d, step %d (%s): got\n%s\nwant\n%s", pass+1, i+1, s.Do, got, readsAt(want.Results, i))
			}
		}
		if got := host.calls[mark:]; !slices.EqualFunc(got, want.Calls, readsSameCall) {
			t.Errorf("pass %d: gh calls\n%v\nwant\n%v", pass+1, got, want.Calls)
		}
		if got := readsTree(t, root); !maps.Equal(got, want.Tree) {
			t.Errorf("pass %d: cache files\n%q\nwant\n%q", pass+1, got, want.Tree)
		}
		if st.GH.Error != want.Error || st.GH.Limit != want.Limit || st.spent != want.Spent {
			t.Errorf("pass %d: ERROR %q, LIMIT %q, FLAKY_SPENT %d; want %q, %q, %d", pass+1,
				st.GH.Error, st.GH.Limit, st.spent, want.Error, want.Limit, want.Spent)
		}
	}
}

// windowStep runs one step and gives its result as the recorder wrote it: null for spend, else
// [the outcome, the lines], the outcome a Stop or a raise as readsOutcome writes one.
func windowStep(t *testing.T, st *State, s windowStepIn) string {
	var v any
	lines := []string{}
	switch s.Do {
	case "spend":
		st.spent = s.Times
	case "window_runs":
		w, err := st.WindowRuns(s.Repo, s.Created, &lines)
		v = []any{readsOutcome(windowValue(w), err), windowLines(lines)}
	case "list_runs":
		got, err := st.ListRuns(s.Repo, s.Ask, &lines)
		var out any
		if got != nil {
			out = []any{readsRunsValue(got.Runs, true), got.Total}
		}
		v = []any{readsOutcome(out, err), windowLines(lines)}
	default:
		t.Fatalf("no step %q", s.Do)
	}
	b, err := pyjson.Encode(v)
	if err != nil {
		t.Fatalf("%s: %v", s.Do, err)
	}
	return string(b)
}

// windowValue is w as Python's tuple: [runs, whole], or [None, False] for nil.
func windowValue(w *Window) any {
	if w == nil {
		return []any{nil, false}
	}
	return []any{readsRunsValue(w.Runs, true), w.Whole}
}

func windowLines(lines []string) []any {
	out := []any{}
	for _, l := range lines {
		out = append(out, l)
	}
	return out
}
