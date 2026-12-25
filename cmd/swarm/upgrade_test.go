package main

// The upgrade entry's tests. Each runs bin/swarm.sh's upgrade from a copy of the plugin whose
// bin/ported/upgrade marker sends it to this test binary, over tests/upgrade_fixture.sh's project: epic
// e, its conductor and builders b1 and b2 in panes w:c, w:b1 and w:b2, herdr, claude and gh stubs on
// PATH, every herdr call logged in herdr.log.

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// upgradeEntryTestRun bounds a run the test waits for to end, far past what one takes.
const upgradeEntryTestRun = 3 * time.Minute

// upgradeEntryTestFx is one fixture: h the fixture's root, p its project, home the plugin copy, env the
// run's environment (the fixture's ENVV and upgrade()'s settings), and v the version moved to.
type upgradeEntryTestFx struct {
	h, p, home, v string
	env           []string
}

// upgradeEntryTestSetup builds the fixture under a new root, runs setup (bash, with the fixture's
// helpers) on it, and gives it.
func upgradeEntryTestSetup(t *testing.T, setup string) upgradeEntryTestFx {
	t.Helper()
	repo, home := tellRepo(t), tellPlugin(t)
	tellWrite(t, filepath.Join(home, "bin", "ported", upgradeWireEntry), "")
	h, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return strings.HasPrefix(name, "SWARM") || strings.HasPrefix(name, "HERDR_") ||
			slices.Contains([]string{"HOME", "CLAUDE_CONFIG_DIR", "CLAUDE_PROJECTS_DIR", "TMPDIR"}, name)
	})
	base = append(base, "HOME="+filepath.Join(h, "home"), "CLAUDE_CONFIG_DIR="+filepath.Join(h, "claude-config"),
		"CLAUDE_PROJECTS_DIR="+filepath.Join(h, "claude-config", "projects"))
	tellMust(t, os.MkdirAll(filepath.Join(h, "home"), 0o755))
	script := `. "${REPO}/tests/upgrade_fixture.sh" >/dev/null` + "\n" + setup + "\n" + `printf '%s\0' "${ENVV[@]}"`
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = append(slices.Clone(base), "REPO="+repo, "H="+h, "SWARM="+filepath.Join(home, "bin", "swarm.sh"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("the fixture: %v: %s", err, stderr.String())
	}
	envv := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	data, err := os.ReadFile(filepath.Join(repo, ".claude-plugin", "plugin.json"))
	tellMust(t, err)
	v, _ := plugin.Version(data)
	f := upgradeEntryTestFx{h: h, p: filepath.Join(h, "my proj"), home: home, v: v}
	f.env = append(append(base, envv...), "SWARMDEV_BIN="+os.Args[0], runMainEnv+"=1", "UPGRADE_TEST_RUN=1",
		"SWARM_UPGRADE_GRACE_MS=200", "SWARM_UPGRADE_WAIT_MS=60000", "SWARM_UPGRADE_STOP_MS=600000")
	tellMust(t, os.WriteFile(filepath.Join(h, "run"), []byte("1\n"), 0o644))
	t.Cleanup(func() { upgradeEntryTestEnd(f) })
	return f
}

// upgradeEntryTestEnd ends the hangs and KILLs every process left that runs from the fixture's root.
func upgradeEntryTestEnd(f upgradeEntryTestFx) {
	for _, n := range []string{"hangstart", "hangprompt"} {
		_ = os.Remove(filepath.Join(f.h, n))
	}
	for _, pid := range upgradeEntryTestStubs(f) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

// upgradeEntryTestRunning is one swarm.sh upgrade under way: its process, its output and its end.
type upgradeEntryTestRunning struct {
	cmd  *exec.Cmd
	out  *bytes.Buffer
	done chan struct{}
}

// start starts `swarm.sh upgrade <args> --foreground` from the project.
func (f upgradeEntryTestFx) start(t *testing.T, args ...string) *upgradeEntryTestRunning {
	t.Helper()
	return f.startUnder(t, nil, args...)
}

// startUnder is start, with bash run through the program and arguments under names, which execs it.
func (f upgradeEntryTestFx) startUnder(t *testing.T, under []string, args ...string) *upgradeEntryTestRunning {
	t.Helper()
	argv := append(append(append(slices.Clone(under), "bash", filepath.Join(f.home, "bin", "swarm.sh"), "upgrade"), args...), "--foreground")
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = f.p, f.env
	r := &upgradeEntryTestRunning{cmd: cmd, out: &bytes.Buffer{}, done: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = r.out, r.out
	tellMust(t, cmd.Start())
	go func() { _ = cmd.Wait(); close(r.done) }()
	t.Cleanup(func() {
		for _, p := range upgradeEntryTestBelow(cmd.Process.Pid) { // the entry too, when a check stopped the test early
			_ = syscall.Kill(p, syscall.SIGKILL)
		}
		_ = cmd.Process.Kill()
		<-r.done
	})
	return r
}

// upgradeEntryTestBelow is every process below pid, its children's children too.
func upgradeEntryTestBelow(pid int) []int {
	ps := upgradeEntryTestPs()
	var out []int
	for p := range ps {
		for up := p; up > 1; {
			n, _ := strconv.Atoi(ps[up][0])
			if n == pid {
				out = append(out, p)
				break
			}
			up = n
		}
	}
	return out
}

// wait waits up to bound for the run to end, and gives its exit code and output.
func (r *upgradeEntryTestRunning) wait(t *testing.T, bound time.Duration) (int, string) {
	t.Helper()
	select {
	case <-r.done:
	case <-time.After(bound):
		t.Fatalf("the upgrade still runs %v on; its output:\n%s", bound, r.out.String())
	}
	return r.cmd.ProcessState.ExitCode(), r.out.String()
}

// run runs `swarm.sh upgrade <args> --foreground` to its end.
func (f upgradeEntryTestFx) run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	return f.start(t, args...).wait(t, upgradeEntryTestRun)
}

// log is herdr.log.
func (f upgradeEntryTestFx) log() string {
	b, _ := os.ReadFile(filepath.Join(f.h, "herdr.log"))
	return string(b)
}

// order is the fixture's order(): each prompt, key and start herdr was asked for, in turn.
func (f upgradeEntryTestFx) order() string {
	var out []string
	for _, l := range strings.Split(f.log(), "\n") {
		w := strings.Fields(l)
		if len(w) < 3 {
			continue
		}
		switch w[0] + " " + w[1] {
		case "agent prompt":
			out = append(out, "prompt "+w[2])
		case "pane send-keys":
			out = append(out, "keys "+w[2])
		case "agent start":
			out = append(out, "start "+w[2])
		}
	}
	return strings.Join(out, "|")
}

// waitLog waits up to a minute for herdr.log to hold a line that starts with prefix and holds has.
func (f upgradeEntryTestFx) waitLog(t *testing.T, prefix, has string) {
	t.Helper()
	for range 600 {
		for _, l := range strings.Split(f.log(), "\n") {
			if strings.HasPrefix(l, prefix) && strings.Contains(l, has) {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("herdr.log has no %q line holding %q in a minute:\n%s", prefix, has, f.log())
}

// upgradeEntryTestPs is every process's pid, parent and command line.
func upgradeEntryTestPs() map[int][2]string {
	out, _ := exec.Command("ps", "-A", "-ww", "-o", "pid=,ppid=,command=").Output()
	ps := map[int][2]string{}
	for _, l := range strings.Split(string(out), "\n") {
		w := strings.Fields(l)
		if len(w) < 3 {
			continue
		}
		pid, err := strconv.Atoi(w[0])
		if err == nil {
			ps[pid] = [2]string{w[1], strings.Join(w[2:], " ")}
		}
	}
	return ps
}

// upgradeEntryTestExecName is how ps names the entry: bin/swarm.sh execs it (EXEC_PORTED) with
// argv[0] swarm.sh, bin/lib/binary.sh's BINARY_EXEC_NAME.
const upgradeEntryTestExecName = "swarm.sh " + upgradeWireEntry + " "

// entry is the pid of the upgrade entry under r, the test binary's process below its swarm.sh, and
// its parent's.
func (r *upgradeEntryTestRunning) entry(t *testing.T) (pid, parent int) {
	t.Helper()
	for range 100 {
		ps := upgradeEntryTestPs()
		for p, v := range ps {
			if !strings.HasPrefix(v[1], upgradeEntryTestExecName) {
				continue
			}
			for up := p; up > 1; {
				n, _ := strconv.Atoi(ps[up][0])
				if n == r.cmd.Process.Pid {
					parent, _ = strconv.Atoi(v[0])
					return p, parent
				}
				up = n
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("no upgrade entry runs under the swarm.sh the test started")
	return 0, 0
}

// upgradeEntryTestStubs is each process whose command line holds the fixture's stubs' folder.
func upgradeEntryTestStubs(f upgradeEntryTestFx) []int {
	var out []int
	for p, v := range upgradeEntryTestPs() {
		if strings.Contains(v[1], filepath.Join(f.h, "bin")+"/") {
			out = append(out, p)
		}
	}
	return out
}

// stubsGone waits up to within for no stub process to be left, and gives those still there.
func (f upgradeEntryTestFx) stubsGone(within time.Duration) []int {
	var left []int
	for end := time.Now().Add(within); ; {
		if left = upgradeEntryTestStubs(f); len(left) == 0 || time.Now().After(end) {
			return left
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// upgradeEntryTestBlock is the output's lines from its what-changed block to its will move: line,
// joined by |, as upgrade_test.sh's sed reads them.
func upgradeEntryTestBlock(out string) string {
	var got []string
	in := false
	for _, l := range strings.Split(out, "\n") {
		in = in || strings.HasPrefix(l, "What changed from ")
		if in {
			got = append(got, l)
			if strings.HasPrefix(l, "will move:") {
				break
			}
		}
	}
	return strings.Join(got, "|")
}

// upgradeEntryTestLast is out's last line.
func upgradeEntryTestLast(out string) string {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	return lines[len(lines)-1]
}

// upgradeEntryTestReleases is upgrade_test.sh's gh answers: a release of this version, and one the
// agents' 0.21.0 already had.
const upgradeEntryTestReleases = `printf '[{"name":"v%s","commit":{"sha":"tnew"}},{"name":"v0.21.0","commit":{"sha":"told"}}]\n' "${NEW}" > "${H}/gh/tags"
printf '%s\n' '[{"html_url": "https://github.com/o/r/pull/9", "merge_commit_sha": "tnew", "body": "Release.\n\n## What every project gets on upgrade\n\n- upgrade prints what changed\n\n## Docs\n\nnone\n"}]' > "${H}/gh/pulls-tnew"`

// If the entry moved the agents in another order (a builder before its conductor's handover, the
// conductor before its builders), or printed what changed after it moved one, or not at all, this goes
// red: the order and the block are upgrade_test.sh's first case's.
func TestUpgradeEntryMovesEpicAgentsInOrder(t *testing.T) {
	t.Parallel()
	f := upgradeEntryTestSetup(t, upgradeEntryTestReleases)
	rc, out := f.run(t, "e")
	if want := "prompt w:c|keys w:b1|start b1|prompt w:b1|keys w:b2|start b2|prompt w:b2|keys w:c|start conduct-e|prompt w:c"; rc != 0 || f.order() != want {
		t.Errorf("upgrade e: exit %d, order %q; want 0, %q\n%s", rc, f.order(), want, out)
	}
	want := "What changed from 0.21.0 to " + f.v + ":||## v" + f.v + "||  - upgrade prints what changed||Release pages: https://github.com/ashourixyz/swarm-dev/releases/tag/v" +
		f.v + " https://github.com/ashourixyz/swarm-dev/releases|will move: conduct-e b1 b2"
	if got := upgradeEntryTestBlock(out); got != want {
		t.Errorf("what changed, before will move:\n got %q\nwant %q", got, want)
	}
	if got, want := upgradeEntryTestLast(out), "upgrade done: 3 moved, 0 left (exit 0)"; got != want {
		t.Errorf("the tally: %q, want %q", got, want)
	}
}

// upgradeEntryTestGone is upgrade_test.sh's story-gone case: review-b3, whose story b3 is not on the
// board, and conduct-gone, whose epic has no file, both live Claude agents in herdr; x1 already on the
// version.
const upgradeEntryTestGone = `printf 'review-b3 w:r3 s3\nconduct-gone w:cg sg\n' >> "${H}/agents"
printf '2026-12-10\treview\treview-b3\tclaude\tsonnet\thigh\ts3\n2026-12-10\tconduct\tconduct-gone\tclaude\topus\thigh\tsg\n' >> "${P}/.swarm/agents.tsv"
printf 'w:r3 review-b3\nw:cg conductor\n' > "${P}/.swarm/state/gone"
CMD=(claude); argv review-b3 sonnet --session-id s3 > "${H}/argv-w:r3"; argv conduct-gone opus --session-id sg > "${H}/argv-w:cg"
for n in conduct-e b1 b2 review-b3 conduct-gone; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done; echo "${NEW}" > "${P}/.swarm/versions/x1"
echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"sx","status":"idle"},{"sessionId":"s3","status":"idle"},{"sessionId":"sg","status":"idle"}]' > "${H}/claude.json"`

// If the entry dropped the story-gone skip, review-b3 and conduct-gone would be named under will move:
// and started again, and this goes red; the lines are bash's.
func TestUpgradeEntrySkipsAgentsWhoseStoryIsGone(t *testing.T) {
	t.Parallel()
	f := upgradeEntryTestSetup(t, upgradeEntryTestGone)
	rc, out := f.run(t)
	lines := strings.Split(out, "\n")
	for _, want := range []string{"skipped (story gone): review-b3", "skipped (story gone): conduct-gone", "will move: conduct-e b1 b2"} {
		if !slices.Contains(lines, want) {
			t.Errorf("no line %q in:\n%s", want, out)
		}
	}
	if got, want := upgradeEntryTestLast(out), "upgrade done: 3 moved, 0 left (exit 0)"; rc != 0 || got != want {
		t.Errorf("exit %d, tally %q; want 0, %q", rc, got, want)
	}
	if log := f.log(); strings.Contains(log, "agent start review-b3") || strings.Contains(log, "send-keys w:r3") || strings.Contains(log, "agent start conduct-gone") {
		t.Errorf("a story-gone agent was sent a key or started:\n%s", log)
	}
}

// upgradeEntryTestHang starts upgrade e with b1's start hung (hangstart: it ignores a TERM) and waits
// for that start, then gives the run and its entry's pid and parent.
func upgradeEntryTestHang(t *testing.T) (upgradeEntryTestFx, *upgradeEntryTestRunning, int, int) {
	t.Helper()
	f := upgradeEntryTestSetup(t, `touch "${H}/hangstart"`)
	r := f.start(t, "e")
	f.waitLog(t, "agent start b1 ", "")
	pid, parent := r.entry(t)
	return f, r, pid, parent
}

// upgradeEntryTestStopped is the tally of a run a TERM stopped with no agent moved.
const upgradeEntryTestStopped = "upgrade stopped: 0 moved, 3 left (exit 143); not moved: b1 b2 conduct-e"

// If the pid file named the entry in place of the swarm.sh that dispatched it, a second run would not
// see the first (its command line holds no swarm.sh upgrade): the pid check goes red. If a second run
// started anything, or the TERM did not end the hung start, the run would not end within 15 s with no
// stub left. If the stop did not end the rounds where it found them (the runner's Ctx left off), they
// would go on to leave b1 for its failed start, where bash's stop leaves it as stopped with its hint:
// each goes red.
func TestUpgradeEntryTermEndsAHungStart(t *testing.T) {
	t.Parallel()
	f, r, pid, parent := upgradeEntryTestHang(t)
	held, _ := os.ReadFile(filepath.Join(f.p, upgradeWirePid))
	if w := strings.Fields(string(held)); len(w) == 0 || w[0] != strconv.Itoa(parent) {
		t.Errorf(".swarm/upgrade.pid holds %q; want the entry's parent %d first", held, parent)
	}
	rc, out := f.run(t, "e")
	if want := "swarm.sh upgrade already runs here (pid " + strconv.Itoa(parent) + ", log "; rc != 0 || !strings.Contains(out, want) || !strings.Contains(out, "this one started nothing") {
		t.Errorf("a second run: exit %d, %q; want 0 and %q ... this one started nothing", rc, out, want)
	}
	tellMust(t, syscall.Kill(pid, syscall.SIGTERM))
	rc, out = r.wait(t, 15*time.Second)
	if got := upgradeEntryTestLast(out); rc != 143 || got != upgradeEntryTestStopped {
		t.Errorf("after the TERM: exit %d, last line %q; want 143, %q\n%s", rc, got, upgradeEntryTestStopped, out)
	}
	if left := f.stubsGone(2 * time.Second); len(left) > 0 {
		t.Errorf("stub processes %v still run after the stopped run ended", left)
	}
	b1 := "b1: left on 0.21.0: the upgrade was stopped; not started again; if pane w:b1 shows a shell, claude --resume s1, run in " +
		f.h + "/wt w:b1, brings the session back"
	if !slices.Contains(strings.Split(out, "\n"), b1) {
		t.Errorf("no line %q, bash's for the builder the stop cut off mid-restart, in:\n%s", b1, out)
	}
}

// If a second TERM did not cut the unwind short (the unwind read the first stop only), the stop would
// wait out its 10 s on the hung prompt, and this goes red; so it does if the stop left the pid file or
// the conductor's pause marker behind, or printed no tally.
func TestUpgradeEntrySecondTermEndsTheUnwind(t *testing.T) {
	t.Parallel()
	f, r, pid, _ := upgradeEntryTestHang(t)
	tellWrite(t, filepath.Join(f.h, "hangprompt"), "")
	tellMust(t, syscall.Kill(pid, syscall.SIGTERM))
	f.waitLog(t, "agent prompt w:c ", "was stopped before it moved you")
	pause := filepath.Join(f.p, ".swarm", "inbox", "conduct-e.upgrade")
	if _, err := os.Stat(pause); err != nil {
		t.Errorf("the conductor's pause marker is not there while the unwind's prompt hangs (%v), so its removal proves nothing", err)
	}
	t0 := time.Now()
	tellMust(t, syscall.Kill(pid, syscall.SIGTERM))
	rc, out := r.wait(t, 30*time.Second)
	if took := time.Since(t0); took > 5*time.Second {
		t.Errorf("the run ended %v after the second TERM; want within 5s, well inside the unwind's 10s", took)
	}
	if got := upgradeEntryTestLast(out); rc != 143 || got != upgradeEntryTestStopped {
		t.Errorf("after the second TERM: exit %d, last line %q; want 143, %q\n%s", rc, got, upgradeEntryTestStopped, out)
	}
	for _, file := range []string{filepath.Join(f.p, upgradeWirePid), pause} {
		if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is still there after the stop (%v)", file, err)
		}
	}
}

// If the hung start did not join the group the rounds' guard leads (the runner's Pgid left off), a KILL
// to the entry, which runs no stop, would leave it running, and this goes red.
func TestUpgradeEntryKillLeavesNoStub(t *testing.T) {
	t.Parallel()
	f, r, pid, _ := upgradeEntryTestHang(t)
	tellMust(t, syscall.Kill(pid, syscall.SIGKILL))
	_, _ = r.wait(t, 30*time.Second)
	if left := f.stubsGone(5 * time.Second); len(left) > 0 {
		t.Errorf("stub processes %v still run 5s after the entry was KILLed", left)
	}
}

// upgradeEntryTestHung is the command line of what the hung herdr read starts: the stub's sleep, its
// time made unique to this test.
const upgradeEntryTestHung = "sleep 40.4321"

// If the rounds' bounded herdr read ran in the rounds' group, as their other calls do, its cut would
// TERM herdr alone and leave what herdr started (here the stub's sleep) running past the run, where
// bash's within KILLed the read's whole group: this goes red. herdr's agent list hangs at the first
// read, the read is cut at SWARM_UPGRADE_READ_MS, and once the run has ended nothing of it is left.
func TestUpgradeEntryReadCutLeavesNoChild(t *testing.T) {
	t.Parallel()
	f := upgradeEntryTestSetup(t, `touch "${H}/listhang"; sed -i.bak 's/sleep 40;/`+upgradeEntryTestHung+`;/' "${H}/bin/herdr"`)
	f.env = append(f.env, "SWARM_UPGRADE_READ_MS=2000")
	rc, out := f.run(t, "e")
	if !strings.Contains(out, "herdr agent list did not answer within 2s") {
		t.Fatalf("upgrade e: exit %d, no cut read named:\n%s", rc, out)
	}
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		var left []int
		for p, v := range upgradeEntryTestPs() {
			if v[1] == upgradeEntryTestHung {
				left = append(left, p)
			}
		}
		if len(left) == 0 {
			return
		}
		if time.Now().After(end) {
			for _, p := range left {
				_ = syscall.Kill(p, syscall.SIGKILL)
			}
			t.Fatalf("%d %q still run 3s after the upgrade ended", len(left), upgradeEntryTestHung)
		}
	}
}

// upgradeEntryTestFresh is upgrade_test.sh's last fresh-start case: neither herdr nor agents.tsv gives
// b1 a session, so once its claude exits its pane is closed and swarm.sh restart b1 starts a fresh
// builder in pane w:f1; restart's own reads (gh, origin, Claude Code's version, the new pane) are stubs
// in front of the fixture's.
const upgradeEntryTestFresh = `FB="${H}/fresh-bin"; mkdir -p "${FB}"
printf '#!/bin/sh\nH="%s"\n' "${H}" | tee "${FB}/herdr" "${FB}/claude" > "${FB}/gh"
cat >> "${FB}/herdr" <<'STUB'
case "$1 $2" in
  "pane close") echo "pane close $3" >> "$H/herdr.log"; grep -v " $3 " "$H/agents" > "$H/agents.new"; mv "$H/agents.new" "$H/agents" ;;
  "tab create"|"pane split") echo "$*" >> "$H/herdr.log"; echo '{"result":{"root_pane":{"pane_id":"w:f1"},"pane":{"pane_id":"w:f1"}}}' ;;
  "agent start") "$H/bin/herdr" "$@"; [ "$3" != b1 ] || echo "b1 w:f1 -" >> "$H/agents" ;;
  *) exec "$H/bin/herdr" "$@" ;;
esac
STUB
cat >> "${FB}/claude" <<'STUB'
[ "$1" != --version ] || { echo "2.1.300 (Claude Code)"; exit 0; }
exec "$H/bin/claude" "$@"
STUB
cat >> "${FB}/gh" <<'STUB'
case "$1 $2" in "pr list") echo '[]' ;; *) exit 1 ;; esac
STUB
chmod +x "${FB}/herdr" "${FB}/claude" "${FB}/gh"
"${GIT[@]}" init -q --bare "${H}/origin.git"; git -C "${P}" remote add origin "${H}/origin.git"; git -C "${P}" push -q origin HEAD
printf '2026-10-22\tcode\tb1\tclaude\tsonnet\thigh\t-\n' >> "${P}/.swarm/agents.tsv"
sed -i.bak 's/^b1 w:b1 s1$/b1 w:b1 -/' "${H}/agents"
for n in conduct-e b2; do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
ENVV+=(HERDR_WORKSPACE_ID=w PATH="${FB}:${H}/bin:${H}/old/0.21.0/bin:${H}/shared:${PATH}")`

// If the fresh start were left unwired, or its swarm.sh restart child did not run, b1 would stay on
// 0.21.0 with its pane open, and this goes red; the lines are bash's.
func TestUpgradeEntryStartsAFreshBuilder(t *testing.T) {
	t.Parallel()
	f := upgradeEntryTestSetup(t, upgradeEntryTestFresh)
	rc, out := f.run(t, "e")
	moved := "b1: 0.21.0 -> " + f.v + ", started fresh from a handover brief: no session to resume"
	if got, want := upgradeEntryTestLast(out), "upgrade done: 1 moved, 0 left (exit 0)"; rc != 0 || got != want || !strings.Contains(out, moved) {
		t.Errorf("exit %d, tally %q; want 0, %q and the line %q, in:\n%s", rc, got, want, moved, out)
	}
	if log := f.log(); !strings.Contains(log, "pane close w:b1") || !strings.Contains(log, "agent start b1 --kind claude --pane w:f1") {
		t.Errorf("b1's pane was not closed and a fresh b1 started in w:f1:\n%s", log)
	}
}

// upgradeEntryTestTermRace makes herdr's agent start of b1 a tree a TERM to it ends at once: a sleep it
// waits for, whose end ends the start, and beside it a deeper tree of shells, which a TERM sent child
// first (bash's kill_tree) walks after the sleep and before the start and the entry. Each sleep's time
// is upgradeEntryTestRaceSleep, so none of the run outlives the test unseen.
const upgradeEntryTestTermRace = `cat > "${H}/race" <<'RACE'
if [ "$1 $2 $3" = "agent start b1" ]; then
  sleep ` + upgradeEntryTestRaceSleep + ` & w=$!
  ( ( sleep ` + upgradeEntryTestRaceSleep + `; : ); : ) > /dev/null 2>&1 &
  wait "$w"; exit 1
fi
RACE
awk -v f="${H}/race" '{ print } /^ln=""; for a in/ { while ((getline l < f) > 0) print l }' "${H}/bin/herdr" > "${H}/herdr.race"
cat "${H}/herdr.race" > "${H}/bin/herdr"`

// upgradeEntryTestStopsDefault execs its arguments with TERM, INT and HUP at their default: another
// test's stop run in this process (signals.go's stopContext, leadQuiet) can leave them ignored here,
// and a bash started with a signal ignored cannot trap it, so swarm.sh would never stop on the TERM.
var upgradeEntryTestStopsDefault = []string{"perl", "-e", `$SIG{$_} = "DEFAULT" for qw(TERM INT HUP); exec { $ARGV[0] } @ARGV or die "exec $ARGV[0]: $!\n"`}

// upgradeEntryTestRaceSleep is the time of the term race's sleeps, unique to this test.
const upgradeEntryTestRaceSleep = "30.2468"

// If swarm.sh sent its TERM to the upgrade's whole tree, children first (kill_tree), and not to the
// entry alone, b1's start would end before the entry heard of the stop, and the rounds would leave b1 for
// its failed start (herdr could not start it again) and go on, where the stop leaves it as stopped, with
// how to resume it: this goes red. The TERM goes to swarm.sh, as tests/upgrade_detached_test.sh's TERM
// while a restart is under way case sends it, and herdr no longer lists b1, as there.
func TestUpgradeEntryTermToSwarmLeavesTheCutStartStopped(t *testing.T) {
	t.Parallel()
	f := upgradeEntryTestSetup(t, upgradeEntryTestTermRace)
	r := f.startUnder(t, upgradeEntryTestStopsDefault, "e")
	f.waitLog(t, "agent start b1 ", "")
	agents := filepath.Join(f.h, "agents")
	data, err := os.ReadFile(agents)
	tellMust(t, err)
	kept := slices.DeleteFunc(strings.SplitAfter(string(data), "\n"), func(l string) bool { return strings.HasPrefix(l, "b1 ") })
	tellMust(t, os.WriteFile(agents, []byte(strings.Join(kept, "")), 0o644))
	tellMust(t, syscall.Kill(r.cmd.Process.Pid, syscall.SIGTERM))
	_, out := r.wait(t, 30*time.Second) // swarm.sh dies of the TERM it got, so it has no exit code
	b1 := "b1: left on 0.21.0: the upgrade was stopped; not started again; if pane w:b1 shows a shell, claude --resume s1, run in " +
		f.h + "/wt w:b1, brings the session back"
	if got := upgradeEntryTestLast(out); got != upgradeEntryTestStopped || !slices.Contains(strings.Split(out, "\n"), b1) {
		t.Errorf("after the TERM to swarm.sh: last line %q; want %q and the line %q, in:\n%s", got, upgradeEntryTestStopped, b1, out)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		var left []int
		for p, v := range upgradeEntryTestPs() {
			if strings.HasSuffix(v[1], "sleep "+upgradeEntryTestRaceSleep) {
				left = append(left, p)
			}
		}
		if len(left) == 0 {
			return
		}
		if time.Now().After(end) {
			for _, p := range left {
				_ = syscall.Kill(p, syscall.SIGKILL)
			}
			t.Fatalf("%d of the start's sleeps still run 5s after the stopped run ended", len(left))
		}
	}
}
