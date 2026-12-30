package reviewloops

import (
	"cmp"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // each case's recorded zone, wherever the test runs
)

// loopsRecording is testdata/loops.json: each case's inputs and what flow_review_loops.py:1-164
// built from them under python3, or the text of what it raised.
type loopsRecording struct {
	Recorded struct{ Python, Source string }
	Cases    []loopsCase
}

type loopsCase struct {
	Name, TZ, Since, Until, Roles string
	Rows                          []map[string]string
	Events, Agents                []string
	Findings                      [][]string
	Want                          loopsWant
}

// loopsWant is what the Python built, in the shape the recorder wrote: times as isoformat(), each
// step-up as [trigger, from, to, ok or failed], each loop's findings as sorted [round, outcome, count].
type loopsWant struct {
	Error   string            `json:"error"`
	Stories []loopsWantStory  `json:"stories"`
	EpicOf  map[string]string `json:"epic_of"`
	Merged  []string          `json:"merged"`
}

type loopsWantStory struct {
	Slug  string          `json:"slug"`
	Loops []loopsWantLoop `json:"loops"`
}

type loopsWantLoop struct {
	Rounds  []loopsWantRound `json:"rounds"`
	Pre     [][]string       `json:"pre"`
	Held    bool             `json:"held"`
	Merged  bool             `json:"merged"`
	Last    string           `json:"last"`
	Verdict string           `json:"verdict"`
	Model   string           `json:"model"`
	PR      string           `json:"pr"`
	In      bool             `json:"in"`
	T0      string           `json:"t0"`
	Base    int              `json:"base"`
	Off     int              `json:"off"`
	Found   [][]any          `json:"found"`
}

type loopsWantRound struct {
	Model string     `json:"model"`
	Start *string    `json:"start"`
	End   *string    `json:"end"`
	Steps [][]string `json:"steps"`
}

// loopsStoryCases are the cases the recording must hold, so a re-recording that drops one fails.
var loopsStoryCases = []string{
	"the test's main fixtures", "the main fixtures from 2026-10-02", "the main fixtures on 2026-10-04",
	"the decline-only fixtures", "the verdict fixtures", "the deferred and four-plus fixtures",
	"the time forms strptime reads and refuses", "the window reads each line's local day",
	"a review agent in year 1 in Los Angeles", "a review in year 1 in Los Angeles is never put in its local day",
	"a row with no epic", "a row with no pr", "a row with no slug after a full one",
	"the forms of review, step-up, agent and decline-only lines", "the lines after a merge count for no loop until the next start",
	"finding rounds Python reads as numbers and those it skips", "a superscript finding round on a PR a build has",
}

// loopsFixtureStories are every fixture story of the recorded fixture runs, which must build each one.
// TestFlowReviewLoops (internal/sections) holds what the section prints of such stories.
var loopsFixtureStories = []string{
	"s-loop", "s-held", "s-retry", "s-part", "s-rb", "s-two", "s-epic", "s-same", "s-nopr", "s-ref", "s-nor", "s-esc", "s-agent", "s-mm",
	"s-dec", "s-nodec", "s-sent", "s-dec2", "s-restart", "s-pad", "s-open",
	"s-vheld", "s-vnone", "s-vpass", "s-vdec", "s-vagain", "s-vopen", "s-vfix", "s-vheldm",
	"s-r1", "s-r3", "s-r4", "s-r5",
}

// loopsISO is Python's isoformat() of an aware time in UTC.
const loopsISO = "2006-01-02T15:04:05+00:00"

func loopsLoad(t *testing.T) loopsRecording {
	t.Helper()
	b, err := os.ReadFile("testdata/loops.json")
	if err != nil {
		t.Fatal(err)
	}
	var r loopsRecording
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// loopsInZone sets time.Local to zone until the test ends.
func loopsInZone(t *testing.T, zone string) {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = saved })
}

func loopsISOOf(at *time.Time) *string {
	if at == nil {
		return nil
	}
	s := at.UTC().Format(loopsISO)
	return &s
}

func loopsSteps(steps []Step) [][]string {
	out := [][]string{}
	for _, s := range steps {
		out = append(out, []string{s.Trigger, s.From, s.To, s.Result})
	}
	return out
}

// loopsShape is res as the recorder wrote the Python's.
func loopsShape(res Result) loopsWant {
	w := loopsWant{Stories: []loopsWantStory{}, EpicOf: res.EpicOf, Merged: []string{}}
	for k := range res.Merged {
		w.Merged = append(w.Merged, k)
	}
	slices.Sort(w.Merged)
	for _, st := range res.Stories {
		ws := loopsWantStory{Slug: st.Slug, Loops: []loopsWantLoop{}}
		for _, lp := range st.Loops {
			wl := loopsWantLoop{Rounds: []loopsWantRound{}, Pre: loopsSteps(lp.Pre), Held: lp.Held, Merged: lp.Merged, Last: lp.Last,
				Verdict: lp.Verdict, Model: lp.Model, PR: lp.PR, In: lp.In, T0: lp.T0.UTC().Format(loopsISO), Base: lp.Base, Off: lp.Off, Found: [][]any{}}
			for _, r := range lp.Rounds {
				wl.Rounds = append(wl.Rounds, loopsWantRound{r.Model, loopsISOOf(r.Start), loopsISOOf(r.End), loopsSteps(r.Steps)})
			}
			keys := make([]FindingKey, 0, len(lp.Found))
			for k := range lp.Found {
				keys = append(keys, k)
			}
			slices.SortFunc(keys, func(a, b FindingKey) int {
				return cmp.Or(cmp.Compare(a.Round, b.Round), cmp.Compare(a.Verdict, b.Verdict))
			})
			for _, k := range keys {
				wl.Found = append(wl.Found, []any{k.Round, k.Verdict, lp.Found[k]})
			}
			ws.Loops = append(ws.Loops, wl)
		}
		w.Stories = append(w.Stories, ws)
	}
	return w
}

// loopsJSON is v as JSON, so the recording's and the Go's compare alike whatever their slices' nils.
func loopsJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestLoopsRecorded runs Build over each recorded case and wants what python3 built, story by story,
// or the text it raised. If someone changes a rule of loops() or the lines it reads, a case goes red.
func TestLoopsRecorded(t *testing.T) {
	rec := loopsLoad(t)
	var names []string
	for _, c := range rec.Cases {
		names = append(names, c.Name)
	}
	if !slices.Equal(names, loopsStoryCases) {
		t.Fatalf("loops.json holds cases %q, want %q", names, loopsStoryCases)
	}
	for _, c := range rec.Cases {
		t.Run(c.Name, func(t *testing.T) {
			loopsInZone(t, c.TZ)
			res, err := Build(Input{Rows: c.Rows, Events: c.Events, Agents: c.Agents, Roles: c.Roles, Since: c.Since, Until: c.Until, Findings: c.Findings})
			if c.Want.Error != "" {
				if err == nil || err.Error() != c.Want.Error {
					t.Fatalf("Build's error is %v, want %q", err, c.Want.Error)
				}
				return
			}
			if err != nil {
				t.Fatalf("Build failed: %v", err)
			}
			got := loopsShape(res)
			if a, b := loopsJSON(t, got.EpicOf), loopsJSON(t, c.Want.EpicOf); a != b {
				t.Errorf("epic_of is %s, want %s", a, b)
			}
			if a, b := loopsJSON(t, got.Merged), loopsJSON(t, c.Want.Merged); a != b {
				t.Errorf("merged is %s, want %s", a, b)
			}
			var gotSlugs, wantSlugs []string
			for _, s := range got.Stories {
				gotSlugs = append(gotSlugs, s.Slug)
			}
			for _, s := range c.Want.Stories {
				wantSlugs = append(wantSlugs, s.Slug)
			}
			if !slices.Equal(gotSlugs, wantSlugs) {
				t.Fatalf("the slugs are %q, want %q", gotSlugs, wantSlugs)
			}
			for i, s := range got.Stories {
				if a, b := loopsJSON(t, s), loopsJSON(t, c.Want.Stories[i]); a != b {
					t.Errorf("%s's loops are\n%s\nwant\n%s", s.Slug, a, b)
				}
			}
		})
	}
}

// TestLoopsFixtureStories checks the recorded fixture runs build every story of loopsFixtureStories. If a
// re-recording loses one, this goes red.
func TestLoopsFixtureStories(t *testing.T) {
	built := map[string]bool{}
	for _, c := range loopsLoad(t).Cases {
		if !strings.HasPrefix(c.Name, "the ") || !strings.HasSuffix(c.Name, "fixtures") {
			continue
		}
		for _, s := range c.Want.Stories {
			built[s.Slug] = true
		}
	}
	for _, s := range loopsFixtureStories {
		if !built[s] {
			t.Errorf("no recorded fixture run builds %s", s)
		}
	}
}
