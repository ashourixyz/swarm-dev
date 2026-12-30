package reviewagent

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/start"
)

// startCases is where the scenes and bash's recorded runs of them are (its recorder, since deleted).
const startCases = "testdata/review_start"

// startFake is one scene's case file as fakes: what each step gives, and what the run did.
type startFake struct {
	c                  map[string]string
	tryTaken, tryCalls int
	starts             int
	proj               string
	calls, events      []string
}

// startCase reads a .case file: <key><TAB><value> lines, # lines skipped.
func startCase(t *testing.T, path string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c := map[string]string{"slug": "s1", "pr": "https://github.com/o/r/pull/7", "status": "ready", "done": "- (1) it works",
		"listed": "1", "state": "none", "close": "ok"}
	for l := range strings.SplitSeq(string(b), "\n") {
		if k, v, ok := strings.Cut(l, "\t"); ok && !strings.HasPrefix(k, "#") {
			c[k] = v
		}
	}
	return c
}

// setup writes the board and the reviews folder as the recorder does.
func (f *startFake) setup(t *testing.T) {
	t.Helper()
	f.proj = t.TempDir()
	reviews := f.proj + startReviews
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(f.proj+"/board/stories", 0o755))
	must(os.MkdirAll(reviews, 0o755))
	story := "---\nstatus: " + f.c["status"] + "\n"
	if e := f.c["epic"]; e != "" {
		story += "epic: " + e + "\n"
	}
	must(os.WriteFile(f.proj+"/board/stories/s1.md", []byte(story+"---\n"), 0o644))
	if f.c["review_story"] != "" {
		must(os.WriteFile(f.proj+"/board/stories/review-s1.md", nil, 0o644))
	}
	old := map[string]string{"findings": "s1.md\x00head: OLD", "stop": "s1.stop.md\x00stopped: old",
		"findings.prev": "s1.md.prev\x00head: OLDER", "stop.prev": "s1.stop.md.prev\x00stopped: older"}
	for _, k := range strings.FieldsFunc(f.c["files"], func(r rune) bool { return r == ',' }) {
		name, text, _ := strings.Cut(old[k], "\x00")
		must(os.WriteFile(reviews+name, []byte(text+"\n"), 0o644))
	}
}

func (f *startFake) call(s ...string) { f.calls = append(f.calls, strings.Join(s, " ")) }

func (f *startFake) is(key string) bool { return f.c[key] == "1" }

// start is start_agent's stand-in: try N's <code>|<stderr>|<writes>, a start when the case has none.
func (f *startFake) start(r start.Request) (string, int) {
	f.starts++
	try := "unset"
	if f.tryTaken == 0 {
		try = "not taken"
	}
	outer := ""
	if r.OuterRetry {
		outer = "1"
	}
	f.call("start", r.Tab, r.Name, r.Cwd, r.Role, filepath.Base(r.PromptFile), "outer="+outer, "try="+try)
	spec, ok := f.c["start"+strconv.Itoa(f.starts)]
	if !ok {
		spec = "0||"
	}
	code, rest, _ := strings.Cut(spec, "|")
	i := strings.LastIndex(rest, "|")
	said, writes := strings.ReplaceAll(rest[:i], `\n`, "\n"), ","+rest[i+1:]+","
	reviews := f.proj + startReviews
	if strings.Contains(writes, ",findings,") {
		_ = os.WriteFile(reviews+"s1.md", []byte("head: NEW\n"), 0o644)
	}
	if strings.Contains(writes, ",stop,") {
		_ = os.WriteFile(reviews+"s1.stop.md", []byte("stopped: new\n"), 0o644)
	}
	n, _ := strconv.Atoi(code)
	return said, n
}

// deps is StartDeps over the fakes.
func (f *startFake) deps(out, errw *bytes.Buffer) StartDeps {
	failed := StartFailedDeps{FM: frontmatter.Reader{Store: store.Files{}, Board: f.proj + "/board", ProjectDir: f.proj},
		AgentPane: func(string) string {
			if f.starts > 0 {
				return f.c["pane"]
			}
			return f.c["pane_before"]
		},
		Listed:       func() bool { return f.is("listed") },
		ReadState:    func(string) string { return f.c["state"] },
		TabPane:      func(tab, name string) string { f.call("tab_pane", tab, name); return f.c["tab_pane"] },
		Took:         func(name, line string) bool { f.call("took", name, line); return f.is("took") },
		LoginExpired: func(string) bool { return f.is("expired") },
		Close: func(pane, name, slug string) bool {
			f.call("close", pane, name)
			if f.c["close"] == "herdr" {
				f.call("pane-closed", pane, name, slug)
			}
			return f.c["close"] != "no"
		},
	}
	return StartDeps{StartFailedDeps: failed, Starts: 3, Out: out, Err: errw,
		StartTry: func() string {
			f.tryCalls++
			f.tryTaken = 1
			return f.c["try"]
		},
		DoneWhen:  func(string) (string, error) { return f.c["done"], nil },
		AtHead:    func() (string, string, string, error) { return "/src", "/src-wt", "abc123", nil },
		Pass:      func(string) bool { return f.is("pass") },
		NameClash: func() error { return nil },
		Trusted:   func(string) error { return nil },
		Claude:    func() error { return nil },
		FreeName:  func(string) error { return nil },
		Base:      func(string) (string, error) { return "main", nil },
		Round:     func() (string, error) { return "1", nil },
		Brief: func(base, out, head, round string) (string, error) {
			return "\n  Review s1 on " + base + " at " + head + ", round " + round + ".\nmore\n", nil
		},
		Start: f.start,
		Event: func(cmd, outcome string) { f.events = append(f.events, cmd+"\ts1\t"+outcome) },
		Nap:   func(s float64) error { f.call("nap", strconv.FormatFloat(s, 'f', -1, 64)); return nil },
	}
}

// startQ is the recorder's q: s Go-quoted without its quotes, ~ for nothing.
func startQ(s string) string {
	if s == "" {
		return "~"
	}
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\t", `\t`, "\n", `\n`).Replace(s)
}

// startLines is lines, each ended by a newline, as a file holds them.
func startLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// run runs Start over the scene and gives its record in the recorder's form.
func (f *startFake) run(t *testing.T) string {
	t.Helper()
	f.setup(t)
	var out, errw bytes.Buffer
	rc := 0
	if err := Start(f.deps(&out, &errw), f.c["slug"], f.c["pr"]); err != nil {
		rc = 1
		errw.WriteString(startDie + err.Error() + "\n")
	}
	var b strings.Builder
	b.WriteString("rc " + strconv.Itoa(rc) + "\n")
	for _, kv := range [][2]string{{"stdout", out.String()}, {"stderr", errw.String()}, {"events", startLines(f.events)}, {"calls", startLines(f.calls)}} {
		b.WriteString(kv[0] + " " + startQ(kv[1]) + "\n")
	}
	for _, p := range []string{"reviews/s1.md", "reviews/s1.md.prev", "reviews/s1.stop.md", "reviews/s1.stop.md.prev", "reviews/s1.head", "briefs/review-s1.md"} {
		data, _ := os.ReadFile(f.proj + "/.swarm/" + p)
		b.WriteString(p + " " + startQ(string(data)) + "\n")
	}
	return strings.ReplaceAll(b.String(), f.proj, "/proj")
}

// TestStart holds Start and StartFailed to bash's recorded run of each scene: the exit, what it printed,
// its events, the steps it called and the files it left.
func TestStart(t *testing.T) {
	cases, err := filepath.Glob(startCases + "/*.case")
	if err != nil || len(cases) == 0 {
		t.Fatalf("no cases under %s: %v", startCases, err)
	}
	for _, path := range cases {
		t.Run(strings.TrimSuffix(filepath.Base(path), ".case"), func(t *testing.T) {
			want, err := os.ReadFile(strings.TrimSuffix(path, ".case") + ".want")
			if err != nil {
				t.Fatal(err)
			}
			f := &startFake{c: startCase(t, path)}
			got := f.run(t)
			if got != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
			if f.tryCalls != 1 {
				t.Errorf("SWARM_START_TRY read %d times, want once", f.tryCalls)
			}
		})
	}
}
