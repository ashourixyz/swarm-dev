package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// mergeTestFixture is the child the signal tests run: the merge entry's steps (mergeRun) on a --board
// PR, every step before the branch a stub that passes, the branch (the queue's with queue, else the
// direct one) and the refusal path real, under merge's own catch. It prints `code <exit> <die line>`.
const mergeTestFixture = "merge-test-fixture"

// mergeTestHead is the PR's head, and mergeTestURL the PR.
const (
	mergeTestHead = "abcdef1234567890abcdef1234567890abcdef12"
	mergeTestURL  = "https://github.com/o/r/pull/7"
)

// mergeTestGh is the gh the child runs: each call logged to $MERGE_TEST_LOG. A PR read answers it is
// open at the head; the enqueue succeeds; the queue's read answers the PR waits in the queue; the
// stop's two steps answer done, and log whether each leads a process group; and the direct merge hangs (exec, so a kill ends it) for the test's
// TERM.
const mergeTestGh = `#!/bin/sh
echo "$*" >> "$MERGE_TEST_LOG"
case "$*" in
*disablePullRequestAutoMerge*|*dequeuePullRequest*)
  [ "$(($(ps -o pgid= -p $$)))" -ne $$ ] || echo "own group" >> "$MERGE_TEST_LOG"
  echo '{}' ;;
"api graphql"*) echo '{"data": {"repository": {"pullRequest": {"id": "PR_1", "state": "OPEN", "headRefOid": "` + mergeTestHead + `", "isInMergeQueue": true}}}}' ;;
"pr view"*"--jq"*) echo ` + mergeTestHead + ` ;;
"pr view"*) echo '{"state": "OPEN", "mergeCommit": null}' ;;
"pr merge"*"--auto"*) ;;
"pr merge"*) exec sleep 30 ;;
esac
`

func init() {
	register(mergeTestFixture, entry{needsFrame: true, fixture: true, run: mergeTestFixtureRun})
}

// mergeTestFixtureRun runs merge.Run on `--board <url>` with the stub steps, the branch as c.args[0] names.
func mergeTestFixtureRun(c *call) int {
	m := newMergeRun(c)
	ctx, catch, stop := signalsMergeCatch(context.Background(), m.freeLock, os.Exit)
	defer stop()
	m.catch, c.ctx = catch, ctx
	queue := len(c.args) > 0 && c.args[0] == "queue"
	s := m.steps()
	s.Merge, s.MergeAdmin = "", ""
	s.Start = func(context.Context) (bool, string, string, string) {
		m.pr = merge.RoutePR{Head: mergeTestHead, Base: "main", Changed: "1", HeadRef: "-"}
		m.head = mergeTestHead
		return false, mergeTestHead, "main", ""
	}
	s.Item = func(context.Context) (string, string) { return mergeTestURL, "" }
	pass := func(context.Context) (string, string, string) { return "", "", "" }
	s.EpicGuard = func(context.Context) string { return "" }
	s.HeadCheck = s.EpicGuard
	s.DroppedHold, s.BoardCosts = pass, pass
	s.CostsNote, s.BoardReady = func(context.Context) {}, func(context.Context) {}
	s.Methods = func(context.Context) (string, int) { m.method = "squash"; return "squash", 0 }
	s.QueueRead = func(context.Context) (string, int) {
		if m.queued = queue; queue {
			return mergeQueueYes, 0
		}
		return "no", 0
	}
	s.Draft = func(context.Context) (string, bool) { return "", true }
	code, die := merge.Run(ctx, []string{merge.RouteBoard, mergeTestURL}, s)
	_, _ = fmt.Fprintln(c.stdout, "code", code, die)
	return code
}

// mergeTestChild is one run of the fixture in a project of its own, its gh the stub.
type mergeTestChild struct {
	t              *testing.T
	cmd            *exec.Cmd
	project, log   string
	stdout, stderr bytes.Buffer
	exited         chan struct{}
}

// startMergeTestChild starts the fixture for branch (queue or direct).
func startMergeTestChild(t *testing.T, branch string) *mergeTestChild {
	t.Helper()
	dir := t.TempDir()
	m := &mergeTestChild{t: t, project: filepath.Join(dir, "p"), log: filepath.Join(dir, "gh.log"), exited: make(chan struct{})}
	bin := filepath.Join(dir, "bin")
	for _, d := range []string{filepath.Join(m.project, ".swarm"), filepath.Join(m.project, "docs"), bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, filepath.Join(bin, "gh"), mergeTestGh)
	m.cmd = exec.Command(os.Args[0], mergeTestFixture, branch)
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARMDEV_") || strings.HasPrefix(kv, "PATH=") || strings.HasPrefix(kv, "SWARM_MERGE")
	})
	m.cmd.Env = append(base, runMainEnv+"=1", "PATH="+bin+":/usr/bin:/bin", "MERGE_TEST_LOG="+m.log,
		"SWARMDEV_PROJECT="+m.project, "SWARMDEV_BOARD="+filepath.Join(m.project, "docs"), "SWARMDEV_HOME="+dir,
		"SWARMDEV_EVENTS_LOG="+filepath.Join(m.project, ".swarm", "events.tsv"),
		"SWARM_MERGE_POLL=0.05", "SWARM_MERGE_CI_SECONDS=600", "SWARM_MERGE_READ_WAIT=0")
	m.cmd.Stdout, m.cmd.Stderr = &m.stdout, &m.stderr
	if err := m.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = m.cmd.Wait() // its exit is read from ProcessState
		close(m.exited)
	}()
	t.Cleanup(func() {
		_ = m.cmd.Process.Kill()
		<-m.exited
	})
	return m
}

// waitCall waits for the stub to log a call holding want, then sends the child TERM.
func (m *mergeTestChild) termAt(want string) {
	m.t.Helper()
	for until := time.Now().Add(childWait); ; {
		if b, _ := os.ReadFile(m.log); strings.Contains(string(b), want) {
			break
		}
		select {
		case <-m.exited:
			m.t.Fatalf("the child ended before gh %s: %s, stdout %q, stderr %q", want, m.cmd.ProcessState, m.stdout.String(), m.stderr.String())
		case <-time.After(readPoll):
		}
		if time.Now().After(until) {
			m.t.Fatalf("the child made no gh %s in %s", want, childWait)
		}
	}
	if err := m.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		m.t.Fatal(err)
	}
	select {
	case <-m.exited:
	case <-time.After(childWait):
		m.t.Fatalf("the child did not end in %s after the TERM", childWait)
	}
}

// lockGone says the run left no merge lock.
func (m *mergeTestChild) lockGone() bool {
	_, err := os.Stat(filepath.Join(m.project, ".swarm", "merge-o-r-main.lock"))
	return os.IsNotExist(err)
}

// events is the project's events.tsv, "" when it is not there.
func (m *mergeTestChild) events() string {
	b, _ := os.ReadFile(filepath.Join(m.project, ".swarm", "events.tsv"))
	return string(b)
}

// If the catch ended merge at once on a TERM in the merge queue's wait, the PR would be left to merge
// unwatched; if merge did not refuse naming the signal, or left its lock, the next merge would wait on
// it or misread the end: this goes red. So it does if a call that stops the PR runs in merge's own process
// group, where a Ctrl-C sent while it runs would cut it.
func TestMergeTERMInTheQueueStopsThePR(t *testing.T) {
	t.Parallel()
	m := startMergeTestChild(t, "queue")
	m.termAt("api graphql")
	why := "unconfirmed (stopped by SIGTERM): #7 did not merge; auto-merge is off and it is out of the merge queue"
	if code := m.cmd.ProcessState.ExitCode(); code != runRefusedTest || !strings.Contains(m.stdout.String(), "code 1 merge: "+why) {
		t.Errorf("after a TERM in the queue: %s, stdout %q, stderr %q; want exit 1 and merge: %s", m.cmd.ProcessState, m.stdout.String(), m.stderr.String(), why)
	}
	log, _ := os.ReadFile(m.log)
	if !strings.Contains(string(log), "disablePullRequestAutoMerge") || !strings.Contains(string(log), "dequeuePullRequest") {
		t.Errorf("gh logged %q; want auto-merge turned off and the PR taken out of the queue", log)
	}
	if strings.Count(string(log), "own group") != 2 {
		t.Errorf("gh logged %q; want both of those calls in a process group of their own", log)
	}
	if ev := m.events(); !strings.Contains(ev, "\tmerge\t"+mergeTestURL+"\t") || !strings.HasSuffix(ev, "\t"+why+"\n") {
		t.Errorf("events.tsv holds %q; want the refusal under %s", m.events(), mergeTestURL)
	}
	if !m.lockGone() {
		t.Error("the merge lock is still there after the TERM")
	}
}

// runRefusedTest is a refusal's exit, written out here so a change to merge's goes red.
const runRefusedTest = 1

// If a TERM while merge holds the direct path's lock left the lock, every later merge into the base
// would wait on it; if it went on to log a refusal, or exited as anything but the signal's 128+N, it
// would not end as bash's EXIT trap ended it: this goes red.
func TestMergeTERMUnderTheDirectLockFreesIt(t *testing.T) {
	t.Parallel()
	m := startMergeTestChild(t, "direct")
	m.termAt("pr merge 7 --repo o/r --squash")
	if code := m.cmd.ProcessState.ExitCode(); code != 143 {
		t.Errorf("after a TERM under the lock: %s, stdout %q, stderr %q; want exit 143", m.cmd.ProcessState, m.stdout.String(), m.stderr.String())
	}
	if !m.lockGone() {
		t.Error("the merge lock is still there after the TERM")
	}
	if strings.Contains(m.events(), "\tmerge\t") {
		t.Errorf("events.tsv holds %q; want no merge line once the TERM came", m.events())
	}
}

// If merge stopped handing ci_gate main the SWARM_MERGE_POLL and SWARM_MERGE_POLL_MAX it was given,
// or scaled them, or gave none as bash's scaled 20 and 120, a test's quick wait would run at full
// length and the wait's cap would be lost: this goes red.
func TestMergeHandsTheWaitItsPolls(t *testing.T) {
	for _, name := range []string{stateCallLineVar, nextGhCache, nextGhFresh, mergePollVar, mergePollMaxVar, "SWARM_SLEEP_SCALE"} {
		t.Setenv(name, "")
	}
	c := &call{frame: frame{project: t.TempDir()}, store: store.Files{}}
	t.Setenv(mergePollVar, "0.2")
	t.Setenv(mergePollMaxVar, "0.4")
	if pr := newMergeRun(c).afterPR("o", false); pr.Poll != "0.2" || pr.PollMax != "0.4" {
		t.Errorf("with the polls set: poll %q, its most %q; want 0.2 and 0.4", pr.Poll, pr.PollMax)
	}
	t.Setenv(mergePollVar, "")
	t.Setenv(mergePollMaxVar, "")
	if pr := newMergeRun(c).afterPR("o", false); pr.Poll != "20.000" || pr.PollMax != "120.000" {
		t.Errorf("with none set: poll %q, its most %q; want 20.000 and 120.000, as bash's scaled prints them", pr.Poll, pr.PollMax)
	}
}

// If the merge queue's hold outlived the wait that stops the PR, a TERM during a requeue's reads or
// its wait for another merge's lock would wait out the whole lock wait (900 s) with every later signal
// dropped, where bash's queue_flake ran with queue_merge's traps gone and died on it: this goes red.
// A take that gets the lock on --board holds again, as its enqueue comes next.
func TestMergeQueueHoldEndsAtTheRequeue(t *testing.T) {
	c := &call{frame: frame{project: t.TempDir()}, store: store.Files{}, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	m := &mergeRun{c: c, catch: &signalsMerge{}, a: merge.RouteArgs{Only: merge.RouteBoard, Repo: "o/r", N: "7"},
		pr: merge.RoutePR{Base: "main"}, since: mergeWaiterNoStart}
	s := m.queueSteps(context.Background(), merge.Deps{})
	m.catch.Hold(true)
	s.BoardPaths()
	if m.catch.held {
		t.Error("the requeue's read of the board's paths left the hold on")
	}
	m.catch.Hold(true)
	lock, _, _, why := s.Take("o/r", "main")
	if lock == "" || why != "" || !m.catch.held {
		t.Errorf("a take on --board: lock %q, refusal %q, held %v; want the lock, no refusal, and the hold on", lock, why, m.catch.held)
	}
	s.Free(lock)
}

// If mergeFrontUnlisted took a folder or an item it could not read as one that lists nothing, an
// --asked-file run would merge a PR a story may list. Each row's mode is put on one path of a board that
// lists nothing, and want is what the refusal names after "cannot read ", "" for a PR that may go on.
func TestMergeFrontUnlisted(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a folder of mode 000")
	}
	const state = ".swarm/board-state"
	for _, c := range []struct {
		name, path string
		mode       os.FileMode
		want       string
	}{
		{"a board that reads", "docs/stories", 0o700, ""},
		{"no state folder", state, 0, ""},
		{"stories/ cannot be opened", "docs/stories", 0, "docs/stories,"},
		{"epics/ lists, but its items cannot be reached", "docs/epics", 0o400, "docs/epics,"},
		{"the stories' state cannot be opened", state + "/stories", 0, state + "/stories,"},
		{"the state's folder cannot be searched", state, 0o600, state + "/stories,"},
		{"an epic cannot be read", "docs/epics/e.md", 0, "docs/epics/e.md ("},
	} {
		proj := leadBoard(t, "")
		p := filepath.Join(proj, c.path)
		if strings.HasPrefix(c.path, state) && c.want != "" {
			if err := os.MkdirAll(filepath.Join(proj, state, "stories"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := os.Stat(p); err == nil {
			if err := os.Chmod(p, c.mode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(p, 0o700) }) // so TempDir can remove it
		}
		m := &mergeRun{c: &call{store: store.Files{}, frame: frame{project: proj, board: proj + "/docs"}},
			a: merge.RouteArgs{URL: leadPRURL}, pr: merge.RoutePR{HeadRef: "lead/x"}}
		got := m.mergeFrontUnlisted()
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, "cannot read "+proj+"/"+c.want) {
			t.Errorf("%s: %q; want one that names %q", c.name, got, c.want)
		}
	}
}

// mergeSuperseded is a project whose lead file says sess-b, pid 4343, superseded sess-a, with stubs of gh
// and ps that log each call. gh also logs the claims there as it runs, then fails, which ends the merge.
type mergeSuperseded struct {
	project, bin, calls string
}

func newMergeSuperseded(t *testing.T, rows, ps string) mergeSuperseded {
	t.Helper()
	dir := t.TempDir()
	f := mergeSuperseded{project: filepath.Join(dir, "p"), bin: filepath.Join(dir, "bin"), calls: filepath.Join(dir, "calls")}
	nextTestWrite(t, filepath.Join(f.project, ".swarm", "lead", "leads.tsv"), rows)
	nextTestWrite(t, filepath.Join(f.project, "docs", "stories", "README.md"), "# Stories\n")
	if err := os.MkdirAll(f.bin, 0o755); err != nil {
		t.Fatal(err)
	}
	logged := "#!/bin/sh\necho \"$(basename \"$0\") $1\" >> '" + f.calls + "'\n"
	writeExecutable(t, filepath.Join(f.bin, "gh"), logged+
		"(cd '"+f.project+"/"+mergeWaiterDir+"' && find . -type f | sed 's/^/claim /') >> '"+f.calls+"'\nexit 1\n")
	writeExecutable(t, filepath.Join(f.bin, "ps"), logged+ps+"\n")
	return f
}

// run is the merge entry on args, outside herdr, as the session id with CLAUDE_PID pid: its exit, stdout,
// stderr, the calls the stubs logged and events.tsv's lines from their command on (command, target, the
// pane, - for none, then the outcome).
func (f mergeSuperseded) run(t *testing.T, id, pid string, args ...string) (code int, stdout, stderr, calls, events string) {
	t.Helper()
	code, stdout, stderr = runMain(t, []string{"PATH=" + f.bin + ":/usr/bin:/bin", "HERDR_ENV=", "HERDR_PANE_ID=", "SWARM_FORBID_PROJECT=",
		"CLAUDE_CODE_SESSION_ID=" + id, "CLAUDE_PID=" + pid, "SWARMDEV_PROJECT=" + f.project,
		"SWARMDEV_BOARD=" + filepath.Join(f.project, "docs"), "SWARMDEV_HOME=" + filepath.Dir(f.project),
		"SWARMDEV_STATE_DIR=" + filepath.Join(f.project, ".swarm", "state")}, "", append([]string{mergeName}, args...)...)
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(b)
	}
	for l := range strings.Lines(read(filepath.Join(f.project, ".swarm", "events.tsv"))) {
		if at := strings.Index(l, "\tmerge\t"); at >= 0 {
			l = l[at+1:]
		}
		events += l
	}
	return code, stdout, stderr, read(f.calls), events
}

// If a superseded lead's merge went on on any route, claimed the PR, ran gh or ps, or logged anything but
// its one refusal, its route goes red. merge_front.go's routeDeps not setting Superseded turns all four red.
func TestMergeSuperseded(t *testing.T) {
	for _, flag := range []string{"", merge.RouteBoard, merge.LeadFlag, merge.RouteRelease} {
		t.Run("route "+flag, func(t *testing.T) {
			t.Parallel()
			f := newMergeSuperseded(t, nextLeadTestRows, "exit 1")
			args := []string{mergeTestURL}
			if flag != "" {
				args = append([]string{flag}, args...)
			}
			code, stdout, stderr, calls, events := f.run(t, "sess-a", "999", args...)
			if code != runRefusedTest || stdout != "" || stderr != "swarm: merge: "+nextLeadTestLine+"\n" {
				t.Errorf("exit %d, stdout %q, stderr %q; want 1 and only swarm: merge: %s", code, stdout, stderr, nextLeadTestLine)
			}
			if want := "merge\t" + mergeTestURL + "\t-\t" + nextLeadTestLine + "\n"; events != want || calls != "" {
				t.Errorf("events.tsv holds %q, calls %q; want %q and no call", events, calls, want)
			}
			if _, err := os.Stat(filepath.Join(f.project, mergeWaiterDir)); !os.IsNotExist(err) {
				t.Errorf("%s is there (%v); want no claim", mergeWaiterDir, err)
			}
		})
	}
}

// If the check refused the lead, its process under an old id with a ps that answers or fails, or a session
// the file does not mark, or if a lead file that cannot be read stopped the merge or did not warn once in
// merge's name, a row goes red: each merge claims the PR, then reads it through gh.
func TestMergeNotSuperseded(t *testing.T) {
	const lead = "echo ' 4343 " + nextLeadTestStartB + "'"
	for _, tc := range []struct{ name, rows, ps, id, pid, psCall, warn string }{
		{"the lead", nextLeadTestRows, lead, "sess-b", "4343", "", ""},
		{"the lead's process under its old id", nextLeadTestRows, lead, "sess-a", "4343", "ps -A\n", ""},
		{"the lead's process, a ps that fails", nextLeadTestRows, "exit 1", "sess-a", "4343", "ps -A\n", ""},
		{"an id not marked", nextLeadTestRows, lead, "sess-c", "999", "", ""},
		{"a lead file that cannot be read", "claim\tsess-a\tbad\t-\t2026-12-13T10:00:00Z\n", lead, "sess-a", "999", "",
			"warning: merge does not check for a superseded session, as the lead file cannot be read: <p>/.swarm/lead/leads.tsv: line 1: pid \"bad\" is not a number\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newMergeSuperseded(t, tc.rows, tc.ps)
			code, stdout, stderr, calls, events := f.run(t, tc.id, tc.pid, mergeTestURL)
			want := "gh cannot read " + mergeTestURL
			stderr = strings.ReplaceAll(stderr, f.project, "<p>")
			if code != runRefusedTest || stdout != "" || stderr != tc.warn+"swarm: merge: "+want+"\n" {
				t.Errorf("exit %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, tc.warn+"swarm: merge: "+want+"\n")
			}
			if wantCalls := tc.psCall + "gh pr\nclaim ./o/r/7\n"; calls != wantCalls || events != "merge\t"+mergeTestURL+"\t-\t"+want+"\n" {
				t.Errorf("calls %q, events.tsv %q; want %q and one line, %s", calls, events, wantCalls, want)
			}
		})
	}
}
