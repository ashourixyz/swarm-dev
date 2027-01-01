package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// watchTestGh is the gh stub: every repo is o/svc, which lists no open PR by REST; the GraphQL read
// fails, or with a file hang beside the stub writes its pid to gh.pid and sleeps past any test.
const watchTestGh = `#!/bin/sh
case "$*" in
  "repo view"*) echo o/svc ;;
  "api graphql"*) if [ -e "$WATCH_TEST_ROOT/hang" ]; then echo "$$" > "$WATCH_TEST_ROOT/gh.pid"; exec /bin/sleep 300; fi
                  echo "stub gh: GraphQL is off" >&2; exit 1 ;;
  "api --paginate repos/o/svc/pulls"*) exit 0 ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
`

// watchTestSleep is the sleep stub, which only the nap runs: it writes its pid to sleep.pid.
const watchTestSleep = `#!/bin/sh
echo "$$" > "$WATCH_TEST_ROOT/sleep.pid"
exec /bin/sleep "$@"
`

// watchTestHerdr lists agent a, working, in pane w:1, and claude lists a's session waiting on a question.
// With a file herdr.hang beside the stubs, herdr's list starts a sleep as a child, not by exec, writes
// the child's pid to herdr.pid and waits on it past any test, as a wrapper around herdr would.
const (
	watchTestHerdr = `#!/bin/sh
if [ -e "$WATCH_TEST_ROOT/herdr.hang" ]; then /bin/sleep 300 & echo "$!" > "$WATCH_TEST_ROOT/herdr.pid"; wait; fi
[ "$1 $2" = "agent list" ] && echo '{"result":{"agents":[{"name":"a","pane_id":"w:1","agent_status":"working"}]}}'
`
	watchTestClaude = `#!/bin/sh
[ "$*" = "agents --json" ] && echo '[{"sessionId":"aaaaaaaa-1111-2222-3333-555555555555","status":"waiting","waitingFor":"Proceed?"}]'
`
)

// watchTestFx is a project whose one story is built in repo svc (origin o/svc), its stubs first on PATH.
type watchTestFx struct {
	root, proj, seen string
}

func watchTestSetup(t *testing.T) watchTestFx {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fx := watchTestFx{root: root, proj: root + "/proj", seen: root + "/proj/.swarm/state/watch-seen"}
	for _, d := range []string{"bin", "claude", "repos/svc", "proj/.claude/swarm", "proj/docs/epics", "proj/docs/stories", "proj/.swarm/state"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"gh": watchTestGh, "sleep": watchTestSleep, "herdr": watchTestHerdr, "claude": watchTestClaude} {
		writeExecutable(t, filepath.Join(root, "bin", name), body)
	}
	files := map[string]string{
		"proj/.claude/swarm/config":    "repos_dir = " + root + "/repos\n",
		"proj/docs/epics/fin.md":       "---\nstatus: active\n---\n",
		"proj/docs/stories/y.md":       "---\nstatus: review\nkind: code\nepic: fin\nrepo: svc\n---\n",
		"proj/.swarm/state/watch-seen": "done 1234567\n",
		"proj/.swarm/state/ta":         "w:1 a\n",
		"proj/.swarm/agents.tsv":       "2026-12-01\tcode\ta\tclaude\topus\thigh\taaaaaaaa-1111-2222-3333-555555555555\n",
	}
	for f, body := range files {
		if err := os.WriteFile(filepath.Join(root, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/o/svc"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root + "/repos/svc"
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return fx
}

// watchTestEnv is the test's environment without the pane's SWARM_, SWARMDEV_ and HERDR_ settings, with
// this test binary as the swarm binary (TestMain runs main for it), the stubs first on PATH and a nap
// of 30 s, long enough that one the stop failed to kill outlives the checks, then extra. It keeps
// TestMain's empty ghEnvSharedCache, since the watch's list read would otherwise make the machine-wide
// poll cache under the real $HOME, and its SWARM_NOTIFY=off.
func watchTestEnv(fx watchTestFx, extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		keep := name == "SWARM_FORBID_PROJECT" || name == ghEnvSharedCache || name == "SWARM_NOTIFY"
		drop := strings.HasPrefix(name, "SWARM_") || strings.HasPrefix(name, "SWARMDEV_") || strings.HasPrefix(name, "HERDR_") || name == "PATH"
		if keep || !drop {
			env = append(env, kv)
		}
	}
	env = append(env, "PATH="+fx.root+"/bin:"+os.Getenv("PATH"), "WATCH_TEST_ROOT="+fx.root, "SWARMDEV_BIN="+os.Args[0],
		runMainEnv+"=1", "SWARM_SLEEP_SCALE=0.5", "CLAUDE_CONFIG_DIR="+fx.root+"/claude")
	return append(env, extra...)
}

// watchTestSwarm is this checkout's bin/swarm.sh.
func watchTestSwarm(t *testing.T) string {
	t.Helper()
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(checkout, "bin", "swarm.sh")
}

// watchTestPid waits up to 20 s for the pid a stub writes to file.
func watchTestPid(t *testing.T, file string) int {
	t.Helper()
	for until := time.Now().Add(20 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		data, err := os.ReadFile(file)
		if pid, perr := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && perr == nil {
			return pid
		}
	}
	t.Fatalf("no pid in %s in 20 s", file)
	return 0
}

// watchTestGone reports whether no process has pid, waiting up to 5 s for it to go.
func watchTestGone(pid int) bool {
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return true
		}
	}
	return false
}

// If the watch entry did not catch TERM, swarm.sh would end as Go's default ends it, with no 143; if
// it did not end the hung gh read, the nap or the hung herdr list on it (its watchHost, its Sleep under
// the catch's context, its herdr runner's group), that process would outlive the watch; if a poll went on after it, watch-seen would change.
// Each TERM goes to swarm.sh's pid alone, which dispatch's exec made the binary's.
func TestWatchTermLeavesNothingRunning(t *testing.T) {
	for _, c := range []struct {
		name, pidFile, hang string
		env                 []string
	}{
		{"during a hung GraphQL read", "gh.pid", "hang", nil},
		{"during the nap between polls", "sleep.pid", "", nil},
		{"during a hung herdr list whose child is no exec", "herdr.pid", "herdr.hang", []string{watchHerdrEnv + "=" + watchHerdrOn}},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := watchTestSetup(t)
			if c.hang != "" {
				if err := os.WriteFile(filepath.Join(fx.root, c.hang), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("bash", watchTestSwarm(t), "watch")
			var stdout, stderr bytes.Buffer
			cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = fx.proj, watchTestEnv(fx, c.env...), &stdout, &stderr
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			pid := cmd.Process.Pid
			t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
			child := watchTestPid(t, filepath.Join(fx.root, c.pidFile))
			t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })
			before, err := os.ReadFile(fx.seen)
			if err != nil {
				t.Fatal(err)
			}
			if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			var werr error
			select {
			case werr = <-done:
			case <-time.After(20 * time.Second):
				t.Fatalf("swarm.sh watch still runs 20 s after the TERM; stderr:\n%s", stderr.String())
			}
			var exitErr *exec.ExitError
			if !errors.As(werr, &exitErr) || exitErr.ExitCode() != signalsExitBase+int(syscall.SIGTERM) {
				t.Errorf("exit = %v, want %d; stderr:\n%s", werr, signalsExitBase+int(syscall.SIGTERM), stderr.String())
			}
			if !watchTestGone(child) {
				t.Errorf("%s's process %d still runs after the watch ended", c.pidFile, child)
			}
			if err := syscall.Kill(-pid, 0); !errors.Is(err, syscall.ESRCH) {
				t.Errorf("watch's process group %d still has a process after it ended (kill: %v)", pid, err)
			}
			after, err := os.ReadFile(fx.seen)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Errorf("watch-seen written after the TERM: %q, was %q", after, before)
			}
			if stdout.Len() > 0 {
				t.Errorf("stdout = %q, want nothing", stdout.String())
			}
		})
	}
}

// watchTestCall is a watch of args over fx's project, with the settings a board with no line of its own has.
func watchTestCall(fx watchTestFx, args ...string) (c *call, stdout, stderr *bytes.Buffer) {
	stdout, stderr = &bytes.Buffer{}, &bytes.Buffer{}
	return &call{args: args, stdout: stdout, stderr: stderr, store: store.Files{},
		frame: frame{project: fx.proj, board: fx.proj + "/docs", agentsLog: fx.proj + "/.swarm/agents.tsv", agentKinds: "code",
			agentNameMax: "32", eventsLog: fx.proj + "/.swarm/events.tsv",
			settings: []setting{{key: reposDirKey, value: fx.root + "/repos"}, {key: wakeFloorKey, value: watchFloorOff}}}}, stdout, stderr
}

// watchTestRun runs the watch entry over fx's project in this process, fx's stubs first on PATH, and
// gives what it printed. herdr is its HERDR_ENV, so a run from a herdr pane reads the same as any other. A
// watch with nothing to say ends after its first poll, as WATCH_UNTIL is past.
func watchTestRun(t *testing.T, fx watchTestFx, herdr string, args ...string) (stdout, stderr string) {
	t.Helper()
	t.Setenv("PATH", fx.root+"/bin:"+os.Getenv("PATH"))
	t.Setenv("WATCH_TEST_ROOT", fx.root)
	t.Setenv(watchHerdrEnv, herdr)
	t.Setenv(watchUntilEnv, "1")
	t.Setenv("SWARM_SLEEP_SCALE", "0.02")
	c, out, errs := watchTestCall(fx, args...)
	catch := func(parent context.Context, _ func(), _ func(int)) (context.Context, func()) {
		return parent, func() {}
	}
	if code := watchRun(c, catch, func(int) { t.Error("the catch exited") }); code != 0 {
		t.Fatalf("watch %q exit = %d, want 0; stderr:\n%s", args, code, errs.String())
	}
	return out.String(), errs.String()
}

// If the waiting agents' check left the Go (herdr's list, claude agents, the project's panes and
// panes.WaitingLines, in process), the watch would print no line here: the entry runs in this test
// with no bash at all. It returns at the poll that finds a waiting, and records it in watch-seen.
func TestWatchSaysAWaitingAgentFromTheGo(t *testing.T) {
	fx := watchTestSetup(t)
	stdout, stderr := watchTestRun(t, fx, watchHerdrOn, "svc")
	if want := "agent(s) waiting: a (Proceed?)\n"; stdout != want {
		t.Errorf("stdout = %q, want %q; stderr:\n%s", stdout, want, stderr)
	}
	seen, err := os.ReadFile(fx.seen)
	if err != nil {
		t.Fatal(err)
	}
	if want := "done 1234567\nwaiting a (Proceed?)\n"; string(seen) != want {
		t.Errorf("watch-seen = %q, want %q", seen, want)
	}
}

// watchTestStepUp is a stand-in plugin root's swarm.sh whose _step-up writes its pid, then sleeps past
// any test, as a step-up that waits on a new builder's start does.
const watchTestStepUp = `[ "$1" = _step-up ] || exit 1
echo "$$" > "$WATCH_TEST_ROOT/step.pid"
exec /bin/sleep 300
`

// A stand-in for a signal during a bridged step-up: redScanDeps' LadderStep runs the ladder's _step-up
// through the bridge from the watch's call, and the watch sets that call's context to its catch's. If
// it did not, the bridge would run bash with no context, and the end of the catch's context would
// leave the step-up running; here that end must stop the bridged call and the bash it started.
func TestWatchStopsABridgedStepUp(t *testing.T) {
	fx := watchTestSetup(t)
	home := fx.root + "/home"
	if err := os.MkdirAll(home+"/bin", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(home+"/bin/swarm.sh", []byte(watchTestStepUp), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WATCH_TEST_ROOT", fx.root)
	ctx, cancel := context.WithCancelCause(context.Background())
	var stderr bytes.Buffer
	c := &call{args: []string{"--epic", "nope"}, stdout: &bytes.Buffer{}, stderr: &stderr, store: store.Files{},
		frame: frame{home: home, project: fx.proj, board: fx.proj + "/docs", agentNameMax: "32"}}
	catch := func(context.Context, func(), func(int)) (context.Context, func()) { return ctx, func() {} }
	// The watch dies on its missing epic, after it took the catch's context.
	if code := watchRun(c, catch, func(int) {}); code != 1 {
		t.Fatalf("watch exit = %d, want 1; stderr:\n%s", code, stderr.String())
	}
	// y's builder on sonnet under sonnet,opus, so its step-up is due.
	c.frame.agentsLog, c.frame.env = fx.root+"/agents.tsv", map[string]string{frameEnvStepUpBusy: "5"}
	c.frame.settings = []setting{{key: ladderStepLadderKey, value: "sonnet,opus"}}
	if err := os.WriteFile(c.frame.agentsLog, []byte("2026-12-17\tcode\ty\tclaude\tsonnet\thigh\tsid-y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, ok := redScanDeps(c, nil, nil, nil)
	if !ok {
		t.Fatal("redScanDeps refused the frame")
	}
	ran := make(chan int, 1)
	go func() { ran <- d.LadderStep("y", "ci-red-2") }()
	step := watchTestPid(t, fx.root+"/step.pid")
	t.Cleanup(func() { _ = syscall.Kill(step, syscall.SIGKILL) })
	cancel(errors.New("SIGTERM"))
	select {
	case code := <-ran:
		if code != bridgeCutExit {
			t.Errorf("the bridged step-up exited %d, want %d (cut)", code, bridgeCutExit)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the bridged step-up still runs 20 s after the watch's context ended")
	}
	if !watchTestGone(step) {
		t.Errorf("the step-up's bash %d still runs after the watch's context ended", step)
	}
}

// If the watch entry left SIGALRM to Go's runtime, which catches it and does nothing, a watch bounded
// by an alarm (perl's alarm, then exec) would poll on past it, its 30 s nap included. It ends with 142 at
// the alarm, as bash's watch died of it.
func TestWatchEndsOnAnAlarm(t *testing.T) {
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("no perl")
	}
	fx := watchTestSetup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "perl", "-e", "alarm 1; exec @ARGV", "bash", watchTestSwarm(t), "watch")
	var stderr bytes.Buffer
	cmd.Dir, cmd.Env, cmd.Stderr = fx.proj, watchTestEnv(fx), &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("swarm.sh watch still ran 20 s after its 1 s alarm; stderr:\n%s", stderr.String())
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != signalsExitBase+int(syscall.SIGALRM) {
		t.Errorf("exit = %v, want %d; stderr:\n%s", err, signalsExitBase+int(syscall.SIGALRM), stderr.String())
	}
}

// The scope's heads are read from the board's files on each call: a story filed after the first read joins
// the backlog's or the epic's heads on the next, a fix-main story (no epic) joins both, and a removed one leaves.
// If watchRescope reads once and keeps its answer, every row after the first goes red.
func TestWatchRescopeScopeReadPerPoll(t *testing.T) {
	root := t.TempDir()
	board := filepath.Join(root, "docs")
	if err := os.MkdirAll(filepath.Join(board, "stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	set := func(slug, text string) {
		if err := os.WriteFile(filepath.Join(board, "stories", slug+".md"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := &call{store: store.Files{}, frame: frame{project: root, board: board}}
	backlog := (&watchWire{sc: watchScope{scope: watchBacklog}}).watchRescope
	epic := (&watchWire{sc: watchScope{scope: "fin"}}).watchRescope

	want := func(got []string, heads ...string) {
		t.Helper()
		if !reflect.DeepEqual(got, heads) {
			t.Errorf("heads %q, want %q", got, heads)
		}
	}
	want(backlog(c), "-")
	set("a", "---\nstatus: later\n---\n")
	set("y", "---\nstatus: ready\nepic: fin\n---\n")
	set("fix-main-x", "---\nstatus: ready\n---\n")
	want(backlog(c), "-", "story/a", "story/fix-main-x")
	want(epic(c), "-", "story/fix-main-x", "story/y")
	if err := os.Remove(filepath.Join(board, "stories", "a.md")); err != nil {
		t.Fatal(err)
	}
	want(backlog(c), "-", "story/fix-main-x")
}

// watchTestMergedGh is a gh whose open-PR list of o/svc is empty and whose PR #2 is merged: it answers
// the merged read only when the filter asks for merged_at. It logs each call to gh.calls.
const watchTestMergedGh = `#!/bin/sh
echo "$*" >> "$WATCH_TEST_ROOT/gh.calls"
case "$*" in
  "repo view"*) echo o/svc ;;
  "api --paginate repos/o/svc/pulls"*) exit 0 ;;
  "api repos/o/svc/pulls/2 -q "*merged_at*) echo merged ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
`

// A PR of epic fin that an earlier watch saw open (watch-seen's open line) has left the list, merged.
// If the watch's loop lost its merged read, or the read lost its filter, the first run says nothing; if
// the merge were not kept in watch-seen, the second says it again or reads the PR again. Story w keeps
// the epic's work open, so neither run says epic-done.
func TestWatchSaysAMergeOnce(t *testing.T) {
	fx := watchTestSetup(t)
	writeExecutable(t, fx.root+"/bin/gh", watchTestMergedGh)
	nextTestWrite(t, fx.proj+"/docs/stories/w.md", "---\nstatus: ready\nkind: code\nepic: fin\nrepo: svc\n---\n")
	nextTestWrite(t, fx.seen, "opened o/svc#2\nopen o/svc#2 y fin\n")
	for run, want := range []string{"merged: y https://github.com/o/svc/pull/2\n", ""} {
		if stdout, stderr := watchTestRun(t, fx, "", "--epic", "fin"); stdout != want {
			t.Errorf("run %d: stdout = %q, want %q; stderr:\n%s", run+1, stdout, want, stderr)
		}
	}
	calls, err := os.ReadFile(fx.root + "/gh.calls")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(calls), "repos/o/svc/pulls/2 "); n != 1 {
		t.Errorf("PR #2 was read %d times over the two runs, want 1:\n%s", n, calls)
	}
}

// Epic fin's one agent story is in review with no PR open, the user's to merge, so its watch says
// epic-done. Given a repo, the watch cannot see the epic's other repos: if watchScopeOf set the epic
// there too, it would say epic-done all the same.
func TestWatchNamedRepoNeverSaysEpicDone(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--epic", "fin"}, "epic-done: fin has no agent work left\n"},
		{[]string{"--epic", "fin", "svc"}, ""},
	} {
		if stdout, stderr := watchTestRun(t, watchTestSetup(t), "", c.args...); stdout != c.want {
			t.Errorf("watch %q: stdout = %q, want %q; stderr:\n%s", c.args, stdout, c.want, stderr)
		}
	}
}

// The epic's work left is read from its story files: if workLeft always said none, a watch would say
// epic-done over a story an agent has yet to build or review; if it always said some, an epic with only
// the lead's story left would hold its conductor for ever.
func TestWatchWorkLeftFromTheStories(t *testing.T) {
	for _, c := range []struct {
		name, story, merge string
		want               bool
	}{
		{"a ready code story", "status: ready\nkind: code\n", "human", true},
		{"a code story blocked on an agent's", "status: blocked\nkind: code\ndepends_on: [a]\n", "human", true},
		{"a code story its review agent merges", "status: review\nkind: code\n", "agent", true},
		{"a code story the user merges", "status: review\nkind: code\n", "human", false},
		{"only a lead story", "status: ready\nkind: lead\n", "human", false},
		{"a done code story", "status: done\nkind: code\n", "human", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			nextTestWrite(t, root+"/docs/epics/fin.md", "---\nstatus: active\n---\n")
			nextTestWrite(t, root+"/docs/stories/a.md", "---\nstatus: ready\nkind: code\n---\n")
			nextTestWrite(t, root+"/docs/stories/x.md", "---\nstatus: ready\nkind: lead\nepic: fin\n---\n")
			nextTestWrite(t, root+"/docs/stories/z.md", "---\n"+c.story+"epic: fin\n---\n")
			call, _, stderr := watchTestCall(watchTestFx{root: root, proj: root}, "--epic", "fin")
			call.frame.settings = append(call.frame.settings, setting{key: mergeKey, value: c.merge})
			if got := (&watchWire{c: call}).workLeft("fin"); got != c.want {
				t.Errorf("workLeft = %v, want %v; stderr:\n%s", got, c.want, stderr)
			}
		})
	}
}

// If the loop's poll ignored watch_poll, a board that asked for 180 s would be polled each 60 s.
func TestWatchPollSetting(t *testing.T) {
	for value, want := range map[string]int{"": 60, "180": 180} {
		c, stdout, _ := watchTestCall(watchTestFx{proj: t.TempDir()})
		if value != "" {
			c.frame.settings = append(c.frame.settings, setting{key: watchPollKey, value: value})
		}
		c.ctx = context.Background()
		if got := watchPoll(c); got != want {
			t.Errorf("watch_poll %q: watchPoll = %d, want %d", value, got, want)
		}
		if got := (&watchWire{c: c}).loop(stdout, nil).Poll; got != want {
			t.Errorf("watch_poll %q: the loop's Poll = %d, want %d", value, got, want)
		}
	}
}

// watchTestSha is the head of watchTestOpenGh's PR.
const watchTestSha = "aaaaaaaabbbbbbbbccccccccdddddddd11111111"

// watchTestOpenGh is a gh whose one open PR of o/svc is story y's, #3, last changed at epoch second 1. Its
// head has one finished check, or none at all with a file no-checks beside the stubs.
const watchTestOpenGh = `#!/bin/sh
case "$*" in
  "repo view"*) echo o/svc ;;
  "api --paginate repos/o/svc/pulls"*) echo "3 ` + watchTestSha + ` story/y 1" ;;
  *repos/o/svc/pulls/3*) echo UNKNOWN ;;
  *repos/o/svc/commits/` + watchTestSha + `/check-runs*) if [ -e "$WATCH_TEST_ROOT/no-checks" ]; then echo "0 0"; else echo "1 0"; fi ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
`

// Each row's board decides what a watch of epic fin says of story y's open PR: opened, or the line of the
// rule after it. If the loop stopped reading the story's kind, the findings file, the base merges in
// events.tsv or the stall's bound, or logged the opened line's event nowhere, its row goes red.
func TestWatchSaysOpenedAsTheBoardStands(t *testing.T) {
	const (
		code     = "---\nstatus: ready\nkind: code\nepic: fin\nrepo: svc\n---\n"
		lead     = "---\nstatus: ready\nkind: lead\nepic: fin\nrepo: svc\n---\n"
		finished = "o/svc #3 story/y checks finished on aaaaaaa\n"
	)
	for _, c := range []struct {
		name, story, file, text string
		want                    string // how stdout starts; "" is no line at all
	}{
		{"an agent's story", code, "", "", "o/svc #3 story/y opened\n"},
		{"a lead story", lead, "", "", finished},
		{"a head its review agent has reviewed", code, "proj/.swarm/reviews/y.md", "head: " + watchTestSha + "\n", finished},
		{"a head made by merging the base in", code, "proj/.swarm/events.tsv",
			"2026-12-01T00:00:00Z\tmerge\ty\t-\tbase-merged " + watchTestSha + " from bbb\n", ""},
		{"a head with no checks", lead, "no-checks", "", "o/svc #3 story/y has had no checks for "},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := watchTestSetup(t)
			writeExecutable(t, fx.root+"/bin/gh", watchTestOpenGh)
			nextTestWrite(t, fx.proj+"/docs/stories/w.md", code)
			nextTestWrite(t, fx.proj+"/docs/stories/y.md", c.story)
			if c.file != "" {
				nextTestWrite(t, fx.root+"/"+c.file, c.text)
			}
			stdout, stderr := watchTestRun(t, fx, "", "--epic", "fin")
			if !strings.HasPrefix(stdout, c.want) || (stdout == "") != (c.want == "") {
				t.Errorf("stdout = %q, want %q; stderr:\n%s", stdout, c.want, stderr)
			}
			events, _ := os.ReadFile(fx.proj + "/.swarm/events.tsv")
			logged := strings.Contains(string(events), "\tpr-opened\ty\t") && strings.Contains(string(events), "https://github.com/o/svc/pull/3")
			if opened := strings.HasSuffix(c.want, " opened\n"); logged != opened {
				t.Errorf("events.tsv has a pr-opened line: %v, want %v:\n%s", logged, opened, events)
			}
		})
	}
}

// A watch of epic fin covers svc, which its agent's story names, and neither the lead story's repo nor one
// with no clone, which it warns of. What it asks before it says epic-done does cover the lead story's
// repo. If the scope lost its agent-only rule or its warning, or the loop its heads' re-read, a story's
// epic, the epic's repos or a repo's owner/name, this goes red.
func TestWatchLoopReadsTheBoard(t *testing.T) {
	fx := watchTestSetup(t)
	t.Setenv("PATH", fx.root+"/bin:"+os.Getenv("PATH"))
	t.Setenv("WATCH_TEST_ROOT", fx.root)
	nextTestWrite(t, fx.root+"/repos/leads/.git/HEAD", "ref: refs/heads/main\n")
	nextTestWrite(t, fx.proj+"/docs/stories/g.md", "---\nstatus: ready\nkind: code\nepic: fin\nrepo: gone\n---\n")
	nextTestWrite(t, fx.proj+"/docs/stories/l.md", "---\nstatus: ready\nkind: lead\nepic: fin\nrepo: leads\n---\n")
	c, stdout, stderr := watchTestCall(fx, "--epic", "fin")
	c.ctx = context.Background()
	sc, msg := watchScopeOf(c, true)
	if want := []string{"svc"}; msg != "" || !reflect.DeepEqual(sc.names, want) {
		t.Errorf("the scope's repos = %q, %q; want %q", sc.names, msg, want)
	}
	if want := "watch: gone has no clone at " + fx.root + "/repos/gone (story g names it)"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q in it", stderr, want)
	}
	plain, _ := ghEnvHosts(fx.proj)
	l := (&watchWire{c: c, sc: sc, plain: watchHost{host: plain, ctx: c.ctx}}).loop(stdout, nil)
	if l.Rescope == nil {
		t.Error("the loop reads its heads once, not at each poll")
	}
	if got := l.StoryEpic("y"); got != "fin" {
		t.Errorf("story y's epic = %q, want fin", got)
	}
	if got, err := l.EpicNames("fin"); err != nil || !reflect.DeepEqual(got, []string{"leads", "svc"}) {
		t.Errorf("epic fin's repos = %q, %v; want leads and svc", got, err)
	}
	if got, err := l.Resolve("svc"); err != nil || got != "o/svc" {
		t.Errorf("svc = %q, %v; want o/svc", got, err)
	}
}
