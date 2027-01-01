package main

// These tests run statusTestDeps through internal/status.Report on fixture projects (next_arms_test.go's),
// with herdr, ps, claude and gh stubs that log each call to one file, and bin/swarm.sh's own bridged
// reads. Each Deps func the test wraps writes a mark to the same file, so the order of the reads, and
// the section each was made in, can be checked.

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
	"github.com/redscaresu/swarm-dev/internal/status"
)

// statusTestHerdr is the herdr stub: it logs each call, answers the four lists, and answers a pane
// read from pane-<pane>.txt, sleeping first while herdr.sleep exists.
const statusTestHerdr = `#!/bin/sh
echo "herdr $*" >> "$NEXT_ARMS_ROOT/calls.log"
case "$1 $2" in
  "agent list") cat "$NEXT_ARMS_ROOT/agents.json" ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  "workspace list") echo '{"result":{"workspaces":[{"workspace_id":"w","label":"ws-one"}]}}' ;;
  "tab list") echo '{"result":{"tabs":[]}}' ;;
  "agent read") [ ! -e "$NEXT_ARMS_ROOT/herdr.sleep" ] || sleep "$NEXT_ARMS_GH_SLEEP"
    cat "$NEXT_ARMS_ROOT/pane-$3.txt" 2>/dev/null ;;
  *) exit 1 ;;
esac
`

// statusTestPs logs each ps call and runs the real ps.
const statusTestPs = `#!/bin/sh
echo "ps $*" >> "$NEXT_ARMS_ROOT/calls.log"
exec /bin/ps "$@"
`

// statusTestClaude logs each claude call and lists no session. While claude.sleep exists it writes
// its pid to claude.pid and sleeps, as that pid, in place of answering.
const statusTestClaude = `#!/bin/sh
echo "claude $*" >> "$NEXT_ARMS_ROOT/calls.log"
if [ -e "$NEXT_ARMS_ROOT/claude.sleep" ]; then
  echo $$ > "$NEXT_ARMS_ROOT/claude.pid"
  exec sleep "$NEXT_ARMS_GH_SLEEP"
fi
echo '[]'
`

// statusTestGh logs each gh call and fails it, so no read of GitHub's gives an answer.
const statusTestGh = `#!/bin/sh
echo "gh $*" >> "$NEXT_ARMS_ROOT/calls.log"
exit 1
`

// statusTestFx is one fixture: next_arms_test.go's, with the stubs above, tab records of panes w:p1
// and w:p2, an agent in each and one in another project's pane x:p9, and its own TMPDIR. afterStart,
// when set, runs once the report has started.
type statusTestFx struct {
	nextArmsFx
	tmp        string
	afterStart func()
}

// statusTestSetup makes the fixture and points the environment at it: the stubs first on PATH, every
// SWARM_ and HERDR_ setting of the shell that runs go test emptied but SWARM_FORBID_PROJECT, herdr on
// as herdr says, and the report's seconds as given.
func statusTestSetup(t *testing.T, herdrOn bool, seconds string) statusTestFx {
	t.Helper()
	fx := statusTestFx{nextArmsFx: nextArmsSetup(t)}
	fx.tmp = fx.root + "/tmp"
	for name, body := range map[string]string{"herdr": statusTestHerdr, "ps": statusTestPs, "claude": statusTestClaude, "gh": statusTestGh} {
		closeTestWrite(t, fx.root+"/bin/"+name, body)
	}
	nextArmsWrite(t, fx.proj+"/.swarm/state/tab-1", "w:p1 a1\n")
	nextArmsWrite(t, fx.proj+"/.swarm/state/tab-2", "w:p2 a2\n")
	nextArmsWrite(t, fx.root+"/agents.json", `{"result":{"agents":[`+
		`{"name":"a1","agent_status":"idle","pane_id":"w:p1"},`+
		`{"name":"a2","agent_status":"working","pane_id":"w:p2"},`+
		`{"name":"other","agent_status":"idle","pane_id":"x:p9"}]}}`)
	// A ready story whose step-up failed, with no builder: the no-agent read reads ps for it.
	nextArmsWrite(t, fx.proj+"/docs/stories/s1.md", "---\nstatus: ready\nkind: code\n---\n\n# s1\n")
	nextArmsWrite(t, fx.proj+"/.swarm/briefs/s1.step-up", "")
	nextArmsWrite(t, fx.root+"/pane-w:p1.txt", "⏺ done\n")
	nextArmsWrite(t, fx.root+"/pane-w:p2.txt", "⏺ working on it\n")
	if err := os.MkdirAll(fx.tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	// GitHub is never asked: origin is a folder.
	nextArmsRun(t, fx.nextArmsFx, "git", "remote", "set-url", "origin", fx.root+"/origin.git")
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if (strings.HasPrefix(k, "SWARM_") && k != "SWARM_FORBID_PROJECT") || strings.HasPrefix(k, "HERDR_") {
			t.Setenv(k, "")
		}
	}
	on := ""
	if herdrOn {
		on = nextHerdrOn
	}
	t.Setenv(nextEnvHerdr, on)
	t.Setenv(nextEnvSeconds, seconds)
	t.Setenv(nextEnvTmp, fx.tmp)
	t.Setenv("PATH", fx.root+"/bin:"+os.Getenv("PATH"))
	t.Setenv("NEXT_ARMS_ROOT", fx.root)
	t.Setenv("NEXT_ARMS_GH_SLEEP", "30")
	t.Setenv("SWARM_REPORT_CACHE_SECONDS", "0")
	t.Setenv("CLAUDE_CONFIG_DIR", fx.root+"/claude")
	return fx
}

// statusTestRun is one status run: what it printed, the calls and marks in order, the skip file's
// path, what TMPDIR held after the end and how long the run took.
type statusTestRun struct {
	out, errs, skipFile string
	calls, left         []string
	took                time.Duration
}

// call is a command's call in the fixture, printing to out and errs.
func (fx statusTestFx) call(t *testing.T, out, errs io.Writer) *call {
	t.Helper()
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return &call{stdin: strings.NewReader(""), stdout: out, stderr: errs, store: store.Files{},
		frame: frame{home: checkout, project: fx.proj, board: fx.proj + "/docs", boardInRepo: true,
			agentNameMax: "32", env: statusArmsFrameEnv(fx.nextArmsFx), agentKinds: "code docs chore", builderRoles: "code docs", noAgentStarts: noAgentTestStarts, backlog: "conduct-backlog", backlogSet: true,
			agentsLog: fx.proj + "/.swarm/agents.tsv", eventsLog: fx.proj + "/.swarm/events.tsv",
			claudeProjects: fx.root + "/claude/projects",
			settings:       []setting{{key: "merge", value: "human"}, {key: "question_minutes", value: "10"}, {key: "queue_minutes", value: "30"}}}}
}

// run runs statusTestDeps through Report on the fixture, each read func wrapped to mark the calls log.
func (fx statusTestFx) run(t *testing.T) statusTestRun {
	t.Helper()
	var out, errs bytes.Buffer
	c := fx.call(t, &out, &errs)
	d := statusTestDeps(c, statusIn{asks: strings.Fields(noAgentTestAsks), perReview: 3})
	var r statusTestRun
	mark := func(name string) { statusTestMark(t, fx.root, name) }
	start := d.Start
	d.Start = func() (reportwindow.Window, error) {
		w, err := start()
		r.skipFile = w.SkipFile
		if fx.afterStart != nil {
			fx.afterStart()
		}
		return w, err
	}
	noAgent, rows, upgrade, next := d.NoAgent, d.Rows, d.Upgrade, d.Next
	d.NoAgent = func(a string) (string, error) { mark("no-agent"); return noAgent(a) }
	d.Rows = func(a, p string) string { mark("rows"); return rows(a, p) }
	d.Upgrade = func(a string) string { mark("upgrade"); return upgrade(a) }
	d.Stacked = func() string { mark("stacked"); return "" }
	d.Next = func(n string) string { mark("next"); s := next(n); mark("next done"); return s }
	began := time.Now()
	if err := status.Report(d); err != nil {
		t.Fatal(err)
	}
	r.took = time.Since(began)
	r.out, r.errs = out.String(), errs.String()
	if b, err := os.ReadFile(fx.root + "/calls.log"); err == nil {
		r.calls = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}
	ents, err := os.ReadDir(fx.tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		r.left = append(r.left, e.Name())
	}
	t.Logf("status printed:\n%s\nstderr:\n%s\ncalls:\n%s", r.out, r.errs, strings.Join(r.calls, "\n"))
	return r
}

// statusTestMark appends `-- <name>` to the calls log.
func statusTestMark(t *testing.T, root, name string) {
	t.Helper()
	f, err := os.OpenFile(root+"/calls.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString("-- " + name + "\n"); err != nil {
		t.Fatal(err)
	}
}

// count is how many calls are line.
func (r statusTestRun) count(line string) int {
	n := 0
	for _, c := range r.calls {
		if c == line {
			n++
		}
	}
	return n
}

// at is the index of the first call that starts with prefix, after index from; -1 for none.
func (r statusTestRun) at(prefix string, from int) int {
	for i := from + 1; i < len(r.calls); i++ {
		if strings.HasPrefix(r.calls[i], prefix) {
			return i
		}
	}
	return -1
}

// last is the index of the last call that starts with prefix; -1 for none.
func (r statusTestRun) last(prefix string) int {
	for i := len(r.calls) - 1; i >= 0; i-- {
		if strings.HasPrefix(r.calls[i], prefix) {
			return i
		}
	}
	return -1
}

// If status loses a section or a line of one, reads a section from the board as it is now in place of
// the snapshot the report took at its start, reads herdr's agent list more than once (for No agent, the pane checks, a bridged read or
// next's step), hands the bridged reads no agents file, checks a pane another project opened or skips
// one of its own, reads the workspace or tab list more than once or before the pane checks, lets
// next's step read herdr's list or ps again, reads claude agents more than once, or leaves the skip
// file, the agents file or the sessions file behind, this goes red.
func TestStatusDepsInsideHerdr(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	// Another swarm moves s1 on once the report has started: every section reads the board as it began.
	fx.afterStart = func() {
		nextArmsWrite(t, fx.proj+"/docs/stories/s1.md", "---\nstatus: done\nkind: code\n---\n\n# s1\n")
	}
	r := fx.run(t)
	if want := "No agent\n  s1 (step-up failed), exit: swarm.sh step-up --resume s1\n\nAgents: none open\n\n" +
		"Waiting on you\n  nothing\n\nNext\n  story s1\n  s1 is ready and belongs to no epic\n"; r.out != want {
		t.Errorf("status inside herdr printed\n%s\nwant\n%s", r.out, want)
	}
	if n := r.count("herdr agent list"); n != 1 {
		t.Errorf("herdr's agent list was read %d times; want once", n)
	}
	var checked []string
	for _, c := range r.calls {
		if p, ok := strings.CutPrefix(c, "herdr agent read "); ok {
			checked = append(checked, strings.Fields(p)[0])
		}
	}
	if want := []string{"w:p1", "w:p2"}; !slices.Equal(checked, want) {
		t.Errorf("the pane checks read %q; want this project's panes %q, once each", checked, want)
	}
	for _, l := range []string{"herdr workspace list", "herdr tab list", "herdr pane list", "claude agents --json"} {
		if n := r.count(l); n != 1 {
			t.Errorf("%q ran %d times; want once", l, n)
		}
	}
	lastCheck, rowsAt := r.last("herdr agent read"), r.at("-- rows", -1)
	ws, tabs := r.at("herdr workspace list", -1), r.at("herdr tab list", -1)
	if rowsAt < 0 || r.at("claude agents", rowsAt) < 0 || lastCheck < r.at("claude agents", rowsAt) {
		t.Errorf("claude agents was not read for the Agents rows before the pane checks")
	}
	if ws < lastCheck || tabs < lastCheck || tabs > r.at("-- upgrade", -1) {
		t.Errorf("the workspace list at %d and the tab list at %d; want both after the last pane check (%d) and before the Upgrade block", ws, tabs, lastCheck)
	}
	from, to := r.at("-- next", -1), r.at("-- next done", -1)
	if from < 0 || to < 0 {
		t.Fatalf("next's marks are missing: %q", r.calls)
	}
	for _, c := range r.calls[from:to] {
		if c == "herdr agent list" || strings.HasPrefix(c, "ps ") {
			t.Errorf("next's step ran %q; want it to take status's agent list and no-agent lines", c)
		}
	}
	if noAgent := r.at("-- no-agent", -1); r.at("ps ", noAgent) < 0 || r.at("ps ", noAgent) > r.at("herdr pane list", -1) {
		t.Errorf("the no-agent read ran no ps before the pane list")
	}
	if len(r.left) != 0 {
		t.Errorf("TMPDIR holds %q after the end; want the skip, agents and sessions files gone", r.left)
	}
}

// If status reads herdr, ps or claude outside herdr, says anything but that No agent and the Agents
// rows were not checked there, or leaves a file in TMPDIR, this goes red.
func TestStatusDepsOutsideHerdr(t *testing.T) {
	fx := statusTestSetup(t, false, "120")
	r := fx.run(t)
	if want := "No agent: not checked; it needs herdr's agent list, so run status inside a herdr pane\n" +
		"Agents: not inside herdr, so their states are not available\n\n" +
		"Waiting on you\n" + waitsOutside + "\n" + statusWaitingEnd + "\n\nNext\n  story s1\n  s1 is ready and belongs to no epic\n"; r.out != want {
		t.Errorf("status outside herdr printed\n%s\nwant\n%s", r.out, want)
	}
	for _, c := range r.calls {
		if strings.HasPrefix(c, "herdr ") || strings.HasPrefix(c, "ps ") || strings.HasPrefix(c, "claude ") {
			t.Errorf("status outside herdr ran %q; want no herdr, ps or claude call", c)
		}
	}
	if len(r.left) != 0 {
		t.Errorf("TMPDIR holds %q after the end; want nothing left", r.left)
	}
}

// How long the claude test waits for a killed claude to be reaped: statusTestReapTries pauses.
const (
	statusTestReapTries = 20
	statusTestReapPause = 100 * time.Millisecond
)

// statusTestAlive is whether pid is a process that has not ended (a zombie has ended).
func statusTestAlive(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && !strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}

// If a pane check is not given the report's deadline and skip file, so one that runs past the deadline
// is not cut and named there, the reads after it are not named either, or the skip file
// is left after the end, this goes red: each pane read sleeps far past the deadline.
func TestStatusDepsDeadline(t *testing.T) {
	fx := statusTestSetup(t, true, "8")
	nextArmsWrite(t, fx.root+"/herdr.sleep", "")
	r := fx.run(t)
	if r.took >= 30*time.Second {
		t.Errorf("status took %v, past the pane read's sleep: the read was not cut", r.took)
	}
	// The last line is the skip file's names, in the order they were cut.
	if want := "\nskipped (over 8 s): herdr agent read, herdr workspace list, herdr tab list, Stacked, Waiting on you, Next\n"; !strings.HasSuffix(r.out, want) {
		t.Errorf("status's last line is not %q:\n%s", want, r.out)
	}
	if _, err := os.Stat(r.skipFile); !os.IsNotExist(err) {
		t.Errorf("the skip file %s is still there after the end (%v)", r.skipFile, err)
	}
	if !strings.HasPrefix(filepath.Base(r.skipFile), "swarm-report.") || filepath.Dir(r.skipFile) != fx.tmp {
		t.Errorf("the skip file is %s; want swarm-report.<pid>.<end> in TMPDIR", r.skipFile)
	}
}

// If the claude agents read is not bounded at the report's deadline, one the deadline cut is not
// named in the skip file, or the cut leaves claude running after status returns, this goes red:
// claude sleeps far past the deadline.
func TestStatusDepsClaudeDeadline(t *testing.T) {
	fx := statusTestSetup(t, true, "6")
	nextArmsWrite(t, fx.root+"/claude.sleep", "")
	r := fx.run(t)
	if r.took >= 30*time.Second {
		t.Errorf("status took %v, past claude's sleep: the claude read was not cut", r.took)
	}
	if want := "\nskipped (over 6 s): claude agents, herdr agent read, "; !strings.Contains(r.out, want) {
		t.Errorf("status's last line does not start %q:\n%s", want, r.out)
	}
	if len(r.left) != 0 {
		t.Errorf("TMPDIR holds %q after the end; want nothing left", r.left)
	}
	b, err := os.ReadFile(fx.root + "/claude.pid")
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	// The killed claude may take a moment to be reaped.
	for i := 0; statusTestAlive(pid) && i < statusTestReapTries; i++ {
		time.Sleep(statusTestReapPause)
	}
	if statusTestAlive(pid) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Errorf("claude (pid %d) still runs after status returned; want the cut to end it", pid)
	}
}

// statusTestSlowStore is the real store with a board listing that takes statusTestSlow, as a big
// board on a slow disk does.
type statusTestSlowStore struct{ store.Files }

// statusTestSlow is how long each folder listing of the snapshot takes.
const statusTestSlow = 700 * time.Millisecond

// Glob is the store's Glob after statusTestSlow.
func (s statusTestSlowStore) Glob(dir, pattern string) ([]string, error) {
	time.Sleep(statusTestSlow)
	return s.Files.Glob(dir, pattern)
}

// If the report's deadline starts after the board snapshot, a slow snapshot gets the report a
// second full budget, where report_start set the deadline first: this goes red. The snapshot here
// takes three listings of statusTestSlow each.
func TestStatusDepsWindowBeforeSnapshot(t *testing.T) {
	root := t.TempDir()
	t.Setenv(nextEnvSeconds, "10")
	c := &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, store: statusTestSlowStore{},
		frame: frame{project: root, board: root + "/docs"}}
	d := statusTestDeps(c, statusIn{})
	began := time.Now()
	w, err := d.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer d.End()
	end, err := releaseReadsDeadline(w.End)
	if err != nil {
		t.Fatal(err)
	}
	if late := end.Sub(began.Add(10 * time.Second)); late > statusTestSlow {
		t.Errorf("the deadline is %v past start + 10 s; want it set before the snapshot's %v of listings", late, 3*statusTestSlow)
	}
}

// statusTestDeps is internal/status.Report's Deps for one status run over c.
func statusTestDeps(c *call, in statusIn) status.Deps {
	return (&statusWire{c: c, in: in}).deps()
}
