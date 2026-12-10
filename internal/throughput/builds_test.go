package throughput

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"
	_ "time/tzdata" // the recorded zone, wherever the test runs
)

// buildsFile holds each case with what flow_throughput.py gave for it, recorded once by python3
// (the version it names) under TZ buildsZone, so the test starts no python3 and still holds once
// the Python is gone. A build case also holds the values the Python read from its files (its
// builder lines, close lines and each session log's last time), which the section hands Builds.
const buildsFile = "testdata/builds.json"

// buildsZone is the TZ python3 ran under for buildsFile.
const buildsZone = "America/New_York"

// buildsProjectKey is the recording's key for the project's row, which Python prints as all.
const buildsProjectKey = ""

type buildsRecording struct {
	Recorded struct{ Python, TZ string }
	Builds   []buildsCase
	Running  []buildsRunningCase
	Chain    []buildsChainCase
}

type buildsCase struct {
	Name, Since, Until string
	Rows               []Row
	Builders           []Builder
	Closes             []Close
	Last               map[string]*float64
	Deps               map[string][]string
	Want               struct {
		Project []buildsRecorded
		Epics   map[string][]buildsRecorded
		Running map[string][2]string
		Chain   map[string]int
	}
}

// buildsRecorded is one build as Python's dict holds it, its end null where it has none.
type buildsRecorded struct {
	Slug, PR string
	Start    float64
	End      *float64
}

type buildsRunningCase struct {
	Name   string
	Builds [][2]*float64
	Want   [2]string
}

type buildsChainCase struct {
	Name  string
	Slugs []string
	Deps  map[string][]string
	Want  int
}

// buildsStoryCases are the cases the story names, so a re-recording that drops one fails.
var buildsStoryCases = []string{
	"a log-less retry", "a build never closed with a retry after it", "a close after --until",
	"two builds closing at one time", "a damaged date", "a depends_on cycle and a dep outside the slugs",
	"an end and a start at one time", "a two-slug cycle", "a dep outside the slugs",
}

// buildsLoad reads the recording and sets time.Local to the zone it was made in, until the test ends.
func buildsLoad(t *testing.T) buildsRecording {
	t.Helper()
	b, err := os.ReadFile(buildsFile)
	if err != nil {
		t.Fatal(err)
	}
	var r buildsRecording
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if r.Recorded.TZ != buildsZone {
		t.Fatalf("%s was recorded under TZ=%s, want %s", buildsFile, r.Recorded.TZ, buildsZone)
	}
	zone, err := time.LoadLocation(buildsZone)
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = saved })
	return r
}

// buildsAsRecorded is bs as the recording holds them.
func buildsAsRecorded(bs []Build) []buildsRecorded {
	out := []buildsRecorded{}
	for _, b := range bs {
		r := buildsRecorded{Slug: b.Slug, PR: b.PR, Start: b.Start}
		if b.Ended {
			end := b.End
			r.End = &end
		}
		out = append(out, r)
	}
	return out
}

// buildsSlugs is the slugs of bs, each once.
func buildsSlugs(bs []Build) []string {
	var out []string
	for _, b := range bs {
		if !slices.Contains(out, b.Slug) {
			out = append(out, b.Slug)
		}
	}
	return out
}

func TestBuildsRecordingHoldsTheStoryCases(t *testing.T) {
	r := buildsLoad(t)
	var names []string
	for _, c := range r.Builds {
		names = append(names, c.Name)
	}
	for _, c := range r.Running {
		names = append(names, c.Name)
	}
	for _, c := range r.Chain {
		names = append(names, c.Name)
	}
	for _, want := range buildsStoryCases {
		if !slices.Contains(names, want) {
			t.Errorf("%s has no case %q", buildsFile, want)
		}
	}
}

// TestBuildsMatchPython runs Builds over each case's recorded inputs and checks every build, each
// group's running figures and each group's chain against what python3 printed.
func TestBuildsMatchPython(t *testing.T) {
	for _, c := range buildsLoad(t).Builds {
		t.Run(c.Name, func(t *testing.T) {
			in := Input{Rows: c.Rows, Builders: c.Builders, Closes: c.Closes, Since: c.Since, Until: c.Until,
				LastEntry: func(b Builder) (float64, bool) {
					at := c.Last[b.Session]
					if at == nil {
						return 0, false
					}
					return *at, true
				}}
			got, err := Builds(in)
			if err != nil {
				t.Fatal(err)
			}
			if p := buildsAsRecorded(got.Project); !reflect.DeepEqual(p, c.Want.Project) {
				t.Errorf("project builds\n got %+v\nwant %+v", p, c.Want.Project)
			}
			epics := map[string][]buildsRecorded{}
			groups := map[string][]Build{buildsProjectKey: got.Project}
			for e, bs := range got.Epics {
				epics[e], groups[e] = buildsAsRecorded(bs), bs
			}
			if !reflect.DeepEqual(epics, c.Want.Epics) {
				t.Errorf("epic builds\n got %+v\nwant %+v", epics, c.Want.Epics)
			}
			if len(groups) != len(c.Want.Running) {
				t.Errorf("%d groups, want %d", len(groups), len(c.Want.Running))
			}
			for g, bs := range groups {
				if mean, most := Running(bs); [2]string{mean, most} != c.Want.Running[g] {
					t.Errorf("group %q running = %q, %q, want %q", g, mean, most, c.Want.Running[g])
				}
				if n := Chain(buildsSlugs(bs), c.Deps); n != c.Want.Chain[g] {
					t.Errorf("group %q chain = %d, want %d", g, n, c.Want.Chain[g])
				}
			}
		})
	}
}

func TestRunningMatchesPython(t *testing.T) {
	for _, c := range buildsLoad(t).Running {
		var bs []Build
		for _, s := range c.Builds {
			b := Build{Start: *s[0]}
			if s[1] != nil {
				b.End, b.Ended = *s[1], true
			}
			bs = append(bs, b)
		}
		if mean, most := Running(bs); [2]string{mean, most} != c.Want {
			t.Errorf("%s: Running = %q, %q, want %q", c.Name, mean, most, c.Want)
		}
	}
}

func TestChainMatchesPython(t *testing.T) {
	for _, c := range buildsLoad(t).Chain {
		if n := Chain(c.Slugs, c.Deps); n != c.Want {
			t.Errorf("%s: Chain = %d, want %d", c.Name, n, c.Want)
		}
	}
}

// TestBuildsUntilFails pins the error Python raises when --until does not parse, and when the day
// after it leaves the years Python can hold.
func TestBuildsUntilFails(t *testing.T) {
	for until, want := range map[string]string{
		"2026-1x-01": "Invalid isoformat string: '2026-1x-01'",
		"9999-12-31": "date value out of range",
	} {
		if _, err := Builds(Input{Until: until}); err == nil || err.Error() != want {
			t.Errorf("Builds(until %s) = %v, want %q", until, err, want)
		}
	}
	if _, err := Builds(Input{Until: "9999-12-30"}); err != nil {
		t.Errorf("Builds(until 9999-12-30), flow's default, = %v", err)
	}
}

// TestBuildsLastEntryOfZeroIsNone pins Python's truth test on an end: a session log whose last time
// is the epoch gives no end, as 0.0 is false.
func TestBuildsLastEntryOfZeroIsNone(t *testing.T) {
	in := Input{Rows: []Row{{Slug: "z", Started: "1970-01-01T00:00:00Z", Date: "2026-10-01"}},
		Builders: []Builder{{Name: "build-z"}}, Since: "2026-10-01", Until: "2026-10-01",
		LastEntry: func(Builder) (float64, bool) { return 0, true }}
	got, err := Builds(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Project) != 1 || got.Project[0].Ended || got.Project[0].Start != 0 || math.Signbit(got.Project[0].Start) {
		t.Errorf("Builds = %+v, want one build starting at 0 with no end", got.Project)
	}
}
