package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// stubSwarm is a bin/swarm.sh that records what it was given, one line each: every argument in
// brackets (so an empty one shows), stdin, the cwd, SWARM_PROJECT and SWARM_GH_VIA. Then it writes one
// line to stdout and one to stderr, and exits 7.
const stubSwarm = `#!/usr/bin/env bash
{
  for a in "$@"; do printf 'arg [%s]\n' "$a"; done
  printf 'stdin [%s]\n' "$(cat)"
  printf 'cwd [%s]\n' "$(pwd -P)"
  printf 'project [%s]\n' "${SWARM_PROJECT-unset}"
  printf 'via [%s]\n' "${SWARM_GH_VIA-unset}"
} > "$(dirname "$0")/record"
echo "the stub's stdout"
echo "the stub's stderr" >&2
exit 7
`

// stubHome makes a plugin root whose bin/swarm.sh is stubSwarm, and returns it.
func stubHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "bin", "swarm.sh"), []byte(stubSwarm), 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

// withHome is the handoff with SWARMDEV_HOME set to home.
func withHome(home string) []string {
	env := handoff()
	for i, kv := range env {
		if strings.HasPrefix(kv, envHome+"=") {
			env[i] = envHome + "=" + home
		}
	}
	return env
}

// If the bridge drops, reorders or joins an argument (the empty last one too), loses stdin, mixes the
// two streams, changes the exit code, sets no SWARM_PROJECT or leaves a stale one, drops SWARM_GH_VIA
// or runs from another cwd, this goes red.
func TestBridgeHandsTheFormToSwarmSh(t *testing.T) {
	home := stubHome(t)
	cwd := t.TempDir()
	t.Chdir(cwd)
	t.Setenv("SWARM_GH_VIA", "swarm.sh wrapper-fixture")
	t.Setenv("SWARM_PROJECT", "/a/stale/project")
	var out, errs bytes.Buffer
	c := bridgeCall(home, &out)
	c.stdin, c.stderr = strings.NewReader("in one\nin two\n"), &errs
	if code := c.swarm(c.stdout, "_name", "a", "b c", ""); code != 7 || out.String() != "the stub's stdout\n" || errs.String() != "the stub's stderr\n" {
		t.Errorf("the nested run: code %d, stdout %q, stderr %q; want 7, %q, %q",
			code, &out, &errs, "the stub's stdout\n", "the stub's stderr\n")
	}
	realCwd, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"arg [_name]", "arg [a]", "arg [b c]", "arg []",
		"stdin [in one\nin two]",
		"cwd [" + realCwd + "]",
		"project [/proj]",
		"via [swarm.sh wrapper-fixture]",
	}, "\n") + "\n"
	got, err := os.ReadFile(filepath.Join(home, "bin", "record"))
	if err != nil || string(got) != want {
		t.Errorf("the stub was given:\n%s(%v)\nwant:\n%s", got, err, want)
	}
}

// If the bridge runs with no plugin root, it would run a bin/swarm.sh relative to the cwd; this goes
// red when it does anything but refuse.
func TestBridgeRefusesWithNoHome(t *testing.T) {
	cwd := stubHome(t)
	t.Chdir(cwd)
	var out, errs bytes.Buffer
	c := bridgeCall("", &out)
	c.stderr = &errs
	code := c.swarm(c.stdout, "_board-rel")
	want := "swarm: _board-rel: the frame names no plugin root (SWARMDEV_HOME), so there is no swarm.sh to run\n"
	if code != exitUsage || out.Len() != 0 || errs.String() != want {
		t.Errorf("no home: code %d, stdout %q, stderr %q; want %d, nothing, %q", code, &out, &errs, exitUsage, want)
	}
	if _, err := os.Stat(filepath.Join(cwd, "bin", "record")); err == nil {
		t.Errorf("no home: the cwd's bin/swarm.sh ran")
	}
}

// bridgeSleepy is a bin/swarm.sh that starts a child that sleeps a minute, writes the child's pid to
// child and then its own to pid, beside it under bin/, and sleeps a minute itself. Run as _deaf, it
// and its child ignore TERM, so the group TERM bridgeWithin sends first ends neither: only its KILL does.
const bridgeSleepy = `#!/usr/bin/env bash
[[ "$1" != _deaf ]] || trap '' TERM
d="$(dirname "$0")"
sleep 60 &
echo "$!" > "$d/child"
echo "$$" > "$d/pid"
sleep 60
`

// bridgeCall is a call whose frame names home as the plugin root, with stdout out and stderr dropped.
func bridgeCall(home string, out io.Writer) *call {
	return &call{stdin: strings.NewReader(""), stdout: out, stderr: io.Discard, frame: frame{home: home, project: "/proj"}}
}

// bridgeAlive reports whether process pid still runs: a signal 0 that does not find it gone.
func bridgeAlive(pid int) bool {
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

// bridgeSleepyRun runs bridgeSleepy's form through bridgeFor with left, and gives its exit code, how
// long bridgeFor took, and the pids the stub wrote: its own, then its child's. A pid still running when
// the test ends is killed then, so a failed run leaves no sleep behind.
func bridgeSleepyRun(t *testing.T, form string, left time.Duration) (int, time.Duration, map[string]int) {
	t.Helper()
	home := stubHome(t)
	if err := os.WriteFile(filepath.Join(home, "bin", "swarm.sh"), []byte(bridgeSleepy), 0o755); err != nil {
		t.Fatal(err)
	}
	out := &bytes.Buffer{}
	start := time.Now()
	code := bridgeCall(home, out).bridgeFor(left, out, form)
	took := time.Since(start)
	pids := map[string]int{}
	for _, f := range []string{"pid", "child"} {
		data, err := os.ReadFile(filepath.Join(home, "bin", f))
		if err != nil {
			t.Fatalf("the stub wrote no %s before its bound of %v: %v", f, left, err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			t.Fatalf("the stub's %s: %v", f, err)
		}
		pids[f] = pid
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	}
	return code, took, pids
}

// If bridgeFor kills bash alone at its bound, sends the group no KILL after its TERM, or kills
// nothing, the child bash started lives on, and this goes red; so it does when the run is not cut (an
// exit other than bridgeCutExit).
func TestBridgeForKillsTheGroupAtTheBound(t *testing.T) {
	code, _, pids := bridgeSleepyRun(t, "_deaf", bridgeFloor)
	if code != bridgeCutExit {
		t.Errorf("the sleeping form exited %d; want %d, cut at its bound", code, bridgeCutExit)
	}
	// A child the kill orphaned is reaped by init, which may take a moment.
	until := time.Now().Add(3 * time.Second)
	for _, f := range []string{"pid", "child"} {
		for bridgeAlive(pids[f]) && time.Now().Before(until) {
			time.Sleep(10 * time.Millisecond)
		}
		if bridgeAlive(pids[f]) {
			t.Errorf("the stub's %s (pid %d) still runs after the bound", f, pids[f])
		}
	}
}

// If bridgeFor cuts a run with under a second left before that second has passed, or gives no cut,
// this goes red.
func TestBridgeForGivesASecondAtLeast(t *testing.T) {
	code, took, _ := bridgeSleepyRun(t, "_sleepy", 400*time.Millisecond)
	if code != bridgeCutExit || took < bridgeFloor {
		t.Errorf("0.4 s left: exit %d after %v; want %d after %v at least", code, took, bridgeCutExit, bridgeFloor)
	}
}

// If bridgeFor starts bash with no time left, or under a context of the call's that has already ended,
// the stub writes its record, and this goes red.
func TestBridgeForStartsNothingPastTheBound(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	for name, tc := range map[string]struct {
		left time.Duration
		ctx  context.Context
	}{
		"no time left":            {left: 0},
		"a bound already past":    {left: -time.Second},
		"the call's context over": {left: time.Hour, ctx: ended},
	} {
		home := stubHome(t)
		out := &bytes.Buffer{}
		c := bridgeCall(home, out)
		c.ctx = tc.ctx
		if code := c.bridgeFor(tc.left, out, "_board-rel"); code != bridgeCutExit || out.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q; want %d and nothing", name, code, out, bridgeCutExit)
		}
		if _, err := os.Stat(filepath.Join(home, "bin", "record")); err == nil {
			t.Errorf("%s: the stub ran", name)
		}
	}
}

// bridgeStub makes a plugin root whose bin/swarm.sh is script, and returns the root.
func bridgeStub(t *testing.T, script string) string {
	t.Helper()
	home := stubHome(t)
	if err := os.WriteFile(filepath.Join(home, "bin", "swarm.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

// bridgeTellStub records its arguments and the variables a tell's bridge runs set or drop, writes two
// swarm: lines with a plain one between on stderr, and exits 3.
const bridgeTellStub = `#!/usr/bin/env bash
{
  for a in "$@"; do printf 'arg [%s]\n' "$a"; done
  printf 'pane [%s]\n' "${TELL_PANE-unset}"
  printf 'herdr [%s]\n' "${UPGRADE_HERDR-unset}"
  printf 'queued [%s]\n' "${SWARM_TELL_QUEUED-unset}"
  printf 'project [%s]\n' "${SWARM_PROJECT-unset}"
} > "$(dirname "$0")/record"
echo "swarm: an earlier line" >&2
echo "a plain line" >&2
echo "swarm: the rule's die" >&2
exit 3
`

// bridgeTellVars are the variables a tell's bridged rule gets and the one it loses.
var bridgeTellVars = bridgeVars{
	set:   []string{"TELL_PANE=w1:p2", "UPGRADE_HERDR={\"agents\": []}"},
	unset: []string{"SWARM_TELL_QUEUED"},
}

// If bridgeWith's run drops a set variable, keeps the removed one, swallows stderr, or bridgeLast
// gives another line than the last swarm: one or another exit, this goes red.
func TestBridgeLastPassesTheVariablesAndTheDie(t *testing.T) {
	home := bridgeStub(t, bridgeTellStub)
	t.Setenv("SWARM_TELL_QUEUED", "w1:p2 review-x 1.2")
	errs := &bytes.Buffer{}
	c := bridgeCall(home, io.Discard)
	c.stderr = errs
	code, why := c.bridgeWith(bridgeTellVars).bridgeLast(func(c *call) int { return c.swarm(c.stdout, "_tell-rule", "a b") })
	if code != 3 || why != "the rule's die" {
		t.Errorf("bridgeLast gave %d, %q; want 3, %q", code, why, "the rule's die")
	}
	wantErr := "swarm: an earlier line\na plain line\nswarm: the rule's die\n"
	if errs.String() != wantErr {
		t.Errorf("stderr %q; want it passed through: %q", errs, wantErr)
	}
	want := "arg [_tell-rule]\narg [a b]\npane [w1:p2]\nherdr [{\"agents\": []}]\nqueued [unset]\nproject [/proj]\n"
	if got, err := os.ReadFile(filepath.Join(home, "bin", "record")); err != nil || string(got) != want {
		t.Errorf("the stub was given:\n%s(%v)\nwant:\n%s", got, err, want)
	}
	if len(c.bridgeEnv) != 0 || len(c.bridgeUnset) != 0 {
		t.Errorf("bridgeWith changed the call: %q, %q", c.bridgeEnv, c.bridgeUnset)
	}
}

// If bridgeLast under the bounded form waits past its bound, or loses the swarm: line bash wrote
// before the cut, this goes red.
func TestBridgeLastIsCutAtTheBound(t *testing.T) {
	home := bridgeStub(t, "#!/usr/bin/env bash\necho 'swarm: before the cut' >&2\nexec sleep 60\n")
	c := bridgeCall(home, io.Discard)
	start := time.Now()
	code, why := c.bridgeLast(func(c *call) int { return c.bridgeFor(bridgeFloor, c.stdout, "_slow") })
	if took := time.Since(start); code != bridgeCutExit || took > bridgeFloor+bridgeGrace+time.Second {
		t.Errorf("the bounded form gave %d after %v; want %d by %v", code, took, bridgeCutExit, bridgeFloor+bridgeGrace)
	}
	if why != "before the cut" {
		t.Errorf("bridgeLast's line %q; want %q", why, "before the cut")
	}
}

// If bridgeStart waits for its run, or the run dies with it or of an INT or a QUIT, or gets another form or
// project, this goes red.
func TestBridgeStartDoesNotWait(t *testing.T) {
	home := bridgeStub(t, `#!/usr/bin/env bash
d="$(dirname "$0")"
printf '%s|%s|%s\n' "$1" "$2" "${SWARM_PROJECT-unset}" > "$d/record"
kill -INT $$; kill -QUIT $$
sleep 5
echo done > "$d/after"
`)
	start := time.Now()
	pid, err := bridgeCall(home, io.Discard).bridgeStart(bridgeDetach{}, "_tell-queue-check", "review-x")
	if took := time.Since(start); err != nil || pid <= 0 || took > 2*time.Second {
		t.Fatalf("bridgeStart gave pid %d, %v after %v; want a pid at once", pid, err, took)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	after := filepath.Join(home, "bin", "after")
	for until := time.Now().Add(10 * time.Second); time.Now().Before(until); time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(after); err == nil {
			break
		}
	}
	if got, err := os.ReadFile(after); err != nil || string(got) != "done\n" {
		t.Errorf("the detached run wrote %q, %v after its sleep; want done", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(home, "bin", "record")); err != nil || string(got) != "_tell-queue-check|review-x|/proj\n" {
		t.Errorf("the detached run was given %q, %v", got, err)
	}
}

// bridgeSid is process pid's session id, as getsid(2) gives it: Linux's syscall has no Getsid.
func bridgeSid(pid int) (int, error) {
	sid, _, errno := syscall.Syscall(syscall.SYS_GETSID, uintptr(pid), 0, 0)
	if errno != 0 {
		return 0, errno
	}
	return int(sid), nil
}

// bridgeSessionStub writes its arguments, SWARM_START_TRY and stdin on stdout, waits for a go file
// beside it, then writes a line to stderr and one to stdout.
const bridgeSessionStub = `#!/usr/bin/env bash
d="$(dirname "$0")"
printf 'args [%s] [%s] [%s] try [%s] stdin [%s]\n' "$1" "$2" "$3" "${SWARM_START_TRY-unset}" "$(cat)"
until [[ -e "$d/go" ]]; do sleep 0.05; done
echo "the stub's stderr" >&2
echo done
`

// If the session start leaves the run in this process's session, waits for it, drops the run's own
// variables, gives it a stdin other than /dev/null, splits its two streams, or empties a file it
// should append to (or appends to one it should empty), this goes red.
func TestBridgeStartSession(t *testing.T) {
	for _, tc := range []struct {
		name    string
		replace bool
		kept    string // what is left of the file's old text
	}{{"appended", false, "old\n"}, {"replaced", true, ""}} {
		t.Run(tc.name, func(t *testing.T) {
			home := bridgeStub(t, bridgeSessionStub)
			out := filepath.Join(t.TempDir(), "review-s.restart")
			if err := os.WriteFile(out, []byte("old\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			c := bridgeCall(home, io.Discard)
			c.store = store.Files{}
			start := time.Now()
			pid, err := c.bridgeWith(bridgeVars{set: []string{"SWARM_START_TRY=2"}}).
				bridgeStart(bridgeDetach{out: out, replace: tc.replace, session: true}, "review-agent", "s", "u")
			if took := time.Since(start); err != nil || pid <= 0 || took > 2*time.Second {
				t.Fatalf("bridgeStart gave pid %d, %v after %v; want a pid at once", pid, err, took)
			}
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			if sid, err := bridgeSid(pid); err != nil || sid != pid {
				t.Errorf("the run's session is %d, %v; want its own, %d", sid, err, pid)
			}
			if err := os.WriteFile(filepath.Join(home, "bin", "go"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			want := tc.kept + "args [review-agent] [s] [u] try [2] stdin []\nthe stub's stderr\ndone\n"
			var got []byte
			for until := time.Now().Add(10 * time.Second); time.Now().Before(until); time.Sleep(50 * time.Millisecond) {
				if got, err = os.ReadFile(out); err == nil && strings.HasSuffix(string(got), "done\n") {
					break
				}
			}
			if string(got) != want {
				t.Errorf("the run's file holds %q, %v; want %q", got, err, want)
			}
		})
	}
}

// If bridgeChild loses the variables, splits stdout from stderr, reads a running child as gone, or
// gives another exit, this goes red.
func TestBridgeChildRunsAndIsWaitedOn(t *testing.T) {
	home := bridgeStub(t, `#!/usr/bin/env bash
d="$(dirname "$0")"
echo "out $1 $2 ${SWARM_TELL_QUEUED-unset}"
echo "swarm: err" >&2
until [[ -e "$d/go" ]]; do sleep 0.05; done
exit 5
`)
	t.Setenv("SWARM_TELL_QUEUED", "stale")
	out := filepath.Join(t.TempDir(), "out")
	c := bridgeCall(home, io.Discard)
	c.store = store.Files{}
	kid, err := c.bridgeChild(bridgeVars{set: []string{"SWARM_TELL_QUEUED=w1:p2 lead 9.9"}}, out, "tell", "review-x")
	if err != nil {
		t.Fatal(err)
	}
	if !kid.alive() {
		t.Errorf("the child reads as gone while it waits")
	}
	if err := os.WriteFile(filepath.Join(home, "bin", "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code := kid.wait(); code != 5 || kid.alive() {
		t.Errorf("the child gave %d, alive %v; want 5, gone", code, kid.alive())
	}
	want := "out tell review-x w1:p2 lead 9.9\nswarm: err\n"
	if got, err := os.ReadFile(out); err != nil || string(got) != want {
		t.Errorf("the child's file holds %q, %v; want %q", got, err, want)
	}
}

// If bridgeChild takes a program the run left holding its output for the run's failure, or waits on
// that program past bridgeGrace, this goes red.
func TestBridgeChildKeepsTheExitPastAHeldPipe(t *testing.T) {
	home := bridgeStub(t, `#!/usr/bin/env bash
sleep 5 &
echo "$!" > "$(dirname "$0")/held"
echo "told"
exit 0
`)
	out := filepath.Join(t.TempDir(), "out")
	c := bridgeCall(home, io.Discard)
	c.store = store.Files{}
	start := time.Now()
	kid, err := c.bridgeChild(bridgeVars{}, out, "tell")
	if err != nil {
		t.Fatal(err)
	}
	code := kid.wait()
	if data, err := os.ReadFile(filepath.Join(home, "bin", "held")); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
		}
	}
	if took := time.Since(start); code != 0 || took > bridgeGrace+2*time.Second {
		t.Errorf("the child gave %d after %v; want 0 by %v", code, took, bridgeGrace)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != "told\n" {
		t.Errorf("the child's file holds %q, %v; want told", got, err)
	}
}
