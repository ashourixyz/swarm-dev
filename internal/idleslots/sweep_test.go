package idleslots

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// testdata/sweep.json holds each case's inputs and what flow_idle_slots.py:223-286 gave over them,
// recorded once from a run of python3 3.14.7 under TZ=UTC (2026-12-07; the PR that added it has the
// run), so the test outlives the .py and starts no python3. The recorder ran those lines as they
// are, with what the lines before them give stubbed from the case: the rows' epics, the ready spans
// before each build, the builds, the conductor runs, and readied, closes and built_since. buildable
// was status ready, each story's touches entries came from the case, and its depends_on went through
// touches_rows.deps. want holds the board's waits Ready appended, the epics after it, each
// built_since call, each named pair's clash and the section's stdout.

// sweepTestCase is one recorded case. A span is [key, start, end], a built_since call
// [slug, t, day] and a clash [a, b, hit]; lo is null for no --since.
type sweepTestCase struct {
	Name         string                       `json:"name"`
	Stories      map[string]map[string]string `json:"stories"`
	StatusCommit map[string]string            `json:"status_commit"`
	Readied      map[string][]float64         `json:"readied"`
	Closes       map[string][]float64         `json:"closes"`
	BuiltSince   [][3]any                     `json:"built_since"`
	Epics        map[string]string            `json:"epics"`
	Ready        [][3]any                     `json:"ready"`
	Builds       [][3]any                     `json:"builds"`
	Runs         map[string][][2]float64      `json:"runs"`
	Rows         []map[string]string          `json:"rows"`
	Under        map[string][]string          `json:"under"`
	Touches      map[string][][3]string       `json:"touches"`
	Depends      map[string]string            `json:"depends"`
	Pairs        [][2]string                  `json:"pairs"`
	Lo           *float64                     `json:"lo"`
	Hi           float64                      `json:"hi"`
	Epic         string                       `json:"epic"`
	Want         struct {
		BoardReady      [][3]any          `json:"board_ready"`
		Epics           map[string]string `json:"epics"`
		BuiltSinceCalls [][3]any          `json:"built_since_calls"`
		Clashes         [][3]any          `json:"clashes"`
		Out             []string          `json:"out"`
	} `json:"want"`
}

func sweepTestCases(t *testing.T) []sweepTestCase {
	t.Helper()
	data, err := os.ReadFile("testdata/sweep.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []sweepTestCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

// sweepTestSpans reads [key, start, end] triples.
func sweepTestSpans(raw [][3]any) []sweepSpan {
	var out []sweepSpan
	for _, r := range raw {
		out = append(out, sweepSpan{r[0].(string), r[1].(float64), r[2].(float64)})
	}
	return out
}

// sweepTestDay is date.fromtimestamp(t).isoformat() under TZ=UTC, as the recording ran.
func sweepTestDay(t float64) (string, error) {
	return time.Unix(int64(math.Floor(t)), 0).UTC().Format(time.DateOnly), nil
}

// sweepTestBoard is the case's board as sweepReady reads it; calls gathers each BuiltSince call.
func sweepTestBoard(c sweepTestCase, calls *[][3]any) sweepBoard {
	var names []string
	for n := range c.Stories {
		names = append(names, n)
	}
	return sweepBoard{
		Names: names, Epics: c.Epics, Hi: c.Hi,
		Front:        func(n string) (map[string]string, error) { return c.Stories[n], nil },
		Buildable:    func(fm map[string]string) (bool, error) { return fm["status"] == "ready", nil },
		StatusCommit: func(n string) string { return c.StatusCommit[n] },
		Readied:      func(s string) []float64 { return c.Readied[s] },
		Closes:       func(s string) []float64 { return c.Closes[s] },
		BuiltSince: func(s string, t float64, day string) bool {
			call := [3]any{s, t, day}
			*calls = append(*calls, call)
			return slices.Contains(c.BuiltSince, call)
		},
		Day: sweepTestDay,
	}
}

// sweepTestClash is the case's clash rule; reads counts each story's reads.
func sweepTestClash(c sweepTestCase, reads map[string]int) *sweepClash {
	under := map[string]map[string]bool{}
	for k, ns := range c.Under {
		under[k] = map[string]bool{}
		for _, n := range ns {
			under[k][n] = true
		}
	}
	var rows []sweepRow
	for _, r := range c.Rows {
		rows = append(rows, sweepRow{Slug: r["slug"], Started: r["started"]})
	}
	read := func(s string) ([]touchesrows.Entry, map[string]bool, error) {
		reads[s]++
		var xs []touchesrows.Entry
		for _, e := range c.Touches[s] {
			xs = append(xs, touchesrows.Entry{Repo: e[0], File: e[1], Part: e[2]})
		}
		return xs, touchesrows.Deps(map[string]string{"depends_on": c.Depends[s]}), nil
	}
	return &sweepClash{Read: read, Shared: sweepShared(rows, under), Under: under}
}

// If Ready keeps a held story, the clash rule lets depends_on spare a shared build or no longer spares
// a stacked one, a story waits while its own build runs or twice under two spans, or the all row
// folds into an epic named all, a case here goes red.
func TestSweepAgainstPython(t *testing.T) {
	for _, c := range sweepTestCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			var calls [][3]any
			waits, epics, err := sweepReady(sweepTestBoard(c, &calls))
			if err != nil {
				t.Fatal(err)
			}
			if want := sweepTestSpans(c.Want.BoardReady); !slices.Equal(waits, want) {
				t.Errorf("Ready gave %v, want %v", waits, want)
			}
			if !maps.Equal(epics, c.Want.Epics) {
				t.Errorf("Ready's epics are %v, want %v", epics, c.Want.Epics)
			}
			if !slices.Equal(calls, c.Want.BuiltSinceCalls) {
				t.Errorf("BuiltSince calls %v, want %v", calls, c.Want.BuiltSinceCalls)
			}
			reads := map[string]int{}
			clash := sweepTestClash(c, reads)
			lo := math.Inf(-1)
			if c.Lo != nil {
				lo = *c.Lo
			}
			in := sweepIn{
				Ready: slices.Concat(sweepTestSpans(c.Ready), waits), Builds: sweepTestSpans(c.Builds), Epics: epics,
				Runs: func(k string) []sweepRun {
					var rs []sweepRun
					for _, r := range c.Runs[k] {
						rs = append(rs, sweepRun{r[0], r[1]})
					}
					return rs
				},
				Clashes: clash.clashes, Lo: lo, Hi: c.Hi, Epic: c.Epic,
			}
			out, err := sweepLines(in)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(out, c.Want.Out) {
				t.Errorf("rows\n%q\nwant\n%q", out, c.Want.Out)
			}
			for _, p := range c.Want.Clashes {
				hit, err := clash.clashes(p[0].(string), p[1].(string))
				if err != nil {
					t.Fatal(err)
				}
				if hit != p[2].(bool) {
					t.Errorf("clashes(%v, %v) = %v, want %v", p[0], p[1], hit, p[2])
				}
			}
			for s, n := range reads {
				if n != 1 {
					t.Errorf("story %s read %d times, want once", s, n)
				}
			}
		})
	}
}
