package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

// sectionsDir is bin/sections/ from this package's directory, where go test runs.
const sectionsDir = "../../bin/sections"

// flowReport is the real flow runner, which the tests copy into a tree of their own.
const flowReport = "../../bin/lib/flow_report.py"

// ctxSection is a .py section that prints its context as the fixture section does, line for line.
const ctxSection = `import sys
for k in "since until epic agents events findings features roles projects archive lead own".split():
    print(f"{k} = {globals()[k]}")
print(f"rows = {len(rows)}")
for r in rows:
    print("row = " + "\t".join(f"{k}={v}" for k, v in r.items()))
for s, d in deps.items():
    print(f"dep {s} = {' '.join(d)}")
for s, (e, t) in stories.items():
    print(f"story {s} = {e}\t{t}")
`

// flowTree builds a plugin tree under a temp dir: the real flow_report.py, the .py sections pys (name
// to source) and an empty marker bin/sections/flow/<name> for each of markers. It returns the
// runner's path.
func flowTree(t *testing.T, pys map[string]string, markers ...string) string {
	t.Helper()
	root := t.TempDir()
	lib := filepath.Join(root, "bin", "lib")
	flow := filepath.Join(root, "bin", "sections", "flow")
	for _, d := range []string{lib, flow} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	src, err := os.ReadFile(flowReport)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{filepath.Join(lib, "flow_report.py"): string(src)}
	for name, body := range pys {
		files[filepath.Join(lib, "flow_"+name+".py")] = body
	}
	for _, m := range markers {
		files[filepath.Join(flow, m)] = ""
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(lib, "flow_report.py")
}

// flowEnv is a context's environment, with rows, deps and stories that exercise how Python reads
// them: a CRLF and a U+2028 line break, a row with too few columns, a header that repeats a column, a
// slug named twice, a U+001F between two deps (space to str.split, no line break to splitlines), a
// blank line and a story line with too few fields.
var flowEnv = []string{
	"SWARM_ROWS=slug\tpr\tslug\r\na\t1\tA\nshort\n b\t2\tB\u2028c\t3\tC\n",
	"SWARM_DEPS=s1\tx y\ns2\ns1\tz\x1fw\n\ns3\t  q  ",
	"SWARM_STORIES=s1\t40\tbin/a.sh, docs/b.md\ns2\t\t\nbad\t1\ns1\t50\tc\n",
}

// flowArgs are the twelve context arguments, with epic as given.
func flowArgs(epic string) []string {
	return []string{"2026-10-01", "9999-12-30", epic, "/l/agents.tsv", "/l/events.tsv", "/l/findings.tsv",
		"/p/docs/features.tsv", "builder", "/c/projects", "/s/sessions", "", "/c/projects/-p"}
}

// runFlow runs the runner at report with args and env, and this test binary as SWARM_SECTION_BIN,
// and returns its exit code and output.
func runFlow(t *testing.T, report string, env []string, args ...string) (int, string, string) {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 on PATH, so flow_report.py cannot run")
	}
	cmd := exec.Command(py, append([]string{report}, args...)...)
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARM") })
	cmd.Env = append(append(base, runMainEnv+"=1", "SWARM_SECTION_BIN="+os.Args[0]), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0, stdout.String(), stderr.String()
	case errors.As(err, &exitErr):
		return exitErr.ExitCode(), stdout.String(), stderr.String()
	}
	t.Fatalf("running %s: %v", report, err)
	return 0, "", ""
}

// blocks splits a runner's output into its sections: the names in order, and each one's lines.
func blocks(out string) ([]string, map[string]string) {
	var names []string
	body := map[string]string{}
	for _, b := range strings.Split(strings.TrimSuffix(out, "\n"), "\n\n") {
		head, rest, _ := strings.Cut(b, "\n")
		name := strings.TrimPrefix(head, "## ")
		names = append(names, name)
		body[name] = rest
	}
	return names, body
}

// If flow_report.py stops running a section that has a marker and no .py file, runs it out of name
// order, hands it another context than a .py section gets, or reads SWARM_ROWS, SWARM_DEPS or
// SWARM_STORIES unlike flow.go does, this goes red.
func TestFlowRunsAGoSectionAsAPySection(t *testing.T) {
	report := flowTree(t, map[string]string{"aa_context": ctxSection, "zz_last": `print("last ran")` + "\n"}, "fixture")
	code, out, stderr := runFlow(t, report, flowEnv, flowArgs("e1")...)
	if code != 0 {
		t.Fatalf("flow_report.py: exit %d, want 0; stdout:\n%s\nstderr:\n%s", code, out, stderr)
	}
	names, body := blocks(out)
	if want := []string{"aa_context", "fixture", "zz_last"}; !slices.Equal(names, want) {
		t.Errorf("sections %q, want %q, in name order; output:\n%s", names, want, out)
	}
	if body["fixture"] != body["aa_context"] {
		t.Errorf("the Go section's context differs from the .py section's:\nGo:\n%s\n.py:\n%s", body["fixture"], body["aa_context"])
	}
	// Written out here, so a change in how either side reads the context goes red even when both
	// change alike.
	wantTail := "rows = 3\nrow = slug=A\tpr=1\nrow = slug=B\tpr=2\nrow = slug=C\tpr=3\n" +
		"dep s1 = z w\ndep s2 = \ndep  = \ndep s3 = q\n" +
		"story s1 = 50\tc\nstory s2 = \t"
	if !strings.HasSuffix(body["fixture"], wantTail) {
		t.Errorf("the Go section's context ends:\n%s\nwant it to end:\n%s", body["fixture"], wantTail)
	}
	if body["zz_last"] != "last ran" {
		t.Errorf("the section after the Go one printed %q, want %q", body["zz_last"], "last ran")
	}
}

// If a Go section's failing exit stops showing as its error, stops failing the run, or stops the
// sections after it, this goes red.
func TestFlowGoSectionExitIsItsError(t *testing.T) {
	report := flowTree(t, map[string]string{"aa_context": ctxSection, "zz_last": `print("last ran")` + "\n"}, "fixture")
	code, out, _ := runFlow(t, report, flowEnv, flowArgs("exit-3")...)
	_, body := blocks(out)
	if code != 1 || !strings.HasSuffix(body["fixture"], "\nerror: fixture: exit 3") || body["zz_last"] != "last ran" {
		t.Errorf("epic exit-3: exit %d, fixture's block:\n%s\nzz_last's %q; want exit 1, the block to end in "+
			"error: fixture: exit 3, and last ran", code, body["fixture"], body["zz_last"])
	}
}

// If SWARM_SECTION_BIN's ! line stops being the Go section's error, or a missing binary stops the .py
// sections, this goes red.
func TestFlowGoSectionWithNoBinary(t *testing.T) {
	report := flowTree(t, map[string]string{"zz_last": `print("last ran")` + "\n"}, "fixture")
	code, out, _ := runFlow(t, report, []string{"SWARM_SECTION_BIN=!binary: no swarm binary here"}, flowArgs("e1")...)
	want := "## fixture\nerror: fixture: binary: no swarm binary here\n\n## zz_last\nlast ran\n"
	if code != 1 || out != want {
		t.Errorf("no binary: exit %d, output:\n%s\nwant exit 1 and:\n%s", code, out, want)
	}
}

// If a name that is both a .py section and a marker runs either of them, or the run passes, this goes
// red.
func TestFlowFailsANameThatIsBoth(t *testing.T) {
	report := flowTree(t, map[string]string{"fixture": `print("py ran")` + "\n", "zz_last": `print("last ran")` + "\n"}, "fixture")
	code, out, stderr := runFlow(t, report, nil, flowArgs("e1")...)
	want := "flow: fixture: both bin/lib/flow_<name>.py and a Go section's marker bin/sections/flow/<name>; a section is one or the other\n"
	if code != 1 || out != "" || stderr != want {
		t.Errorf("a name both ways: exit %d, stdout %q, stderr %q; want 1, nothing, %q", code, out, stderr, want)
	}
}

// If _section runs anything for a runner or name with no section, or for too few arguments, this goes
// red.
func TestSectionEntryRefusesAnUnknownSection(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"_section", "flow"}, "swarm: _section takes <runner> <name> [args...]\n"},
		{[]string{"_section", "flow", "nope"}, "swarm: _section: the runner 'flow' has no section 'nope'\n"},
		{[]string{"_section", "retro", "nope"}, "swarm: _section: the runner 'retro' has no section 'nope'\n"},
		{[]string{"_section", "none", "fixture"}, "swarm: _section: the runner 'none' has no section 'fixture'\n"},
	}
	for _, tc := range cases {
		code, stdout, stderr := runMain(t, nil, "", tc.args...)
		if code != 2 || stdout != "" || stderr != tc.want {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want 2, nothing, %q", tc.args, code, stdout, stderr, tc.want)
		}
	}
}

// inputRunner and inputName are the runner and name of inputSection, a test-only section.
const (
	inputRunner = "input-test"
	inputName   = "files"
)

// inputGitBound bounds inputSection's git call.
const inputGitBound = 30 * time.Second

func init() {
	sections.Register(inputRunner, inputName, sections.Section{Fixture: true, Run: inputSection})
}

// inputSection takes a file and a repository folder. It prints the file's text through in.Store and
// the repository's HEAD through in.Repo, after "file = " and "head = ". A nil Store or Repo panics.
func inputSection(in sections.Input) int {
	text, err := in.Store.ReadFile(in.Args[0])
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, "read:", err)
		return 1
	}
	got, err := in.Repo.Run(iface.GitCall{Dir: in.Args[1], Bound: inputGitBound, Args: []string{"rev-parse", "HEAD"}})
	if err != nil || got.Code != 0 || got.TimedOut {
		_, _ = fmt.Fprintln(in.Stderr, "git:", err, got.Code, got.Stderr)
		return 1
	}
	_, _ = fmt.Fprintf(in.Stdout, "file = %shead = %s", text, got.Stdout)
	return 0
}

// If runSection stops handing a section the call's store or git through Input, the section cannot
// read its file or run git, and this goes red.
func TestSectionEntryHandsStoreAndRepo(t *testing.T) {
	dir, head := droppedTestRepo(t)
	file := filepath.Join(t.TempDir(), "note")
	if err := os.WriteFile(file, []byte("read through the store\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runMain(t, nil, "", "_section", inputRunner, inputName, file, dir)
	want := "file = read through the store\nhead = " + head + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("_section %s %s: code %d, stdout %q, stderr %q; want 0, %q, nothing", inputRunner, inputName, code, stdout, stderr, want)
	}
}

// inputGHName is a test-only section of inputRunner that runs gh once through Input's code host.
const inputGHName = "gh"

// inputGHAnswer is what the stub gh answers.
const inputGHAnswer = "answered by the stub gh"

func init() {
	sections.Register(inputRunner, inputGHName, sections.Section{Fixture: true, Run: inputGHSection})
}

// inputGHSection runs gh api probe through in.Host, bound as report.GH bounds a call, and prints
// "gh = <its answer>", or "gh error = <why>" and exits 1. A nil Host panics.
func inputGHSection(in sections.Input) int {
	g := &report.GH{Host: in.Host}
	v, ok := g.Call(report.GHSeconds, report.Text, "api", "probe").(string)
	if !ok {
		_, _ = fmt.Fprintln(in.Stdout, "gh error = "+g.Error)
		return 1
	}
	_, _ = fmt.Fprint(in.Stdout, "gh = "+v)
	return 0
}

// If runSection stops handing a section gh as its code host, the section cannot run gh, and this goes
// red.
func TestSectionEntryHandsCodeHost(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\n[ \"$*\" = \"api probe\" ] || { echo \"stub gh: unexpected call $*\" >&2; exit 1; }\necho '" + inputGHAnswer + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH")}
	code, stdout, stderr := runMain(t, env, "", "_section", inputRunner, inputGHName)
	want := "gh = " + inputGHAnswer + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("_section %s %s: code %d, stdout %q, stderr %q; want 0, %q, nothing", inputRunner, inputGHName, code, stdout, stderr, want)
	}
}

// sectionMarkerMismatch lists each section of table, fixtures aside, with no marker
// <dir>/<runner>/<name>, and each marker under dir with no section. A missing dir has no markers.
func sectionMarkerMismatch(table map[string]map[string]sections.Section, dir string) ([]string, error) {
	markers := map[string]map[string]bool{}
	runners, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, r := range runners {
		names, err := os.ReadDir(filepath.Join(dir, r.Name()))
		if err != nil {
			return nil, err
		}
		markers[r.Name()] = map[string]bool{}
		for _, n := range names {
			markers[r.Name()][n.Name()] = true
		}
	}
	var bad []string
	for runner, secs := range table {
		for name, s := range secs {
			if !s.Fixture && !markers[runner][name] {
				bad = append(bad, "the section "+runner+" "+name+" has no marker "+filepath.Join(dir, runner, name))
			}
		}
	}
	for runner, names := range markers {
		for name := range names {
			if _, ok := table[runner][name]; !ok {
				bad = append(bad, "the marker "+filepath.Join(dir, runner, name)+" names no section")
			}
		}
	}
	slices.Sort(bad)
	return bad, nil
}

// If the Go sections and bin/sections/ name different sections, a runner skips a Go section or runs
// one the binary lacks: this goes red.
func TestSectionsMatchMarkers(t *testing.T) {
	table := map[string]map[string]sections.Section{}
	for _, r := range sections.Runners() {
		table[r] = sections.Of(r)
	}
	bad, err := sectionMarkerMismatch(table, sectionsDir)
	if err != nil || len(bad) != 0 {
		t.Errorf("the sections and %s differ (%v):\n%s", sectionsDir, err, strings.Join(bad, "\n"))
	}
}

// If the check stops catching a section with no marker or a marker with no section, or counts a
// fixture or a missing directory against the sections, this goes red.
func TestSectionMarkerCheckCatchesEachSide(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "flow"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "flow", "marked"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	noop := func(sections.Input) int { return 0 }
	sec, fix := sections.Section{Run: noop}, sections.Section{Fixture: true, Run: noop}
	cases := []struct {
		name  string
		table map[string]map[string]sections.Section
		dir   string
		want  []string
	}{
		{"matched", map[string]map[string]sections.Section{"flow": {"marked": sec, "fix": fix}}, dir, nil},
		{"section with no marker", map[string]map[string]sections.Section{"flow": {"marked": sec, "new": sec}}, dir,
			[]string{"the section flow new has no marker " + filepath.Join(dir, "flow", "new")}},
		{"marker with no section", map[string]map[string]sections.Section{}, dir,
			[]string{"the marker " + filepath.Join(dir, "flow", "marked") + " names no section"}},
		{"missing dir", map[string]map[string]sections.Section{"flow": {"fix": fix}}, filepath.Join(dir, "none"), nil},
	}
	for _, tc := range cases {
		bad, err := sectionMarkerMismatch(tc.table, tc.dir)
		if err != nil || !slices.Equal(bad, tc.want) {
			t.Errorf("%s: sectionMarkerMismatch = %q (%v), want %q", tc.name, bad, err, tc.want)
		}
	}
}

// flowSpent is the line the flow GH stub writes on every call: the hourly limit, spent.
const flowSpent = "gh: API rate limit exceeded for user ID 1. If you reach out, include the ID."

// flowGhStub logs each call's arguments, each in brackets, as one line of $GH_CALLS, then answers
// flowSpent.
const flowGhStub = `#!/bin/sh
for a in "$@"; do printf '[%s]' "$a"; done >> "$GH_CALLS"
echo >> "$GH_CALLS"
echo '` + flowSpent + `' >&2
exit 1
`

// sectionGHStateEnv names the file that hands gh's spent hourly limit from one flow section to the
// next, as flow_sections sets it.
const sectionGHStateEnv = "SWARM_GH_STATE"

// sectionGHProbeName is a test-only flow section that calls gh once, as gh api sectionGHProbeCall,
// through Input's code host and a report.GH of its own with sectionGHStateEnv's file, as the fixture
// section does with epic gh. It prints one line: "gh = <the answer>", or "gh error = <GH's Error>".
const sectionGHProbeName = "section-gh-probe"

// sectionGHProbeCall is the probe's one gh call after api, so the stub's log tells it from the
// fixture's api rate_limit.
const sectionGHProbeCall = "from-probe"

// sectionFixtureName and sectionFixtureCall are the fixture section's name and its one gh call after
// api, made when its epic is gh.
const (
	sectionFixtureName = "fixture"
	sectionFixtureCall = "rate_limit"
)

func init() {
	sections.Register(sections.FlowRunner, sectionGHProbeName, sections.Section{Fixture: true, Run: sectionGHProbe})
}

func sectionGHProbe(in sections.Input) int {
	g := &report.GH{Host: in.Host, Store: in.Store, State: in.Getenv(sectionGHStateEnv)}
	if v, ok := g.Call(report.GHSeconds, report.Text, "api", sectionGHProbeCall).(string); ok {
		_, _ = fmt.Fprintln(in.Stdout, "gh = "+strings.TrimSuffix(v, "\n"))
		return 0
	}
	_, _ = fmt.Fprintln(in.Stdout, "gh error = "+g.Error)
	return 0
}

// ghLimitEnv is the environment of a flow run whose gh is flowGhStub and whose SWARM_GH_STATE is an
// empty file, as flow_sections makes it, and the file the stub logs its calls to.
func ghLimitEnv(t *testing.T) ([]string, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(flowGhStub), 0o755); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "state")
	if err := os.WriteFile(state, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(dir, "calls")
	return []string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"), "GH_CALLS=" + calls,
		sectionGHStateEnv + "=" + state}, calls
}

// ghCalls is the calls the stub logged.
func ghCalls(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

// sectionLastLine is the last line of a section's block.
func sectionLastLine(block string) string {
	return block[strings.LastIndex(block, "\n")+1:]
}

// If a section stops taking the limit an earlier section spent from SWARM_GH_STATE, the later section
// calls gh again and this goes red. The _flow-sections entry runs two sections that each build their
// own report.GH, in the order given: the fixture (epic gh) and then the probe, and the probe and then
// the fixture. Each time the first spends the limit, and the second makes no call.
func TestFlowGHLimit(t *testing.T) {
	type side struct{ name, call string }
	fixture, probe := side{sectionFixtureName, sectionFixtureCall}, side{sectionGHProbeName, sectionGHProbeCall}
	for _, order := range [][2]side{{fixture, probe}, {probe, fixture}} {
		first, second := order[0], order[1]
		t.Run(first.name+" then "+second.name, func(t *testing.T) {
			env, calls := ghLimitEnv(t)
			env = append(env, "SWARMDEV_HOME="+t.TempDir(), "SWARMDEV_PROJECT=/p")
			args := append(append([]string{"_flow-sections"}, flowArgs("gh")...), first.name, second.name)
			code, out, stderr := runMain(t, env, "", args...)
			names, body := blocks(out)
			spent := "gh error = gh api " + first.call + ": " + flowSpent
			notTried := "gh error = gh api " + second.call + ": not tried: " + flowSpent
			if code != 0 || !slices.Equal(names, []string{first.name, second.name}) ||
				sectionLastLine(body[first.name]) != spent || sectionLastLine(body[second.name]) != notTried {
				t.Errorf("exit %d, stdout:\n%s\nstderr:\n%s\nwant exit 0, %s's block to end %q and %s's %q",
					code, out, stderr, first.name, spent, second.name, notTried)
			}
			if got, want := ghCalls(t, calls), "[api]["+first.call+"]\n"; got != want {
				t.Errorf("the stub logged\n%s\nwant only %s's %s", got, first.name, want)
			}
		})
	}
}
