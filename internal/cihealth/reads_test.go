package cihealth

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// readsFile holds the cases, each with what flow_ci_health.py's own functions gave on each pass,
// recorded once by python3 (the version it names) over the same scripted gh and cache.
// Since the recording, each commits record a run writes keeps its committer date too, and its
// records were given it by hand: "committer": {"date": null}, as no scripted answer has one. The
// FAILED case was written by hand once CI's logs held go test's lines.
const readsFile = "testdata/reads.json"

// readsCase is one case: a cache folder (SWARM_GH_CACHE, or unset), the files in it before the first
// pass, gh's scripted answers, and the steps each pass runs. Each pass is a new State, as a new flow
// run is, over the same cache and the answers the passes before it left.
type readsCase struct {
	Name    string            `json:"name"`
	Cache   bool              `json:"cache"`
	Seed    map[string]string `json:"seed"`
	Answers []readsAnswer     `json:"answers"`
	Steps   []readsStepIn     `json:"steps"`
	Want    []readsPass       `json:"want"`
}

// readsAnswer is gh's answer to args, given times, each to the first call of args that finds it unused.
type readsAnswer struct {
	Args  []string `json:"args"`
	Out   string   `json:"out"`
	Err   string   `json:"err"`
	Exit  int      `json:"exit"`
	Times int      `json:"times"`
}

// readsStepIn is one step: Do names the function, and the rest are its arguments.
type readsStepIn struct {
	Do      string          `json:"do"`
	URL     string          `json:"url"`
	Repo    string          `json:"repo"`
	Run     json.RawMessage `json:"run"`
	Runs    json.RawMessage `json:"runs"`
	Read    string          `json:"read"`
	Args    []string        `json:"args"`
	Times   int             `json:"times"`
	Seconds *int            `json:"seconds"`
	Parse   string          `json:"parse"`
	Why     *string         `json:"why"`
	Value   json.RawMessage `json:"value"`
	Text    string          `json:"text"`
}

// readsPass is what one pass gave: each step's result as json.dumps wrote it, the gh calls in order
// with the seconds each was given, the cache's files after, WHY, ERROR, LIMIT and FLAKY_SPENT.
type readsPass struct {
	Results []string          `json:"results"`
	Calls   []readsCall       `json:"calls"`
	Tree    map[string]string `json:"tree"`
	Why     map[string]string `json:"why"`
	Error   string            `json:"error"`
	Limit   string            `json:"limit"`
	Spent   int               `json:"spent"`
}

type readsCall struct {
	Args    []string `json:"args"`
	Seconds int      `json:"seconds"`
}

// readsHost answers each call from the case's answers, logging it with the seconds its context
// allows. A call with no unused answer is logged and answered as a gh that exited 1, so the log says
// which call the recording never made.
type readsHost struct {
	answers []readsAnswer
	calls   []readsCall
}

func (h *readsHost) Run(ctx context.Context, args ...string) iface.GhResult {
	seconds := -1
	if deadline, ok := ctx.Deadline(); ok {
		seconds = int(math.Round(time.Until(deadline).Seconds()))
	}
	h.calls = append(h.calls, readsCall{Args: slices.Clone(args), Seconds: seconds})
	for i := range h.answers {
		if a := &h.answers[i]; a.Times > 0 && slices.Equal(a.Args, args) {
			a.Times--
			return iface.GhResult{Stdout: []byte(a.Out), Stderr: []byte(a.Err), Exit: a.Exit}
		}
	}
	return iface.GhResult{Stderr: []byte("no recorded answer\n"), Exit: 1}
}

// If a read, the cap or the cache drifts from flow_ci_health.py's, a step's result, the call log, the
// cache files, WHY, ERROR, LIMIT or the cap's count stops matching what python3 recorded, and this
// goes red. Among them, it goes red when:
//   - Tally pairs a flake across two events, or Red takes cancelled for red;
//   - Capped makes a call once the limit is spent, lets one through past FlakyCalls, or gives the
//     answer of the call that spent the limit;
//   - HeadRuns caches an open PR's runs, or a run still in progress;
//   - HeadRuns or PRRuns read a PR twice, a PR gh could not read included;
//   - Conclusions caches an attempt under another name, caches none, swallows a Stop, or reads
//     through Gh where it is given CappedGh;
//   - GitHub or Failed read \d, \s or \S as Go does;
//   - Failed takes a line that is indented, quoted or has more after it, a package that did not build
//     or set up, or a bash test file's line;
//   - an error's text is not what Python's str(e) gives.
func TestReadsAsPythonRecorded(t *testing.T) {
	raw, err := os.ReadFile(readsFile)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Python string      `json:"python"`
		Cases  []readsCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Cases) == 0 {
		t.Fatalf("%s holds no cases", readsFile)
	}
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) { readsRunCase(t, c) })
	}
}

func readsRunCase(t *testing.T, c readsCase) {
	root := t.TempDir()
	cache := ""
	if c.Cache {
		cache = root
	}
	t.Setenv("SWARM_GH_CACHE", cache)
	t.Setenv("SWARM_GH_FRESH", "")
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
			if got := readsStep(t, st, s); i >= len(want.Results) || got != want.Results[i] {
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
		if st.GH.Error != want.Error || st.GH.Limit != want.Limit || st.spent != want.Spent {
			t.Errorf("pass %d: ERROR %q, LIMIT %q, FLAKY_SPENT %d; want %q, %q, %d", pass+1,
				st.GH.Error, st.GH.Limit, st.spent, want.Error, want.Limit, want.Spent)
		}
	}
}

func readsAt(results []string, i int) string {
	if i < len(results) {
		return results[i]
	}
	return "(no result recorded)"
}

func readsSameCall(a, b readsCall) bool {
	return a.Seconds == b.Seconds && slices.Equal(a.Args, b.Args)
}

// readsTree is every file under root, by its path from root, holding its text.
func readsTree(t *testing.T, root string) map[string]string {
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// readsStep runs one step and gives its result as json.dumps writes it.
func readsStep(t *testing.T, st *State, s readsStepIn) string {
	var v any
	switch s.Do {
	case "head_runs":
		h, err := st.HeadRuns(s.URL)
		v = readsOutcome(readsHeadValue(h), err)
	case "pr_runs":
		runs, ok, err := st.PRRuns(s.URL)
		v = readsOutcome(readsRunsValue(runs, ok), err)
	case "conclusions":
		read := map[string]Reader{"gh": st.Gh, "capped": st.CappedGh}[s.Read]
		got, err := st.Conclusions(s.Repo, readsObject(t, s.Run), read)
		v = readsOutcome(readsList(got), err)
	case "attempts":
		runs := readsObjects(t, s.Runs)
		ok, err := st.Attempts(s.Repo, runs)
		v = readsOutcome([]any{readsRunsValue(runs, ok), readsRunsValue(runs, true)}, err)
	case "tally":
		v = readsTally(t, s)
	case "capped", "gh":
		v = readsCalls(st, s)
	case "drop":
		why := ""
		if s.Why != nil {
			why = *s.Why
		}
		st.Drop(s.URL, why)
	case "cached_run":
		v = CachedRun(readsDecode(t, s.Value))
	case "github":
		if m := GitHub.FindStringSubmatch(s.URL); m != nil {
			v = []any{m[1], m[2]}
		}
	case "failed":
		v = readsFailed(s.Text)
	case "red":
		v = readsOutcome(Red(readsDecode(t, s.Value)))
	default:
		t.Fatalf("no step %q", s.Do)
	}
	b, err := pyjson.Encode(v)
	if err != nil {
		t.Fatalf("%s: %v", s.Do, err)
	}
	return string(b)
}

// readsOutcome is v, or for an error what the recorder wrote for one: {"stop": its text} for a Stop,
// else {"raise": its text}.
func readsOutcome(v any, err error) any {
	var stop Stop
	switch {
	case errors.As(err, &stop):
		return pyjson.Object{{Key: "stop", Value: err.Error()}}
	case err != nil:
		return pyjson.Object{{Key: "raise", Value: err.Error()}}
	}
	return v
}

func readsHeadValue(h *Head) any {
	if h == nil {
		return nil
	}
	return []any{h.Newest, readsRunsValue(h.Runs, true)}
}

func readsRunsValue(runs []pyjson.Object, ok bool) any {
	if !ok {
		return nil
	}
	out := []any{}
	for _, r := range runs {
		out = append(out, r)
	}
	return out
}

// readsList is got as Python's list, or None for nil.
func readsList(got []any) any {
	if got == nil {
		return nil
	}
	return got
}

// readsTally tallies the step's runs in order through one Seen, each as [red, flakes] with a flake's
// attempts as [run, n], up to the first that fails.
func readsTally(t *testing.T, s readsStepIn) any {
	seen, out := Seen{}, []any{}
	for _, r := range readsObjects(t, s.Runs) {
		red, flakes, err := Tally(r, seen)
		if err != nil {
			return append(out, readsOutcome(nil, err))
		}
		fs := []any{}
		for _, f := range flakes {
			pairs := []any{}
			for _, a := range f {
				pairs = append(pairs, []any{a.Run, a.N})
			}
			fs = append(fs, pairs)
		}
		out = append(out, []any{red, fs})
	}
	return out
}

// readsCalls makes the step's call times through Capped or the section's gh, up to the first Stop.
func readsCalls(st *State, s readsStepIn) any {
	seconds, parse := GHSeconds, report.JSON
	if s.Seconds != nil {
		seconds = *s.Seconds
	}
	if s.Parse == "str" {
		parse = report.Text
	}
	out := []any{}
	for range max(s.Times, 1) {
		if s.Do == "gh" {
			out = append(out, st.GH.Call(seconds, parse, s.Args...))
			continue
		}
		got, err := st.Capped(seconds, parse, s.Args...)
		if out = append(out, readsOutcome(got, err)); err != nil {
			break
		}
	}
	return out
}

// readsFailed is each match of Failed in text: the line and the package.
func readsFailed(text string) any {
	out := []any{}
	for _, m := range Failed.FindAllStringSubmatch(text, -1) {
		out = append(out, []any{m[0], m[1]})
	}
	return out
}

func readsDecode(t *testing.T, raw json.RawMessage) any {
	v, err := pyjson.Decode(raw)
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return v
}

func readsObject(t *testing.T, raw json.RawMessage) pyjson.Object {
	o, ok := readsDecode(t, raw).(pyjson.Object)
	if !ok {
		t.Fatalf("%s is no object", raw)
	}
	return o
}

func readsObjects(t *testing.T, raw json.RawMessage) []pyjson.Object {
	list, ok := readsDecode(t, raw).([]any)
	if !ok {
		t.Fatalf("%s is no list", raw)
	}
	var out []pyjson.Object
	for _, v := range list {
		o, ok := v.(pyjson.Object)
		if !ok {
			t.Fatalf("%s holds a run that is no object", raw)
		}
		out = append(out, o)
	}
	return out
}
