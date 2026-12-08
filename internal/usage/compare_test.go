package usage

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// pythonSeconds bounds the one python3 run.
const pythonSeconds = 60

// estimateDriver runs usage_estimate.py's main on each step on stdin, in order, and prints one JSON
// line per step: what main printed on stdout and stderr, and the files in the step's state folder.
// A step with mv moves one file over another, as usage_warned's mv -f does, and one with write
// writes a file. argv[1] is bin/lib.
const estimateDriver = `
import contextlib, io, json, os, sys
sys.path.insert(0, sys.argv[1])
import usage_estimate
for step in json.load(sys.stdin):
    if step["mv"]:
        os.replace(*step["mv"])
    if step["write"]:
        os.makedirs(os.path.dirname(step["write"][0]), exist_ok=True)
        open(step["write"][0], "w").write(step["write"][1])
    out, err = io.StringIO(), io.StringIO()
    if step["argv"]:
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            usage_estimate.main(step["argv"])
    files = {}
    if step["state"] and os.path.isdir(step["state"]):
        files = {n: open(os.path.join(step["state"], n)).read() for n in sorted(os.listdir(step["state"]))}
    print(json.dumps({"out": out.getvalue(), "err": err.getvalue(), "files": files}))
`

// step is one call of main, or a move or write before it. In State and Argv, stateMark stands for
// the side's own state folder.
type step struct {
	Argv  []string `json:"argv"`
	Mv    []string `json:"mv"`
	Write []string `json:"write"`
	State string   `json:"state"`
}

// stateMark is the state folder in a step, each side giving its own.
const stateMark = "@STATE@"

// stepResult is what a step printed and left, on either side.
type stepResult struct {
	Out   string            `json:"out"`
	Err   string            `json:"err"`
	Files map[string]string `json:"files"`
}

// walkStore is the real store, with WalkFiles as glob's recursive walk lists files: no dot name.
type walkStore struct{ store.Files }

func (walkStore) WalkFiles(dir, suffix string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case p != dir && strings.HasPrefix(d.Name(), "."):
			if d.IsDir() {
				return filepath.SkipDir
			}
		case !d.IsDir() && strings.HasSuffix(d.Name(), suffix):
			if info, err := os.Stat(p); err == nil {
				out[p] = info.ModTime()
			}
		}
		return nil
	})
	return out, err
}

// extraLog is lines in odd shapes beside the shell test's: costs that are not whole, ids Python's
// set holds as one, models as a list and an object, a bool token, a time with no offset, and lines
// every reader skips.
var extraLog = strings.Join([]string{
	`{"timestamp":"2026-11-13T09:00:00.000Z","message":{"id":"x1","model":"claude-sonnet-5","usage":{"input_tokens":1234,"cache_creation_input_tokens":5678,"cache_read_input_tokens":91011,"output_tokens":1213}}}`,
	`{"timestamp":"2026-11-13T09:01:00.000Z","message":{"id":"x2","model":"claude-haiku-5","usage":{"cache_read_input_tokens":333,"output_tokens":7}}}`,
	`{"timestamp":"2026-11-13T09:02:00.000Z","message":{"id":"x3","model":"claude-fable-5-2","usage":{"cache_read_input_tokens":7,"output_tokens":3.5}}}`,
	`{"timestamp":"2026-11-13T09:03:00.000Z","message":{"id":1,"model":"claude-opus-5-5","usage":{"input_tokens":3}}}`,
	`{"timestamp":"2026-11-13T09:04:00.000Z","message":{"id":1.0,"model":"claude-opus-5-5","usage":{"input_tokens":5000000}}}`,
	`{"timestamp":"2026-11-13T09:05:00.000Z","message":{"id":"x4","model":["claude","fable"],"usage":{"input_tokens":100000}}}`,
	`{"timestamp":"2026-11-13T09:06:00.000Z","message":{"id":"x5","model":{"opus":1},"usage":{"input_tokens":100000}}}`,
	`{"timestamp":"2026-11-13T09:07:00.000Z","message":{"id":"x6","model":"claude-opus-5-5","usage":{"input_tokens":true,"output_tokens":99}}}`,
	`{"timestamp":"2026-11-13T08:00:00","message":{"id":"x7","model":"claude-opus-5-5","usage":{"input_tokens":200000}}}`,
	`{"timestamp":"2026-11-13T09:08:00.000Z","message":{"id":"x8","model":"claude-opus-5-5","\u0075sage":{"input_tokens":9000000}}}`,
	`{"timestamp":"yesterday","message":{"id":"x9","model":"claude-opus-5-5","usage":{"input_tokens":9000000}}}`,
	`{"timestamp":"2026-11-13T09:09:00.000Z","message":"usage"}`,
	`{"timestamp":"2026-11-13T09:10:00.000Z","message":{"id":"x10","model":"claude-opus-5-5","usage":{"input_tokens":"7"}}}`,
	`{"timestamp":"2026-11-13T09:11:00.000Z","message":{"id":"x11","model":null,"usage":{"input_tokens":7}}}`,
	`{"timestamp":"2026-11-13T09:12:00.000Z","message":{"id":"x12","model":"gpt-x","usage":{"input_tokens":7}}}`,
	`not json, though it says "usage"`,
	// the same line in a.jsonl: one turn, whichever file is read first
	strings.TrimSuffix(turnLine("2026-11-13T09:13:00.000Z", "both", opus, 123457), "\n"),
}, "\r\n") + "\n"

// compareFixture writes the logs and readings under a new root, and returns the root.
func compareFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	m := logs()
	m.files[projects+"/-proj/s2.jsonl"] = []byte(turnLine("2026-11-17T09:00:00.050Z", "f4", fable, million))
	m.files[projects+"/-proj/extra.jsonl"] = []byte(extraLog)
	m.files[projects+"/-proj/s1/subagents/a.jsonl"] = append(m.files[projects+"/-proj/s1/subagents/a.jsonl"],
		turnLine("2026-11-13T09:13:00.000Z", "both", opus, 123457)...)
	m.files[projects+"/-proj/stale.jsonl"] = []byte(turnLine("2026-11-13T09:00:00.000Z", "stale", opus, 100*million))
	m.files[projects+"/.hidden/h.jsonl"] = []byte(turnLine("2026-11-13T09:00:00.000Z", "hidden", opus, 100*million))
	readings := map[string]string{
		"good":  theReading,
		"zero":  "2026-11-12T12:00Z 2026-11-17T09:00Z 30 0\n",
		"early": "2026-11-11T09:30Z 2026-11-17T09:00Z 90 20\n",
		"bad":   badReading,
		"range": "2026-11-12T12:00Z 2026-11-17T09:00Z 30 101\n",
		"crlf":  "# a comment\r\n\r\n2026-11-12T12:00:00.000Z 2026-11-17T09:00Z 3_0 2e1 # trailing\r\n",
		"local": "2026-11-12T12:00 2026-11-17T09:00 30.5 19.25\n",
		"ws":    "\x1c2026-11-12T12:00Z\t2026-11-17T09:00Z\u00a030 20\n",
	}
	for name, text := range readings {
		m.files["/c/readings/"+name] = []byte(text)
	}
	for name, data := range m.files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(root, projects, "-proj/stale.jsonl"), old, old); err != nil {
		t.Fatal(err)
	}
	return root
}

// compareSteps is every step both sides run, over the fixture under root.
func compareSteps(root string) []step {
	proj := filepath.Join(root, projects)
	rd := func(name string) []string { return []string{"--reading", filepath.Join(root, "/c/readings", name)} }
	var steps []step
	for _, now := range []string{theNow, "2026-11-12T11:59Z", "2026-11-10T09:00Z", "2026-11-17T08:59:59.750Z", "2026-11-17T09:00:00.100Z", "2026-11-25T00:00Z"} {
		steps = append(steps, step{Argv: []string{proj, "--now", now}})
		for _, r := range []string{"good", "zero", "early", "bad", "range", "crlf", "local", "ws", "missing"} {
			steps = append(steps, step{Argv: append([]string{proj, "--now", now}, rd(r)...)})
		}
	}
	warn := func(seq, pct, now string, more ...string) step {
		st := stateMark + seq
		return step{Argv: append([]string{proj, "--warn", pct, "--state", st, "--now", now}, more...), State: st}
	}
	// a malformed reading warns once per --every, and not once the week's line has printed
	bad := append([]string{"--every", "600"}, rd("bad")...)
	steps = append(steps, warn("a", "99", theNow, bad...), warn("a", "99", "2026-11-14T12:09:59Z", bad...),
		warn("a", "99", "2026-11-14T12:10:00Z", bad...),
		step{Write: []string{stateMark + "a/usage-warned", "1794654000.0\n"}, State: stateMark + "a"},
		warn("a", "99", "2026-11-14T13:00:00Z", bad...))
	// the line, with the percent as %g writes it
	for i, pct := range []string{"60", "68.04", "0.5", "1e-05", "68.05", "1234567", "nan"} {
		steps = append(steps, warn("b"+strconv.Itoa(i), pct, theNow, rd("good")...), warn("c"+strconv.Itoa(i), pct, theNow))
	}
	// at the reset, with usage-pending moved to usage-warned as wait --lead moves it
	steps = append(steps, warn("d", "1", "2026-11-17T08:59:59.750Z", rd("good")...),
		step{Mv: []string{stateMark + "d/usage-pending", stateMark + "d/usage-warned"}, State: stateMark + "d"},
		warn("d", "1", "2026-11-17T08:59:59.900Z", rd("good")...), warn("d", "1", "2026-11-17T09:00:00.100Z", rd("good")...))
	return steps
}

// sideSteps is steps with stateMark as dir.
func sideSteps(steps []step, dir string) []step {
	out := make([]step, len(steps))
	swap := func(xs []string) []string {
		if xs == nil {
			return nil
		}
		ys := make([]string, len(xs))
		for i, x := range xs {
			ys[i] = strings.ReplaceAll(x, stateMark, dir+"/")
		}
		return ys
	}
	for i, s := range steps {
		out[i] = step{Argv: swap(s.Argv), Mv: swap(s.Mv), Write: swap(s.Write), State: strings.ReplaceAll(s.State, stateMark, dir+"/")}
	}
	return out
}

// pythonSteps runs the steps through usage_estimate.py, with python3 -I so no PYTHONPATH or user site
// reaches it.
func pythonSteps(t *testing.T, steps []step) []stepResult {
	t.Helper()
	lib, err := filepath.Abs(filepath.Join("..", "..", "bin", "lib"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(lib, "usage_estimate.py")); err != nil {
		t.Fatalf("usage_estimate.py is not where the test looks: %v", err)
	}
	stdin, err := json.Marshal(steps)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pythonSeconds*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-I", "-c", estimateDriver, lib)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("python3 -I over usage_estimate.py: %v\n%s", err, stderr.String())
	}
	var res []stepResult
	for _, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		var r stepResult
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("the driver printed %q: %v", line, err)
		}
		res = append(res, r)
	}
	return res
}

// goMain is usage_estimate.py's main over the Go, printing what main prints.
func goMain(t *testing.T, argv []string) stepResult {
	t.Helper()
	s := walkStore{}
	opts := map[string]string{}
	for i := 1; i+1 < len(argv); i += 2 {
		opts[argv[i]] = argv[i+1]
	}
	var r *Reading
	var problem string
	if path, ok := opts["--reading"]; ok {
		var err error
		if r, problem, err = ReadReading(s, path); err != nil {
			t.Fatal(err)
		}
	}
	now, ok := epoch(opts["--now"])
	if !ok {
		t.Fatalf("--now %q does not read", opts["--now"])
	}
	line := func(s string) string {
		if s == "" {
			return ""
		}
		return s + "\n"
	}
	if pct, ok := opts["--warn"]; ok {
		p, ok1 := pyFloat(pct)
		every, ok2 := pyFloat(opts["--every"])
		if !ok2 {
			every = 0
		}
		w, err := Warn(s, WarnArgs{Projects: argv[0], State: opts["--state"], Reading: r, Problem: problem, Percent: p, Every: every}, now)
		if !ok1 || err != nil {
			t.Fatalf("--warn %q: %v", pct, err)
		}
		return stepResult{Out: line(w.Line), Err: line(w.Warning)}
	}
	e := Estimate(s, argv[0], r, now)
	calibrated := any(nil)
	if e.Calibrated != "" {
		calibrated = e.Calibrated
	}
	out, err := json.Marshal(map[string]any{"week": e.Week, "fable": e.Fable, "week_start": e.WeekStart, "calibrated": calibrated,
		"weight": map[string]float64{"fable": e.WeightFable, "other": e.WeightOther}})
	if err != nil {
		t.Fatal(err)
	}
	return stepResult{Out: string(out) + "\n", Err: line(problem)}
}

// goSteps runs the steps through the Go.
func goSteps(t *testing.T, steps []step) []stepResult {
	t.Helper()
	var res []stepResult
	for _, s := range steps {
		if s.Mv != nil {
			if err := os.Rename(s.Mv[0], s.Mv[1]); err != nil {
				t.Fatal(err)
			}
		}
		if s.Write != nil {
			if err := os.MkdirAll(filepath.Dir(s.Write[0]), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(s.Write[0], []byte(s.Write[1]), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var r stepResult
		if s.Argv != nil {
			r = goMain(t, s.Argv)
		}
		r.Files = map[string]string{}
		entries, _ := os.ReadDir(s.State)
		for _, e := range entries {
			data, err := os.ReadFile(filepath.Join(s.State, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			r.Files[e.Name()] = string(data)
		}
		res = append(res, r)
	}
	return res
}

// estimateJSON is the JSON form's output, read back as numbers so the two sides compare by value.
type estimateJSON struct {
	Week       float64            `json:"week"`
	Fable      float64            `json:"fable"`
	WeekStart  string             `json:"week_start"`
	Calibrated *string            `json:"calibrated"`
	Weight     map[string]float64 `json:"weight"`
}

// sameOut reports whether two outputs say the same: the JSON form's by value, as json.dumps and Go
// write a float's digits differently, and the --warn form's byte for byte.
func sameOut(a, b string) bool {
	var x, y estimateJSON
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return a == b
	}
	xs, _ := json.Marshal(x)
	ys, _ := json.Marshal(y)
	return bytes.Equal(xs, ys)
}

// If any rule of the port drifts from usage_estimate.py, a step's output or state files differ and
// this goes red: the estimate over the logs and each reading at several times, and --warn's lines,
// holds and files.
func TestCompareWithPython(t *testing.T) {
	root := compareFixture(t)
	steps := compareSteps(root)
	py := pythonSteps(t, sideSteps(steps, filepath.Join(root, "py-state")))
	gos := goSteps(t, sideSteps(steps, filepath.Join(root, "go-state")))
	if len(py) != len(steps) || len(gos) != len(steps) {
		t.Fatalf("%d steps, python gave %d results and go %d", len(steps), len(py), len(gos))
	}
	lines := 0
	for i, s := range steps {
		p, g := py[i], gos[i]
		if !sameOut(p.Out, g.Out) || p.Err != g.Err || !sameFiles(p.Files, g.Files) {
			t.Errorf("step %d %v:\npython %+v\n    go %+v", i, s, p, g)
		}
		if strings.HasPrefix(p.Out, "usage: ") {
			lines++
		}
	}
	// A positive control: the steps print lines, so a side that printed none would not pass.
	if lines < 5 {
		t.Errorf("python printed %d usage: lines over the steps, want 5 or more", lines)
	}
}

func sameFiles(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
