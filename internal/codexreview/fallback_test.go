package codexreview

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/waitagent"
)

// The recordings, made at 430f7c94b with macOS's /bin/bash 3.2. fallbackTestFlow holds one file per
// run of codex_fallback, cut from bin/swarm.sh with fallback_skip, codex_why, fallback_close,
// fallback_brief, codex_findings, kill_tree, agent_name and json, over stubs that log each call:
// pane_name_of prints the case's holder, free_agent_name dies with its refusal, start_agent writes the
// tab record "w:1 <pane name>" and tab t:1 and then returns, fails or sleeps, wait_conductor writes two
// findings and prints idle, prints busy or sleeps, codex_end logs its fields, and herdr lists and
// closes the tabs of a file that starts with another fallback's tab, t:2 fallback-s10. A stop case is
// sent TERM once its call is logged. Each file is the case's inputs (in:), then the calls and
// codex_end's fields in order (call:, end:), stderr (err:), stdout (out:) and the exit; the run's temp
// root reads <root>. fallbackTestBrief holds the brief codex_fallback wrote in a full run of the
// scratch plugin's `bash bin/swarm.sh codex-review main`, for each cause, with SWARM_STORY=s1 and
// without (the checkout's folder, proj, names it then), over fallbackTestProject's files: rules.md as
// the plugin's, brief.md as the project brief, agents.md as AGENTS.md and s1.md and e1.md as the story
// and its epic. prompt.txt is codex's prompt for s1, the last argument codex got.
const (
	fallbackTestFlow    = "testdata/fallback/flow"
	fallbackTestBrief   = "testdata/fallback/brief"
	fallbackTestProject = "testdata/fallback/project"
	fallbackTestRoot    = "<root>"
	fallbackTestMinutes = 10
	fallbackTestModel   = "sonnet"
)

// fallbackTestCases is every flow recording, so one that goes missing fails.
var fallbackTestCases = []string{"noherdr", "notime", "notime-timeout", "held", "held-own", "free", "brief", "startfail",
	"startslow", "nofindings", "review", "review-prompt", "nostory", "warn", "stop-wait", "stop-start"}

// fallbackTestBriefError is the end of the line for a brief that cannot be written: mkdir(1)'s words
// in bash's, the os's in the Go's.
var fallbackTestBriefError = regexp.MustCompile(`(could not write its brief [^ ]+: ).*\)$`)

// fallbackFake is every fake one Fallback runs through, each call logged as bash's stubs logged it.
type fallbackFake struct {
	t       *testing.T
	root    string
	in      map[string]string
	mu      sync.Mutex
	calls   []string
	tabs    [][2]string // id, label
	base    time.Time
	offset  time.Duration
	entered chan struct{} // closed once the call the case stops in has begun
}

func (f *fallbackFake) log(line string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, line)
}

func (f *fallbackFake) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.base.Add(f.offset)
}

// stopIn closes entered when call is the one the case is stopped in.
func (f *fallbackFake) stopIn(call string) {
	if f.in["stop"] == call {
		close(f.entered)
	}
}

// start is start_agent's stub: it opens tab t:1 with its record, as bash's stub did, and takes a
// second, as bash's poll counts at least one; then it returns, fails or runs until its ctx ends.
func (f *fallbackFake) start(ctx context.Context, r start.Request) (string, int) {
	f.log(strings.Join([]string{"call: start_agent", r.Tab, r.Name, r.Cwd, r.Role, r.PromptFile, r.PaneName}, " "))
	fallbackMust(f.t, os.WriteFile(filepath.Join(f.root, "proj/.swarm/state", r.Tab), []byte("w:1 "+r.PaneName+"\n"), 0o644))
	f.mu.Lock()
	f.tabs = append(f.tabs, [2]string{"t:1", r.Tab})
	f.offset += time.Second
	f.mu.Unlock()
	f.stopIn("start_agent")
	switch f.in["start"] {
	case "fail":
		return "swarm: " + f.in["start_err"] + "\n", 1
	case "slow":
		<-ctx.Done()
		return "", -1
	}
	return "", 0
}

// wait is wait_conductor's stub: two findings and idle, busy with none, or a wait until its ctx ends.
func (f *fallbackFake) wait(ctx context.Context, name string, ms int, report string) waitagent.CommandResult {
	f.log("call: wait_conductor " + name + " " + strconv.Itoa(ms) + " " + report)
	f.stopIn("wait_conductor")
	switch f.in["wait"] {
	case "none":
		return waitagent.CommandResult{Out: "busy\n", Code: 1}
	case "slow":
		<-ctx.Done()
		return waitagent.CommandResult{Out: "busy\n", Code: 1}
	}
	findings := "- [P1] first — x.sh:3\n  why one\n- [P2] second — y.sh:9\n  why two\n"
	fallbackMust(f.t, os.WriteFile(report, []byte(findings), 0o644))
	return waitagent.CommandResult{Out: "idle\n"}
}

func (f *fallbackFake) TabList(workspace string) ([]byte, error) {
	f.log("call: herdr tab list --workspace " + workspace)
	f.mu.Lock()
	defer f.mu.Unlock()
	var tabs []string
	for _, t := range f.tabs {
		tabs = append(tabs, `{"tab_id":"`+t[0]+`","label":"`+t[1]+`"}`)
	}
	return []byte(`{"result":{"tabs":[` + strings.Join(tabs, ",") + "]}}\n"), nil
}

func (f *fallbackFake) tabClose(tab string) iface.HerdrCall {
	f.log("call: herdr tab close " + tab)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tabs = slices.DeleteFunc(f.tabs, func(t [2]string) bool { return t[0] == tab })
	return iface.HerdrCall{}
}

// fallbackTestRead is the testdata file name's text with <root> as root.
func fallbackTestRead(t *testing.T, name, root string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	fallbackMust(t, err)
	return strings.ReplaceAll(string(data), fallbackTestRoot, root)
}

// fallbackTestRules is the brief.Input over root's project and home.
func fallbackTestRules(root string) brief.Input {
	return brief.Input{Store: store.Files{}, Home: root + "/home", Project: root + "/proj", Board: root + "/proj/docs",
		ProjectBrief: root + "/proj/.claude/swarm/brief.md"}
}

// fallbackTestDeps is a case's fakes over root: the project's state folder, plugin's rules.md (none for
// the warn case), a findings folder made a file for the brief case, and another fallback's tab.
func fallbackTestDeps(t *testing.T, root string, in map[string]string) (*fallbackFake, FallbackDeps) {
	t.Helper()
	fallbackMust(t, os.MkdirAll(filepath.Join(root, "proj/.swarm/state"), 0o755))
	fallbackMust(t, os.MkdirAll(filepath.Join(root, "wt", in["dir"]), 0o755))
	fallbackMust(t, os.MkdirAll(filepath.Join(root, "home"), 0o755))
	if in["warn"] == "" {
		fallbackMust(t, os.WriteFile(filepath.Join(root, "home/rules.md"), []byte("# Rules\n"), 0o644))
	}
	if in["briefs"] == "file" {
		fallbackMust(t, os.MkdirAll(filepath.Join(root, "proj/.swarm/briefs"), 0o755))
		fallbackMust(t, os.WriteFile(filepath.Join(root, "proj/.swarm/briefs/fallback"), nil, 0o644))
	}
	f := &fallbackFake{t: t, root: root, in: in, tabs: [][2]string{{"t:2", "fallback-s10"}}, base: clock.Real(),
		entered: make(chan struct{})}
	return f, FallbackDeps{
		Store: store.Files{}, Rules: fallbackTestRules(root),
		Holder: func(name string) string { f.log("call: pane_name_of " + name); return in["holder"] },
		FreeName: func(name string) error {
			f.log("call: free_agent_name " + name)
			if in["free"] != "" {
				return errors.New(in["free"])
			}
			return nil
		},
		Start: f.start, Wait: f.wait,
		Close: FallbackCloseDeps{Store: store.Files{}, State: filepath.Join(root, "proj/.swarm/state"),
			Archive: func(name string) { f.log("call: archive_session " + name) }, Tabs: f, TabClose: f.tabClose},
		Now: f.now,
	}
}

// fallbackTestRun is the FallbackRun a case's inputs give.
func fallbackTestRun(t *testing.T, root string, in map[string]string) FallbackRun {
	t.Helper()
	num := func(key string) int {
		n, err := strconv.Atoi(in[key])
		fallbackMust(t, err)
		return n
	}
	return FallbackRun{Base: "main", Prompt: in["prompt"], Left: num("left"), Exit: num("exit"), Kind: in["kind"],
		Minutes: fallbackTestMinutes, Model: fallbackTestModel, MinSeconds: num("min"), HerdrEnv: in["herdr"],
		Story: in["story"], Cwd: filepath.Join(root, "wt", in["dir"]), Project: filepath.Join(root, "proj"), NameMax: 32}
}

// fallbackTestLines is a run's lines as the recordings give them: the calls, codex_end's fields,
// stderr, stdout and the exit.
func fallbackTestLines(calls []string, errs string, end FallbackEnd) []string {
	lines := slices.Clone(calls)
	if end.End != nil {
		lines = append(lines, "end: "+strings.Join(end.End, " "))
	}
	if end.Message != "" {
		errs += end.Message + "\n"
	}
	for _, s := range []struct{ prefix, text string }{{"err: ", errs}, {"out: ", end.Out}} {
		if s.text != "" {
			for _, l := range strings.Split(strings.TrimSuffix(s.text, "\n"), "\n") {
				lines = append(lines, s.prefix+l)
			}
		}
	}
	return append(lines, "exit: "+strconv.Itoa(end.Exit))
}

// fallbackTestCase runs one recorded case and gives its inputs, bash's lines and the Go's.
func fallbackTestCase(t *testing.T, name string) (in map[string]string, want, got []string) {
	t.Helper()
	root := t.TempDir()
	in = map[string]string{}
	for _, l := range strings.Split(strings.TrimSuffix(fallbackTestRead(t, filepath.Join(fallbackTestFlow, name+".txt"), root), "\n"), "\n") {
		if kv, ok := strings.CutPrefix(l, "in: "); ok {
			k, v, _ := strings.Cut(kv, "=")
			in[k] = v
			continue
		}
		want = append(want, fallbackTestBriefError.ReplaceAllString(l, "${1}<the error>)"))
	}
	f, d := fallbackTestDeps(t, root, in)
	var errs strings.Builder
	d.Err = &errs
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if in["stop"] != "" {
		go func() { <-f.entered; cancel() }()
	}
	end := Fallback(ctx, d, fallbackTestRun(t, root, in))
	f.mu.Lock()
	calls := slices.Clone(f.calls)
	f.mu.Unlock()
	for _, l := range fallbackTestLines(calls, errs.String(), end) {
		got = append(got, fallbackTestBriefError.ReplaceAllString(l, "${1}<the error>)"))
	}
	return in, want, got
}

// TestFallbackRecorded runs each recorded case over fakes that answer as bash's stubs did and wants
// bash's calls, in order, its event fields, its stderr and stdout and its exit: each skip (outside
// herdr, no time left, the cut name held by another full name, FreeName's refusal, a brief that cannot
// be written, a start that fails, a start past the deadline, no findings in time), a review (with
// codex's prompt, with no story and with a warning on the brief), a stop during the start and during
// the wait, and a holder of the fallback's own full name, which starts it. A fallback left open after
// a failed or late start, a stop or a wait, a tab closed by its label's prefix (the other fallback's
// fallback-s10), a count taken from elsewhere than the findings file or a skip line that drifts goes
// red.
func TestFallbackRecorded(t *testing.T) {
	for _, name := range fallbackTestCases {
		t.Run(name, func(t *testing.T) {
			_, want, got := fallbackTestCase(t, name)
			fallbackEqual(t, want, got)
		})
	}
}

// TestFallbackRecordingsHoldEachCase wants a recording for each case and a case for each recording.
func TestFallbackRecordingsHoldEachCase(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(fallbackTestFlow, "*.txt"))
	fallbackMust(t, err)
	var names []string
	for _, f := range files {
		names = append(names, strings.TrimSuffix(filepath.Base(f), ".txt"))
	}
	slices.Sort(names)
	cases := slices.Sorted(slices.Values(fallbackTestCases))
	fallbackEqual(t, cases, names)
}

// TestFallbackBriefErrorNamesTheFolder: the Go's line for a brief that cannot be written ends on the
// os's error for the folder it could not make, where bash's had mkdir's.
func TestFallbackBriefErrorNamesTheFolder(t *testing.T) {
	root := t.TempDir()
	in := map[string]string{"kind": "usage", "left": "60", "min": "1", "herdr": "1", "story": "s1", "dir": "s1", "exit": "1", "briefs": "file"}
	_, d := fallbackTestDeps(t, root, in)
	d.Err = &strings.Builder{}
	end := Fallback(context.Background(), d, fallbackTestRun(t, root, in))
	folder := filepath.Join(root, "proj/.swarm/briefs/fallback")
	fallbackEqual(t, "codex skipped: usage limit (fallback did not start: could not write its brief "+folder+"/s1.md: mkdir "+folder+": not a directory)", end.Message)
}

// TestFallbackCountsItsFindingsFile: a review's findings= counts the finding lines of the fallback's
// file, two or none, never those of codex's own output, which codex_keep_tail kept beside it with one.
func TestFallbackCountsItsFindingsFile(t *testing.T) {
	for _, c := range []struct{ findings, want string }{
		{"- [P1] first — x.sh:3\n  why\n- [P2] second — y.sh:9\n", "findings=2"},
		{"No findings.\n", "findings=0"},
	} {
		root := t.TempDir()
		in := map[string]string{"kind": "usage", "left": "60", "min": "1", "herdr": "1", "story": "s1", "dir": "s1", "exit": "1"}
		_, d := fallbackTestDeps(t, root, in)
		d.Err = &strings.Builder{}
		tail := filepath.Join(root, "proj/.swarm/codex/s1.tail")
		fallbackMust(t, os.MkdirAll(filepath.Dir(tail), 0o755))
		fallbackMust(t, os.WriteFile(tail, []byte("# codex exited 1\n- [P3] codex's own — z.sh:1\n"), 0o600))
		d.Wait = func(_ context.Context, _ string, _ int, report string) waitagent.CommandResult {
			fallbackMust(t, os.WriteFile(report, []byte(c.findings), 0o644))
			return waitagent.CommandResult{Out: "idle\n"}
		}
		end := Fallback(context.Background(), d, fallbackTestRun(t, root, in))
		fallbackEqual(t, []string{"codex=fallback", c.want}, end.End)
		fallbackEqual(t, "reviewed by fallback sonnet: codex usage limit\n"+c.findings, end.Out)
	}
}

// TestFallbackBriefRecorded wants bash's brief, byte for byte, for each cause with a story and
// without, over the same project: the cause, the read-only lines and guard_rule's cd sentence, codex's
// prompt or the diff line, the checklist with the story's and its epic's decisions or without, the
// rules and lesson lines, and how the findings are written. It wants no warning.
func TestFallbackBriefRecorded(t *testing.T) {
	for _, kind := range []string{AfterUsage, AfterRate, AfterUnreachable, FallbackTimeout} {
		for _, story := range []string{"s1", ""} {
			name := kind + "-story"
			if story == "" {
				name = kind + "-nostory"
			}
			t.Run(name, func(t *testing.T) {
				root := t.TempDir()
				fallbackTestBriefProject(t, root)
				id, prompt := "proj", ""
				if story != "" {
					id, prompt = story, fallbackTestRead(t, filepath.Join(fallbackTestProject, "prompt.txt"), root)
				}
				got, warn := Brief(FallbackBrief{Base: "main", Prompt: prompt, Out: root + "/proj/.swarm/reviews/fallback/" + id + ".md",
					Kind: kind, Minutes: fallbackTestMinutes, Story: story, Rules: fallbackTestRules(root)})
				fallbackEqual(t, fallbackTestRead(t, filepath.Join(fallbackTestBrief, name+".md"), root), got)
				fallbackEqual(t, "", warn)
			})
		}
	}
}

// TestFallbackBriefCdSentence: the brief's third line, where bash's recorded brief has it, is
// guard_rule's cd sentence, the one brief.GuardRule gives a builder, so the two never drift apart.
func TestFallbackBriefCdSentence(t *testing.T) {
	recorded := fallbackTestRead(t, filepath.Join(fallbackTestBrief, "usage-story.md"), "")
	got, _ := Brief(FallbackBrief{Base: "main", Out: "/f.md", Kind: AfterUsage, Rules: fallbackTestRules(t.TempDir())})
	for _, text := range []string{recorded, got} {
		lines := strings.SplitN(text, "\n", 4)
		if len(lines) != 4 {
			t.Fatalf("a brief of %d lines: %q", len(lines), text)
		}
		fallbackEqual(t, fallbackCdRule, lines[2])
	}
	if g := brief.GuardRule("x"); !strings.Contains(g, " "+fallbackCdRule+" ") {
		t.Errorf("guard_rule's cd sentence is not the brief's %q: %q", fallbackCdRule, g)
	}
}

// fallbackTestBriefProject lays out the recordings' project under root: the plugin's rules.md in
// home, and the project brief, AGENTS.md, the story and its epic in proj.
func fallbackTestBriefProject(t *testing.T, root string) {
	t.Helper()
	for src, dst := range map[string]string{"rules.md": "home/rules.md", "brief.md": "proj/.claude/swarm/brief.md",
		"agents.md": "proj/AGENTS.md", "s1.md": "proj/docs/stories/s1.md", "e1.md": "proj/docs/epics/e1.md"} {
		data, err := os.ReadFile(filepath.Join(fallbackTestProject, src))
		fallbackMust(t, err)
		fallbackMust(t, os.MkdirAll(filepath.Dir(filepath.Join(root, dst)), 0o755))
		fallbackMust(t, os.WriteFile(filepath.Join(root, dst), data, 0o644))
	}
}

// TestFallbackCloseExactLabel: Close archives the session and closes only the tabs labelled with the
// fallback's full name, never another's whose label it starts, then removes the record; with no
// record it archives alone.
func TestFallbackCloseExactLabel(t *testing.T) {
	root := t.TempDir()
	f := &fallbackFake{t: t, tabs: [][2]string{{"t:1", "fallback-s1"}, {"t:2", "fallback-s10"}, {"t:3", "fallback-s1"}}}
	d := FallbackCloseDeps{Store: store.Files{}, State: root, Archive: func(name string) { f.log("call: archive_session " + name) },
		Tabs: f, TabClose: f.tabClose}
	fallbackMust(t, os.WriteFile(filepath.Join(root, "fallback-s1"), []byte("w:5 fallback-s1\n"), 0o644))
	Close(d, "fallback-s1")
	fallbackEqual(t, []string{"call: archive_session fallback-s1", "call: herdr tab list --workspace w",
		"call: herdr tab close t:1", "call: herdr tab close t:3"}, f.calls)
	fallbackEqual(t, [][2]string{{"t:2", "fallback-s10"}}, f.tabs)
	if _, err := os.Stat(filepath.Join(root, "fallback-s1")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the tab record is still there: %v", err)
	}
	f.calls = nil
	Close(d, "fallback-s2")
	fallbackEqual(t, []string{"call: archive_session fallback-s2"}, f.calls)
}

// fallbackMust stops the test on a setup step that failed.
func fallbackMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// fallbackEqual fails when got is not want, printing a line apiece for a list of lines.
func fallbackEqual(t *testing.T, want, got any) {
	t.Helper()
	if reflect.DeepEqual(got, want) {
		return
	}
	if g, ok := got.([]string); ok {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(g, "\n"), strings.Join(want.([]string), "\n"))
		return
	}
	t.Errorf("got %q, want %q", got, want)
}
