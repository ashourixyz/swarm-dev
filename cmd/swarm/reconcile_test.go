package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// reconcileTestFx is one reconcile over a project outside git, whose story s is in review with one PR, with
// a gh stub on PATH.
type reconcileTestFx struct {
	proj, dieFile string
	out, err      bytes.Buffer
	c             *call
}

// reconcileTestSetup makes the fixture: gh is the body of its case over "$1 $2", and a call with no arm fails.
func reconcileTestSetup(t *testing.T, gh string, args ...string) *reconcileTestFx {
	t.Helper()
	root := t.TempDir()
	f := &reconcileTestFx{proj: filepath.Join(root, "proj"), dieFile: filepath.Join(root, "die")}
	bin := filepath.Join(root, "bin")
	for _, d := range []string{bin, f.proj + "/docs/stories", f.proj + "/.swarm/state"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	story := "---\nstatus: review\nkind: code\nprs: https://github.com/o/r/pull/1\n---\n# s\n"
	if err := os.WriteFile(f.proj+"/docs/stories/s.md", []byte(story), 0o644); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(bin, "gh"), "#!/bin/sh\ncase \"$1 $2\" in\n"+gh+"\n  *) exit 1 ;;\nesac\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(stateCallLineVar, "reconcile") // set already, so the entry sets nothing for the tests after this one
	t.Setenv(reconcileWaitVar, "")
	t.Setenv(reconcileReadWaitVar, "")
	f.c = &call{args: args, stdin: strings.NewReader(""), stdout: &f.out, stderr: &f.err, store: store.Files{}, frame: frame{
		home: root, project: f.proj, board: f.proj + "/docs", agentNameMax: "32", dieFile: f.dieFile,
		env: map[string]string{frameEnvStateDir: f.proj + "/.swarm/state", frameEnvPaneDir: f.proj + "/.swarm/panes",
			frameEnvRetiredLog: f.proj + "/.swarm/retired.tsv"},
	}}
	return f
}

// held reports whether the reconcile lock is still there.
func (f *reconcileTestFx) held() bool {
	_, err := os.Stat(f.proj + "/.swarm/reconcile.lock")
	return err == nil
}

// If a read GitHub's rate limit refused, of a PR's state, of who closed a closed one or of its comments, is
// taken for an unread one, reconcile goes on to the next read, or its line loses the reset time, this goes
// red. The line is the command's logged outcome, and the lock is freed.
func TestReconcileStopsOnARateLimitedRead(t *testing.T) {
	const (
		refused = `echo "gh: API rate limit exceeded for user ID 1. (HTTP 403)" >&2; exit 1 ;;`
		reset   = `
  "api rate_limit") echo "1797170700 2026-12-13T14:05:00Z" ;;`
		closed = `  "pr view") echo '{"state":"CLOSED"}' ;;
`
		line = "reconcile: GitHub's rate limit refused a read of the PRs; the budget resets at 2026-12-13T14:05:00Z, so run it again after that"
	)
	for name, gh := range map[string]string{
		"a PR's state": `  "pr view") ` + refused + reset,
		"its closer":   closed + `  "api repos/o/r/issues/1") ` + refused + reset,
		"its comments": closed + `  "api repos/o/r/issues/1") echo '{"closed_by":{"login":"lead"}}' ;;
  "api --paginate") ` + refused + reset,
	} {
		t.Run(name, func(t *testing.T) {
			f := reconcileTestSetup(t, gh)
			code := reconcileCmd(f.c)
			if code != reconcileDied || f.err.String() != "swarm: "+line+"\n" || f.out.String() != "" {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, none and %q", code, f.out.String(), f.err.String(), reconcileDied, line)
			}
			if die, err := os.ReadFile(f.dieFile); err != nil || string(die) != line+"\n" {
				t.Errorf("the die file holds %q (%v); want %q", die, err, line)
			}
			if f.held() {
				t.Error("the reconcile lock is still there")
			}
		})
	}
}

// If the read of Claude Code's sessions, made before a merged story's review agent is closed, outlives a
// signal, the lock is held until that read's own 30-second bound: this goes red.
func TestReconcileSignalEndsTheSessionsRead(t *testing.T) {
	f := reconcileTestSetup(t, "")
	writeExecutable(t, filepath.Join(f.c.frame.home, "bin", "claude"), "#!/bin/sh\nexec sleep 60\n")
	ctx, stop := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer stop()
	f.c.ctx = ctx
	names, err := freeNameDeps(f.c)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, ok := names.Sessions(); ok || time.Since(start) > freeNameWait/2 {
		t.Errorf("the sessions read ended %s after the signal, ok %v; want it ended at once, with no list", time.Since(start), ok)
	}
}

// If a signal kills a read's git and not what git started, a fetch's ssh runs on after the lock is freed,
// beside the next reconcile: this goes red. The stub git starts a sleep and waits on it.
func TestReconcileSignalEndsAllAGitStarted(t *testing.T) {
	f := reconcileTestSetup(t, "")
	pidFile := filepath.Join(t.TempDir(), "pid")
	writeExecutable(t, filepath.Join(f.c.frame.home, "bin", "git"), "#!/bin/sh\nsleep 60 &\necho $! > "+pidFile+".new; mv "+pidFile+".new "+pidFile+"\nwait\n")
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	r := &reconcileRun{call: f.c, closes: f.c, ctx: ctx}
	f.c.frame.boardInRepo = true
	board, err := r.board()
	if err != nil {
		t.Fatal(err)
	}
	var pid int
	go func() {
		defer stop()
		for range 200 {
			if b, err := os.ReadFile(pidFile); err == nil {
				pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
	func() {
		defer func() {
			if p := recover(); p != any(errReconcileStopped) {
				t.Errorf("the cut read gave %v; want it to end the run", p)
			}
		}()
		board.HasUpstream()
	}()
	alive := true
	for i := 0; alive && i < 100; i++ {
		time.Sleep(50 * time.Millisecond)
		alive = f.c.store.Alive(pid)
	}
	if pid == 0 || alive {
		t.Errorf("git's child %d still runs after the signal", pid)
	}
}

// If reconcile takes a --pid that is no process id, or a wait that is no whole number, it would wait on
// nothing or for ever: this goes red.
func TestReconcileRefusesABadPidOrWait(t *testing.T) {
	for _, tc := range []struct {
		name, env, value string
		args             []string
		code             int
		want             string
	}{
		{"a word for a pid", "", "", []string{"--pid", "x"}, exitUsage, "swarm: reconcile: --pid takes a process id, not 'x'\n"},
		{"pid 0", "", "", []string{"--pid", "0"}, exitUsage, "swarm: reconcile: --pid takes a process id, not '0'\n"},
		{"a lock wait", reconcileWaitVar, "soon", nil, reconcileDied, "swarm: reconcile: SWARM_RECONCILE_WAIT is a whole number of seconds from 0 up to 86400, not 'soon'\n"},
		{"a read wait of 0", reconcileReadWaitVar, "0", nil, reconcileDied, "swarm: reconcile: SWARM_RECONCILE_READ_WAIT is a whole number of seconds from 1 up to 86400, not '0'\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := reconcileTestSetup(t, "", tc.args...)
			if tc.env != "" {
				t.Setenv(tc.env, tc.value)
			}
			if code := reconcileCmd(f.c); code != tc.code || f.err.String() != tc.want {
				t.Errorf("exit %d, stderr %q; want %d, %q", code, f.err.String(), tc.code, tc.want)
			}
		})
	}
}

// If _has-upstream says yes for a board outside the project's repo, or for a checkout with no upstream, or no
// for one that has it, ready_tell skips or runs its reconcile wrongly: this goes red.
func TestReconcileHasUpstream(t *testing.T) {
	for _, tc := range []struct {
		name   string
		inRepo bool
		git    string
		want   int
	}{
		{"an upstream", true, "echo 1111111111111111111111111111111111111111", 0},
		{"no upstream", true, "exit 1", 1},
		{"a board outside the repo", false, "echo 1111111111111111111111111111111111111111", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := reconcileTestSetup(t, "")
			f.c.frame.boardInRepo = tc.inRepo
			bin := t.TempDir()
			writeExecutable(t, filepath.Join(bin, "git"), "#!/bin/sh\n"+tc.git+"\n")
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			if got := reconcileHasUpstream(f.c); got != tc.want {
				t.Errorf("_has-upstream exited %d; want %d", got, tc.want)
			}
		})
	}
}

// If the waiter that closes a retired review agent's pane is given this binary's pid, or its parent's, in
// place of --pid's, it stops waiting when reconcile ends and can close the pane a merge still runs in: this
// goes red. The review agent is the one in the pane running the command, and its story's PR merged.
func TestReconcileGivesTheWaiterThePid(t *testing.T) {
	f := reconcileTestSetup(t, `  "pr view") echo '{"state":"MERGED"}' ;;`, "--pid", "4321")
	bin := filepath.Join(f.c.frame.home, "bin")
	writeExecutable(t, filepath.Join(bin, "swarm.sh"), "#!/bin/sh\necho \"$*\" >> \"$(dirname \"$0\")/calls\"\n")
	writeExecutable(t, filepath.Join(bin, "claude"), "#!/bin/sh\necho '[]'\n")
	writeExecutable(t, filepath.Join(bin, "herdr"), `#!/bin/sh
[ "$1 $2" != "agent list" ] || echo '{"result":{"agents":[{"name":"review-s","pane_id":"w:1","agent_status":"working"}]}}'
`)
	f.c.frame.agentsLog = f.proj + "/.swarm/agents.tsv"
	f.c.frame.env[agentHerdrEnv], f.c.frame.env[closePanesPaneVar] = "1", "w:1"
	f.c.frame.env[frameEnvClosingDir], f.c.frame.env[frameEnvCloseIdleSeconds] = f.proj+"/.swarm/closing", "1200"
	for name, text := range map[string]string{"agents.tsv": "2026-12-01\treview\treview-s\tclaude\tsonnet\thigh\t-\n", "state/s": "w:1 review-s\n"} {
		if err := os.WriteFile(f.proj+"/.swarm/"+name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code := reconcileCmd(f.c)
	const want = "_close-when-idle review-s w:1 4321\n"
	if calls := reconcileArmsWaiterLog(filepath.Join(bin, "calls"), want); code != 0 || !strings.Contains(calls, want) {
		t.Errorf("exit %d, swarm.sh calls %q, stderr %q; want 0 and the call %q", code, calls, f.err.String(), want)
	}
}

// If a git that gives no answer reads as a file git does not track, reconcile deletes a merged item's tracked
// file from the main checkout: this goes red. Only ls-files' own exit for an untracked file may say so.
func TestReconcileDeletesOnlyAFileGitSaysIsUntracked(t *testing.T) {
	for exit, want := range map[string]bool{"0": true, "1": false, "128": true} {
		f := reconcileTestSetup(t, "")
		bin := t.TempDir()
		writeExecutable(t, filepath.Join(bin, "git"), "#!/bin/sh\nexit "+exit+"\n")
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		board, err := (&reconcileRun{call: f.c, closes: f.c, ctx: context.Background()}).board()
		if err != nil {
			t.Fatal(err)
		}
		if got := board.Tracked(f.proj + "/docs/stories/s.md"); got != want {
			t.Errorf("git ls-files exited %s: tracked = %v; want %v", exit, got, want)
		}
	}
}
