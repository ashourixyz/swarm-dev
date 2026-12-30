package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

// flowEnv is a context's environment, with rows, deps and stories that exercise how the Python runner
// read them: a CRLF and a U+2028 line break, a row with too few columns, a header that repeats a
// column, a slug named twice, a U+001F between two deps (space to str.split, no line break to
// splitlines), a blank line and a story line with too few fields.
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

// sectionTestFlow runs flow's sections given, or with none each that has a marker under home, over
// flowArgs(epic), as internal/flow's Report does: with env in this process's environment, gh and git from
// PATH and the real store. It gives the exit, stdout and stderr.
func sectionTestFlow(t *testing.T, env []string, home, epic string, given ...string) (int, string, string) {
	t.Helper()
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	names, err := sections.FlowNames(store.Files{}, home, given)
	if err != nil {
		t.Fatal(err)
	}
	var out, errs strings.Builder
	code := sections.RunFlow(names, sections.Input{Args: flowArgs(epic), Getenv: os.Getenv,
		Stdout: &out, Stderr: &errs, Host: gh.Host{}, Store: store.Files{}, Repo: git.Repo{}})
	return code, out.String(), errs.String()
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

// If ReadFlow stops reading SWARM_ROWS, SWARM_DEPS or SWARM_STORIES as the Python runner read them
// (a CRLF or a U+2028 line break, a row with too few columns, a repeated column, a slug named twice, a
// U+001F between two deps, a blank line, a story line with too few fields), or RunFlow stops handing
// a section the context arguments or its environment, the fixture prints another
// context and this goes red. The context is written out here, so a change in how ReadFlow reads it
// goes red even when the fixture changes alike.
func TestFlowSectionReadsItsContext(t *testing.T) {
	code, out, stderr := sectionTestFlow(t, flowEnv, t.TempDir(), "e1", sectionFixtureName)
	want := "## fixture\n" +
		"since = 2026-10-01\nuntil = 9999-12-30\nepic = e1\nagents = /l/agents.tsv\nevents = /l/events.tsv\n" +
		"findings = /l/findings.tsv\nfeatures = /p/docs/features.tsv\nroles = builder\nprojects = /c/projects\n" +
		"archive = /s/sessions\nlead = \nown = /c/projects/-p\n" +
		"rows = 3\nrow = slug=A\tpr=1\nrow = slug=B\tpr=2\nrow = slug=C\tpr=3\n" +
		"dep s1 = z w\ndep s2 = \ndep  = \ndep s3 = q\n" +
		"story s1 = 50\tc\nstory s2 = \t\n"
	if code != 0 || out != want || stderr != "" {
		t.Errorf("exit %d, stdout:\n%s\nstderr:\n%s\nwant exit 0, nothing on stderr, and stdout:\n%s", code, out, stderr, want)
	}
}

// inputName is the name of inputSection, a test-only retro section.
const inputName = "input-files"

// inputGitBound bounds inputSection's git call.
const inputGitBound = 30 * time.Second

func init() {
	sections.Register(sections.RetroRunner, inputName, sections.Section{Fixture: true, Run: inputSection})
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

// sectionTestRetro runs retro's sections (retroCmdSections) over args, filled up to the eight context
// arguments, with a plugin root whose one marker is name's, and gives its exit, stdout and stderr.
func sectionTestRetro(t *testing.T, name string, args ...string) (int, string, string) {
	t.Helper()
	home := t.TempDir()
	marker := filepath.Join(home, "bin", "sections", sections.RetroRunner, name)
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	args = append(args, make([]string, 8-len(args))...)
	got := runFunc(t, []string{"SWARMDEV_HOME=" + home}, "", func(c *call) int { return retroCmdSections(c, args, c.stdout) })
	return got.code, got.stdout, got.stderr
}

// If retroCmdSections stops handing a section the call's store or git through Input, the section cannot
// read its file or run git, and this goes red.
func TestSectionGetsStoreAndRepo(t *testing.T) {
	dir, head := droppedTestRepo(t)
	file := filepath.Join(t.TempDir(), "note")
	if err := os.WriteFile(file, []byte("read through the store\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := sectionTestRetro(t, inputName, file, dir)
	want := "## " + inputName + "\nfile = read through the store\nhead = " + head + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, nothing", inputName, code, stdout, stderr, want)
	}
}

// inputGHName is a test-only retro section that runs gh once through Input's code host.
const inputGHName = "input-gh"

// inputGHAnswer is what the stub gh answers.
const inputGHAnswer = "answered by the stub gh"

func init() {
	sections.Register(sections.RetroRunner, inputGHName, sections.Section{Fixture: true, Run: inputGHSection})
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

// If retroCmdSections stops handing a section gh as its code host, the section cannot run gh, and this goes
// red.
func TestSectionGetsCodeHost(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\n[ \"$*\" = \"api probe\" ] || { echo \"stub gh: unexpected call $*\" >&2; exit 1; }\necho '" + inputGHAnswer + "'\n"
	writeExecutable(t, filepath.Join(dir, "gh"), stub)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	code, stdout, stderr := sectionTestRetro(t, inputGHName)
	want := "## " + inputGHName + "\ngh = " + inputGHAnswer + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, nothing", inputGHName, code, stdout, stderr, want)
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
// next, as internal/flow's Context sets it.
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
// empty file, as flow makes it, and the file the stub logs its calls to.
func ghLimitEnv(t *testing.T) ([]string, string) {
	t.Helper()
	dir := t.TempDir()
	writeExecutable(t, filepath.Join(dir, "gh"), flowGhStub)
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
// calls gh again and this goes red. RunFlow runs two sections that each build their
// own report.GH, in the order given: the fixture (epic gh) and then the probe, and the probe and then
// the fixture. Each time the first spends the limit, and the second makes no call.
func TestFlowGHLimit(t *testing.T) {
	type side struct{ name, call string }
	fixture, probe := side{sectionFixtureName, sectionFixtureCall}, side{sectionGHProbeName, sectionGHProbeCall}
	for _, order := range [][2]side{{fixture, probe}, {probe, fixture}} {
		first, second := order[0], order[1]
		t.Run(first.name+" then "+second.name, func(t *testing.T) {
			env, calls := ghLimitEnv(t)
			code, out, stderr := sectionTestFlow(t, env, t.TempDir(), "gh", first.name, second.name)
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
