package main

// These tests run bin/swarm.sh's _next-reads arm on fixture projects, with herdr and gh stubs on PATH,
// through each Go func, and check the answers against what the bash functions print for each fixture.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// nextArmsTimeout bounds each bash run: the first one may build the checkout's binary.
const nextArmsTimeout = 5 * time.Minute

// nextArmsGhSleep is how long the gh stub sleeps when told to: well past any deadline the tests set.
const nextArmsGhSleep = 30

// nextArmsHerdr is the herdr stub: it logs each call to herdr.log, answers `agent list` from
// agents.json and `agent read <pane>` from pane-<pane>.txt, and fails every other call.
const nextArmsHerdr = `#!/bin/sh
echo "$*" >> "$NEXT_ARMS_ROOT/herdr.log"
case "$1 $2" in
  "agent list") cat "$NEXT_ARMS_ROOT/agents.json" ;;
  "agent read") cat "$NEXT_ARMS_ROOT/pane-$3.txt" 2>/dev/null ;;
  *) exit 1 ;;
esac
`

// nextArmsGh is the gh stub: every repo is o/svc, its open story PRs are the rows in pr-rows, and each
// head's checks all passed in 2020, with no commit status. While gh.sleep exists it sleeps first.
const nextArmsGh = `#!/bin/sh
[ ! -e "$NEXT_ARMS_ROOT/gh.sleep" ] || sleep "$NEXT_ARMS_GH_SLEEP"
case "$*" in
  "repo view"*) echo o/svc ;;
  "pr list"*) cat "$NEXT_ARMS_ROOT/pr-rows" ;;
  *check-runs*) echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","completed_at":"2020-01-01T00:00:00Z","html_url":"u"}]}' ;;
  *status*) echo '{"total_count":0,"statuses":[]}' ;;
  *) exit 1 ;;
esac
`

// nextArmsFx is one fixture: a root holding the stubs, and a project in it.
type nextArmsFx struct {
	root, proj, swarm string
}

// nextArmsSetup makes a root with the stubs and an empty project in it, a git repo whose origin is
// o/svc, and returns them.
func nextArmsSetup(t *testing.T) nextArmsFx {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fx := nextArmsFx{root: root, proj: root + "/proj", swarm: filepath.Join(checkout, "bin", "swarm.sh")}
	for _, d := range []string{"bin", "proj/.claude/swarm", "proj/docs/stories", "proj/docs/epics", "proj/docs/hld", "proj/.swarm/state", "proj/.swarm/briefs"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	nextArmsWrite(t, root+"/bin/herdr", nextArmsHerdr)
	nextArmsWrite(t, root+"/bin/gh", nextArmsGh)
	for _, f := range []string{root + "/bin/herdr", root + "/bin/gh"} {
		if err := os.Chmod(f, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	nextArmsWrite(t, fx.proj+"/.claude/swarm/config", "")
	nextArmsWrite(t, root+"/pr-rows", "")
	nextArmsWrite(t, root+"/agents.json", `{"result":{"agents":[]}}`)
	nextArmsRun(t, fx, "git", "init", "-q")
	nextArmsRun(t, fx, "git", "remote", "add", "origin", "https://github.com/o/svc")
	return fx
}

// nextArmsWrite writes body to path, failing the test on an error.
func nextArmsWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nextArmsEnv is the test's environment without the pane's SWARM_, SWARMDEV_ and HERDR_ settings, so
// bash reaches only the fixture, but with SWARMDEV_BIN and SWARM_FORBID_PROJECT as make test sets
// them; then the stubs first on PATH, the fixture project, the report cache off, and extra.
func nextArmsEnv(fx nextArmsFx, extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		keep := name == "SWARMDEV_BIN" || name == "SWARM_FORBID_PROJECT"
		drop := strings.HasPrefix(name, "SWARM_") || strings.HasPrefix(name, "SWARMDEV_") || strings.HasPrefix(name, "HERDR_") || name == "PATH"
		if keep || !drop {
			env = append(env, kv)
		}
	}
	env = append(env, "PATH="+fx.root+"/bin:"+os.Getenv("PATH"), "NEXT_ARMS_ROOT="+fx.root, "NEXT_ARMS_GH_SLEEP="+strconv.Itoa(nextArmsGhSleep),
		"SWARM_PROJECT="+fx.proj, "SWARM_REPORT_CACHE_SECONDS=0", "CLAUDE_CONFIG_DIR="+fx.root+"/claude")
	return append(env, extra...)
}

// nextArmsRun runs a program in the project and returns its stdout, failing the test on an error.
func nextArmsRun(t *testing.T, fx nextArmsFx, prog string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), nextArmsTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Dir, cmd.Env = fx.proj, nextArmsEnv(fx)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %q: %v", prog, args, err)
	}
	return string(out)
}

// nextArmsRunner is the runner the Go funcs take: bash bin/swarm.sh _next-reads in the project under
// nextArmsEnv with extra, its stderr logged.
func nextArmsRunnerFor(t *testing.T, fx nextArmsFx, extra ...string) nextArmsRunner {
	return func(stdout io.Writer, args ...string) int {
		ctx, cancel := context.WithTimeout(context.Background(), nextArmsTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", append([]string{fx.swarm, "_next-reads"}, args...)...)
		var errb bytes.Buffer
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = fx.proj, nextArmsEnv(fx, extra...), stdout, &errb
		err := cmd.Run()
		if errb.Len() > 0 {
			t.Logf("_next-reads %q stderr:\n%s", args, errb.String())
		}
		var exitErr *exec.ExitError
		switch {
		case err == nil:
			return 0
		case errors.As(err, &exitErr):
			return exitErr.ExitCode()
		}
		t.Fatalf("_next-reads %q: %v", args, err)
		return 1
	}
}

// nextArmsAgentsFile writes herdr's agent list for the arm, one agent a `name status pane` triple, and
// returns the env setting that names it.
func nextArmsAgentsFile(t *testing.T, fx nextArmsFx, agents ...[3]string) string {
	t.Helper()
	var js []string
	for _, a := range agents {
		js = append(js, `{"name":"`+a[0]+`","agent_status":"`+a[1]+`","pane_id":"`+a[2]+`"}`)
	}
	f := fx.root + "/held-agents.json"
	nextArmsWrite(t, f, `{"result":{"agents":[`+strings.Join(js, ",")+`]}}`)
	return nextArmsAgentsEnv + "=" + f
}

// nextArmsEvent appends one events.tsv line, as swarm.sh writes it.
func nextArmsEvent(t *testing.T, fx nextArmsFx, cmd, target, outcome string) {
	t.Helper()
	f, err := os.OpenFile(fx.proj+"/.swarm/events.tsv", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString("2026-12-01T09:00:00Z\t" + cmd + "\t" + target + "\t-\t" + outcome + "\n"); err != nil {
		t.Fatal(err)
	}
}

// nextArmsHerdrCalls are the herdr stub's calls so far, one a line.
func nextArmsHerdrCalls(t *testing.T, fx nextArmsFx) []string {
	t.Helper()
	b, err := os.ReadFile(fx.root + "/herdr.log")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// If step loses main_red's line, its fields or ci_data's cleaning, keeps a red a main-green cleared,
// drops a no-agent: line or reads one where an agent works, or drops no_agent_lines' exit (2 when
// herdr's list failed), this goes red.
func TestNextArmsStep(t *testing.T) {
	fx := nextArmsSetup(t)
	sha := "abc1234def5678abc1234def5678abc1234def56"
	nextArmsEvent(t, fx, "main-red", sha, "o/svc main test (failure)\a https://ci/1")
	nextArmsWrite(t, fx.proj+"/docs/stories/fix-main-abc1234.md", "---\nstatus: ready\nkind: code\n---\n")
	// A ready story whose builder was closed, with its worktree and builder on record.
	slug := "nextarms-gone"
	nextArmsWrite(t, fx.proj+"/docs/stories/"+slug+".md", "---\nstatus: ready\nkind: code\n---\n")
	nextArmsEvent(t, fx, "story", slug, "ok")
	nextArmsEvent(t, fx, "close", slug, "ok")
	if err := os.MkdirAll(fx.root+"/proj-wt/"+slug, 0o755); err != nil {
		t.Fatal(err)
	}
	nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-10-01\tcode\t"+slug+"\tclaude\tsonnet\thigh\ts-"+slug+"\n")
	gone := "no-agent: " + slug + ", exit: swarm.sh restart " + slug + ", or swarm.sh hold " + slug + " <reason>"

	s, err := nextArmsStepRead(nextArmsRunnerFor(t, fx, nextArmsAgentsFile(t, fx)))
	want := nextArmsRedMain{Sha: sha, Repo: "o/svc", Base: "main", Checks: "test (failure) https://ci/1"}
	if err != nil || s.Red == nil || *s.Red != want {
		t.Errorf("red main: %+v, %v; want %+v", s.Red, err, want)
	}
	if !slices.Equal(s.NoAgent, []string{gone}) || s.NoAgentExit != 0 {
		t.Errorf("a builder gone: %q exit %d; want %q exit 0", s.NoAgent, s.NoAgentExit, gone)
	}

	nextArmsEvent(t, fx, "main-green", sha, "o/svc main "+sha)
	nextArmsWrite(t, fx.proj+"/.swarm/state/tab", "w:p1 "+slug+"\n")
	s, err = nextArmsStepRead(nextArmsRunnerFor(t, fx, nextArmsAgentsFile(t, fx, [3]string{slug, "idle", "w:p1"})))
	if err != nil || s.Red != nil || len(s.NoAgent) != 0 || s.NoAgentExit != 0 {
		t.Errorf("green main, builder listed: %+v, %v; want no red, no line, exit 0", s, err)
	}

	s, err = nextArmsStepRead(nextArmsRunnerFor(t, fx))
	if err != nil || len(s.NoAgent) != 0 || s.NoAgentExit != 2 {
		t.Errorf("no agents file: %+v, %v; want no line, exit 2", s, err)
	}
}

// nextArmsQueuedRe is a queued: line for PR #<n> of story <slug> at head <sha>, any minutes green.
func nextArmsQueuedRe(n, slug, sha string) *regexp.Regexp {
	return regexp.MustCompile(`^queued: o/svc #` + n + ` story/` + slug + ` green [0-9]+m with no review on ` + sha + `$`) // loose-match: ok test fixture values
}

// The report fixture: conductors for e1 (stopped on an API error), e2 (on a model error), the backlog
// (working) and a long epic whose name is cut, each in a pane this project opened; another project's
// agent; and a name herdr does not list. e1's story s1 and the backlog's b1 each have a green PR.
func nextArmsReportFx(t *testing.T) (nextArmsFx, []string, string, [][3]string) {
	t.Helper()
	fx := nextArmsSetup(t)
	long := "a-long-epic-whose-conductor-name-is-cut"
	cut := ("conduct-" + long)[:32]
	backlog := strings.TrimSpace(nextArmsRun(t, fx, "bash", fx.swarm, "_conductor", "backlog"))
	for _, e := range []string{"e1", "e2", long} {
		nextArmsWrite(t, fx.proj+"/docs/epics/"+e+".md", "---\nstatus: active\n---\n")
		nextArmsWrite(t, fx.proj+"/.swarm/briefs/conduct-"+e+".md", "brief\n")
	}
	nextArmsWrite(t, fx.proj+"/docs/stories/s1.md", "---\nstatus: review\nkind: code\nepic: e1\n---\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/b1.md", "---\nstatus: review\nkind: code\n---\n")
	nextArmsWrite(t, fx.root+"/pr-rows", "3 h1 story/s1\n5 h5 story/b1\n")
	nextArmsWrite(t, fx.proj+"/.swarm/state/tab", "w:p1 conduct-e1\nw:p2 conduct-e2\nw:p3 "+backlog+"\nw:p4 "+cut+"\n")
	nextArmsWrite(t, fx.root+"/pane-w:p1.txt", "> go on\n⏺ API Error: 500 Internal server error\n")
	nextArmsWrite(t, fx.root+"/pane-w:p2.txt", "> go on\n⏺ API Error: 400 The provided model identifier is invalid.\n")
	nextArmsWrite(t, fx.root+"/pane-w:p3.txt", "⏺ API Error: 500 Internal server error\n")
	agents := [][3]string{
		{"conduct-e1", "idle", "w:p1"}, {"conduct-e2", "done", "w:p2"}, {backlog, "working", "w:p3"},
		{cut, "idle", "w:p4"}, {"conduct-other", "working", "w:p9"},
	}
	return fx, []string{"conduct-e1", "conduct-e2", backlog, cut, "conduct-other", "conduct-none"}, long, agents
}

// If report loses own_panes, a pane_id, the agent_status of another project's agent, a stop kind or
// reads a stop on a working agent, maps a conductor name (an epic's, the backlog's or a cut one) to the
// wrong epic, or loses an epic's or the backlog's queued: line, this goes red. So it does if the arm
// asks herdr for the agent list when the agents file holds it, or answers any field from herdr when no
// file names the list.
func TestNextArmsReport(t *testing.T) {
	fx, names, long, agents := nextArmsReportFx(t)
	rep, err := nextArmsReportRead(nextArmsRunnerFor(t, fx, nextArmsAgentsFile(t, fx, agents...)), names)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"w:p1", "w:p2", "w:p3", "w:p4"}; !slices.Equal(rep.Own, want) {
		t.Errorf("own panes %q; want %q", rep.Own, want)
	}
	want := []nextArmsAgent{
		{Name: names[0], Pane: "w:p1", Status: "idle", Stop: "api-error", Epic: "e1"},
		{Name: names[1], Pane: "w:p2", Status: "done", Stop: "model-error", Epic: "e2"},
		{Name: names[2], Pane: "w:p3", Status: "working", Stop: "", Epic: "backlog"},
		{Name: names[3], Pane: "w:p4", Status: "idle", Stop: "", Epic: long},
		{Name: names[4], Pane: "", Status: "working", Stop: "", Epic: "other"},
		{Name: names[5], Pane: "", Status: "", Stop: "", Epic: "none"},
	}
	queued := map[string]*regexp.Regexp{names[0]: nextArmsQueuedRe("3", "s1", "h1"), names[2]: nextArmsQueuedRe("5", "b1", "h5")}
	for i, a := range rep.Agents {
		q := a.Queued
		a.Queued = nil
		if a.Name != want[i].Name || a.Pane != want[i].Pane || a.Status != want[i].Status || a.Stop != want[i].Stop || a.Epic != want[i].Epic {
			t.Errorf("agent %d: %+v; want %+v", i, a, want[i])
		}
		re := queued[a.Name]
		if re == nil && len(q) != 0 || re != nil && (len(q) != 1 || !re.MatchString(q[0])) {
			t.Errorf("%s's queued lines %q; want one matching %v", a.Name, q, re)
		}
	}
	for _, c := range nextArmsHerdrCalls(t, fx) {
		if c == "agent list" {
			t.Errorf("with the agents file given, herdr was asked for its list: %q", nextArmsHerdrCalls(t, fx))
			break
		}
	}

	rep, err = nextArmsReportRead(nextArmsRunnerFor(t, fx), names[:3])
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range rep.Agents {
		if a.Pane != "" || a.Status != "" || a.Stop != "" {
			t.Errorf("with no agents file, %s read %+v; want no pane, status or stop", a.Name, a)
		}
	}
	for _, c := range nextArmsHerdrCalls(t, fx) {
		if c == "agent list" {
			t.Errorf("with no agents file, herdr was asked for its list: %q", nextArmsHerdrCalls(t, fx))
			break
		}
	}
}

// If the arm does not cut its gh reads at SWARM_REPORT_END, or does not name a cut read in
// SWARM_REPORT_SKIP_FILE, this goes red: gh sleeps far past the deadline.
func TestNextArmsReportDeadline(t *testing.T) {
	fx, names, _, agents := nextArmsReportFx(t)
	nextArmsWrite(t, fx.root+"/gh.sleep", "")
	skip := fx.root + "/skipped"
	end := strconv.FormatFloat(float64(time.Now().Add(2*time.Second).UnixMilli())/1000, 'f', 3, 64)
	began := time.Now()
	rep, err := nextArmsReportRead(nextArmsRunnerFor(t, fx, nextArmsAgentsFile(t, fx, agents...),
		"SWARM_REPORT_END="+end, "SWARM_REPORT_SKIP_FILE="+skip), names[:1])
	if took := time.Since(began); took >= nextArmsGhSleep*time.Second {
		t.Errorf("the report took %v, past gh's sleep: its read was not cut", took)
	}
	if err != nil {
		t.Fatal(err)
	}
	wantQ := "not checked: proj's open PRs waiting for a review (gh repo view cut at 30 s)"
	if q := rep.Agents[0].Queued; !slices.Contains(q, wantQ) {
		t.Errorf("queued lines %q; want %q", q, wantQ)
	}
	b, err := os.ReadFile(skip)
	if err != nil || !slices.Contains(strings.Split(strings.TrimSpace(string(b)), "\n"), "gh repo view") {
		t.Errorf("skip file %q (%v); want it to name gh repo view", b, err)
	}
}

// If holds loses an HLD's merge grant, grants one no HLD gives, or misreads a tab record, this goes red.
func TestNextArmsHolds(t *testing.T) {
	fx := nextArmsSetup(t)
	nextArmsWrite(t, fx.proj+"/docs/hld/h.md", "---\nstatus: agreed\ngrants: [merge]\n---\n")
	nextArmsWrite(t, fx.proj+"/docs/epics/e1.md", "---\nstatus: active\nhld: h\n---\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/g1.md", "---\nstatus: review\nkind: code\nepic: e1\n---\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/n1.md", "---\nstatus: review\nkind: code\n---\n")
	nextArmsWrite(t, fx.proj+"/.swarm/state/scope-e1", "w:p1 scope-e1\n")
	got, err := nextArmsHoldsRead(nextArmsRunnerFor(t, fx), []string{"g1", "n1", "scope-e1"})
	want := []nextArmsHoldReads{{"g1", true, false}, {"n1", false, false}, {"scope-e1", false, true}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("holds %+v, %v; want %+v", got, err, want)
	}
}

// If rows loses a protected hold's tag, tags an unheld PR, or names an epic's rows without `epic`,
// this goes red.
func TestNextArmsRows(t *testing.T) {
	fx := nextArmsSetup(t)
	u1, u2, u3 := "https://github.com/o/svc/pull/1", "https://github.com/o/svc/pull/2", "https://github.com/o/svc/pull/3"
	r1, r2, re := fx.proj+"/docs/stories/r1.md", fx.proj+"/docs/stories/r2.md", fx.proj+"/docs/epics/re.md"
	nextArmsWrite(t, r1, "---\nstatus: review\nkind: code\nprs: "+u1+"\n---\n")
	nextArmsWrite(t, r2, "---\nstatus: review\nkind: code\nprs: "+u2+"\n---\n")
	nextArmsWrite(t, re, "---\nstatus: review\nprs: "+u3+"\n---\n")
	nextArmsWrite(t, fx.proj+"/.swarm/board-state/stories/r1", "protected: "+u1+" abc1234 1700000000 bin/swarm.sh\n")
	got, err := nextArmsRowsRead(nextArmsRunnerFor(t, fx), []string{r1, r2, re})
	want := []nextArmsItemRows{
		{r1, []string{"  awaiting your merge (protected path): r1 " + u1}},
		{r2, []string{"  awaiting your merge: r2 " + u2}},
		{re, []string{"  awaiting your merge: epic re " + u3}},
	}
	if err != nil || !slices.EqualFunc(got, want, func(a, b nextArmsItemRows) bool { return a.File == b.File && slices.Equal(a.Rows, b.Rows) }) {
		t.Errorf("rows %+v, %v; want %+v", got, err, want)
	}
}

// nextArmsCanned is a runner that prints out and exits code, whatever it is asked.
func nextArmsCanned(out string, code int) nextArmsRunner {
	return func(stdout io.Writer, _ ...string) int {
		_, _ = io.WriteString(stdout, out)
		return code
	}
}

// If a func takes a run its deadline cut, a failed run, a line with no key, an unknown key, a step with
// no no_agent_lines exit, or an answer for other names, slugs or files than it asked for, this goes red.
func TestNextArmsRefusals(t *testing.T) {
	if _, err := nextArmsStepRead(nextArmsCanned("no-agent-exit\t0\n", bridgeCutExit)); !errors.Is(err, errNextArmsCut) {
		t.Errorf("a cut run: %v; want errNextArmsCut", err)
	}
	cases := []struct {
		name string
		err  error
	}{
		{"a failed run", func() error { _, err := nextArmsStepRead(nextArmsCanned("no-agent-exit\t0\n", 1)); return err }()},
		{"no key", func() error { _, err := nextArmsStepRead(nextArmsCanned("no-agent-exit 0\n", 0)); return err }()},
		{"an unknown key", func() error { _, err := nextArmsStepRead(nextArmsCanned("x\ty\nno-agent-exit\t0\n", 0)); return err }()},
		{"no exit", func() error {
			_, err := nextArmsStepRead(nextArmsCanned("no-agent\tno-agent: a, exit: b\n", 0))
			return err
		}()},
		{"a short red", func() error {
			_, err := nextArmsStepRead(nextArmsCanned("red\tabc\to/r\nno-agent-exit\t0\n", 0))
			return err
		}()},
		{"another name", func() error {
			_, err := nextArmsReportRead(nextArmsCanned("name\tb\npane\t\nstatus\t\nstop\t\nepic\tb\n", 0), []string{"a"})
			return err
		}()},
		{"a missing field", func() error {
			_, err := nextArmsReportRead(nextArmsCanned("name\ta\npane\t\nstatus\t\nepic\ta\n", 0), []string{"a"})
			return err
		}()},
		{"another slug", func() error {
			_, err := nextArmsHoldsRead(nextArmsCanned("hold\tb\tyes\tno\n", 0), []string{"a"})
			return err
		}()},
		{"a missing slug", func() error { _, err := nextArmsHoldsRead(nextArmsCanned("", 0), []string{"a"}); return err }()},
		{"another file", func() error {
			_, err := nextArmsRowsRead(nextArmsCanned("item\t/b.md\nrow\tx\n", 0), []string{"/a.md"})
			return err
		}()},
	}
	for _, c := range cases {
		if c.err == nil {
			t.Errorf("%s: no error", c.name)
		}
	}
}
