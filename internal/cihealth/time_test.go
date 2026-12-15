package cihealth

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// timeFile holds the cases, each with what flow_ci_health.py's own functions, and main's own lines
// from the health row through the CI time table, gave on each pass, recorded once by python3 (the
// version it names) under the TZ it names, over the same scripted gh and cache.
// Since the recording, each commits record a run writes keeps its committer date too, and its
// records were given it by hand: "committer": {"date": null}, as no scripted answer has one.
const timeFile = "testdata/time.json"

// timeZone is the TZ the recording was made under, which a naive time's seconds depend on.
const timeZone = "America/New_York"

// timeCase is one case: a cache folder (SWARM_GH_CACHE, or unset), gh's scripted answers, and the
// steps each pass runs. Each pass is a new State, as a new flow run is, over the same cache and the
// answers the passes before it left.
type timeCase struct {
	Name    string        `json:"name"`
	Cache   bool          `json:"cache"`
	Answers []readsAnswer `json:"answers"`
	Steps   []timeStepIn  `json:"steps"`
	Want    []timePass    `json:"want"`
}

// timeStepIn is one step: Do names the function, and the rest are its arguments.
type timeStepIn struct {
	Do     string              `json:"do"`
	Value  json.RawMessage     `json:"value"`
	Rows   []map[string]string `json:"rows"`
	Epic   string              `json:"epic"`
	Start  string              `json:"start"`
	End    string              `json:"end"`
	Since  string              `json:"since"`
	Until  string              `json:"until"`
	URLs   []string            `json:"urls"`
	URL    string              `json:"url"`
	Now    []string            `json:"now"`
	Before []string            `json:"before"`
	Times  []json.RawMessage   `json:"times"`
}

// timePass is what one pass gave: each step's result as json.dumps wrote it, the gh calls in order
// with the seconds each was given, the cache's files after, WHY and ERROR.
type timePass struct {
	Results []string          `json:"results"`
	Calls   []readsCall       `json:"calls"`
	Tree    map[string]string `json:"tree"`
	Why     map[string]string `json:"why"`
	Error   string            `json:"error"`
}

// If the windows, the health row, the CI time or the trend drift from flow_ci_health.py's, a step's
// result, main's lines, the call log, the cache files, WHY or ERROR stops matching what python3
// recorded, and this goes red. Among them, it goes red when:
//   - a cancelled run counts as red, or a flake goes uncounted;
//   - a run whose createdAt does not parse adds minutes to its head;
//   - a PR in both windows counts in the window before, or the window before has other dates;
//   - CITime times a run that is not on the newest head, keeps a job an earlier attempt carried
//     over, keeps a job name's control characters, or breaks a tie of two jobs another way;
//   - Windowed keeps a row off github.com or another epic's, or the first of two rows of one PR;
//   - Secs reads a time Python's fromisoformat does not, or the other way round;
//   - an error's text is not what Python's str(e) gives.
func TestTimeAsPythonRecorded(t *testing.T) {
	raw, err := os.ReadFile(timeFile)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Python string     `json:"python"`
		TZ     string     `json:"tz"`
		Cases  []timeCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Cases) == 0 {
		t.Fatalf("%s holds no cases", timeFile)
	}
	if data.TZ != timeZone {
		t.Fatalf("%s was recorded under TZ=%s, want %s", timeFile, data.TZ, timeZone)
	}
	zone, err := time.LoadLocation(timeZone)
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = saved })
	t.Logf("recorded with python3 %s under TZ=%s", data.Python, data.TZ)
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) { timeRunCase(t, c) })
	}
}

func timeRunCase(t *testing.T, c timeCase) {
	root := t.TempDir()
	cache := ""
	if c.Cache {
		cache = root
	}
	t.Setenv("SWARM_GH_CACHE", cache)
	t.Setenv("SWARM_GH_FRESH", "")
	t.Setenv("SWARM_SLEEP_SCALE", "0.001") // swarm.sh's floor, as the recorder ran: a 5xx is retried at once
	if len(c.Want) == 0 {
		t.Fatal("the case has no recorded pass")
	}
	host := &readsHost{answers: slices.Clone(c.Answers)}
	for pass, want := range c.Want {
		mark := len(host.calls)
		st := NewState(&report.GH{Host: host, Store: store.Files{}}, store.Files{})
		for i, s := range c.Steps {
			if got := timeStep(t, st, s); i >= len(want.Results) || got != want.Results[i] {
				t.Errorf("pass %d, step %d (%s): got\n%s\nwant\n%s", pass+1, i+1, s.Do, got, readsAt(want.Results, i))
			}
		}
		if got := host.calls[mark:]; !slices.EqualFunc(got, want.Calls, readsSameCall) {
			t.Errorf("pass %d: gh calls\n%v\nwant\n%v", pass+1, got, want.Calls)
		}
		if got := readsTree(t, root); !maps.Equal(got, want.Tree) {
			t.Errorf("pass %d: cache files\n%q\nwant\n%q", pass+1, got, want.Tree)
		}
		if !maps.Equal(st.Why, want.Why) {
			t.Errorf("pass %d: WHY %q, want %q", pass+1, st.Why, want.Why)
		}
		if st.GH.Error != want.Error {
			t.Errorf("pass %d: ERROR %q, want %q", pass+1, st.GH.Error, want.Error)
		}
	}
}

// timeStep runs one step and gives its result as json.dumps writes it.
func timeStep(t *testing.T, st *State, s timeStepIn) string {
	var v any
	switch s.Do {
	case "secs":
		if at, ok := Secs(readsDecode(t, s.Value)); ok {
			v = at
		}
	case "windowed":
		prs, err := Outcomes{Rows: s.Rows, Epic: s.Epic}.Windowed(s.Start, s.End)
		v = readsOutcome(timeStrings(prs), err)
	case "health":
		row, unread, err := st.Health(s.URLs)
		v = readsOutcome([]any{timeStrings(row), timeStrings(unread)}, err)
	case "ci_time":
		got, ok, err := st.CITime(s.URL)
		v = readsOutcome(timeValue(got, ok), err)
	case "summary":
		got, err := Summary(timeTimes(t, s.Times))
		v = readsOutcome(timeValue(got, got != nil), err) // None for no times
	case "trend":
		rows, unread, err := st.Trend(s.Now, s.Before)
		out := []any{}
		for _, r := range rows {
			out = append(out, timeStrings(r))
		}
		v = readsOutcome([]any{out, []any{timeStrings(unread[0]), timeStrings(unread[1])}}, err)
	case "main":
		v = timeMain(t, st, s)
	default:
		t.Fatalf("no step %q", s.Do)
	}
	return string(timeEncode(t, v))
}

// timeMain is what main prints from the health row through the CI time table, as the section's root
// runs it: Windowed over since to until, HealthLines, Before and TrendLines. A raise ends the lines
// printed so far.
func timeMain(t *testing.T, st *State, s timeStepIn) any {
	start, err := time.Parse(timeISODate, s.Since)
	if err != nil {
		t.Fatal(err)
	}
	end, err := time.Parse(timeISODate, s.Until)
	if err != nil {
		t.Fatal(err)
	}
	o := Outcomes{Rows: s.Rows, Epic: s.Epic}
	var lines []string
	fail := func(err error) any {
		return pyjson.Object{{Key: "lines", Value: timeStrings(lines)}, {Key: "raise", Value: err.Error()}}
	}
	now, err := o.Windowed(s.Since, end.Format(timeISODate))
	if err != nil {
		return fail(err)
	}
	health, err := st.HealthLines(now)
	if lines = append(lines, health...); err != nil {
		return fail(err)
	}
	before, err := o.Before(now, start, end)
	if err != nil {
		return fail(err)
	}
	trend, err := st.TrendLines(now, before)
	if lines = append(lines, trend...); err != nil {
		return fail(err)
	}
	return pyjson.Object{{Key: "lines", Value: timeStrings(lines)}, {Key: "raise", Value: nil}}
}

// timeValue is a PRTime as Python's tuple, () for nil with ok, None without.
func timeValue(got *PRTime, ok bool) any {
	switch {
	case !ok:
		return nil
	case got == nil:
		return []any{}
	}
	return []any{got.Minutes, got.Job, got.JobMinutes}
}

// timeTimes reads summary's times, each [minutes, job, job minutes].
func timeTimes(t *testing.T, raw []json.RawMessage) []PRTime {
	var out []PRTime
	for _, r := range raw {
		var x [3]any
		if err := json.Unmarshal(r, &x); err != nil {
			t.Fatal(err)
		}
		m, okM := x[0].(float64)
		job, okJ := x[1].(string)
		jm, okJM := x[2].(float64)
		if !okM || !okJ || !okJM {
			t.Fatalf("%s is not [minutes, job, job minutes]", r)
		}
		out = append(out, PRTime{Minutes: m, Job: job, JobMinutes: jm})
	}
	return out
}

func timeStrings(xs []string) []any {
	out := []any{}
	for _, x := range xs {
		out = append(out, x)
	}
	return out
}

// timeEncode is json.dumps(v): pyjson's encoding, with a float written as Python's repr writes it,
// where pyjson takes whole floats alone.
func timeEncode(t *testing.T, v any) []byte {
	switch x := v.(type) {
	case float64:
		return []byte(readsFloat(x))
	case []any:
		b := []byte{'['}
		for i, item := range x {
			if i > 0 {
				b = append(b, ", "...)
			}
			b = append(b, timeEncode(t, item)...)
		}
		return append(b, ']')
	case pyjson.Object:
		b := []byte{'{'}
		for i, m := range x {
			if i > 0 {
				b = append(b, ", "...)
			}
			b = append(append(append(b, timeEncode(t, m.Key)...), ": "...), timeEncode(t, m.Value)...)
		}
		return append(b, '}')
	case int:
		return []byte(strconv.Itoa(x))
	}
	b, err := pyjson.Encode(v)
	if err != nil {
		t.Fatalf("%v: %v", v, err)
	}
	return b
}
