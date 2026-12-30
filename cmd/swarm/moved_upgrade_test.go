package main

// What only a whole run of swarm.sh upgrade shows, which three bash tests once held: a detached run that
// outlives its starter, how a run with a hung herdr call ends, the backlog's scope, what a restart keeps,
// and that the session log is read. Each runs bin/swarm.sh's upgrade on upgrade_test.go's fixture; the
// rules are the internal/upgrade* packages' own tests'.

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/conductor"
)

// movedUpgradeDone is the tally of a run that moved conduct-e, b1 and b2.
const movedUpgradeDone = "upgrade done: 3 moved, 0 left (exit 0)"

// movedUpgradeRead is file's text, "" when it cannot be read.
func movedUpgradeRead(file string) string {
	b, _ := os.ReadFile(file)
	return string(b)
}

// movedUpgradeUntil waits up to within for ok, and gives its last answer.
func movedUpgradeUntil(within time.Duration, ok func() bool) bool {
	for end := time.Now().Add(within); ; time.Sleep(50 * time.Millisecond) {
		if ok() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

// movedUpgradeGone says whether file is not there.
func movedUpgradeGone(file string) bool {
	_, err := os.Stat(file)
	return errors.Is(err, fs.ErrNotExist)
}

// If the worker started in its starter's process group, the KILL of that group would end it with b1's start
// under way, and the log would never reach its tally: this goes red. So it does if the run were logged
// twice or not at all, or if the lead's notes on swarm-dev were not reported by id before will move:, or
// with a note's own text.
func TestMovedUpgradeDetached(t *testing.T) {
	t.Parallel()
	f := upgradeEntryTestSetup(t, `touch "${H}/slowstart"
mkdir -p "${H}/claude-config"; echo '- Run swarm.sh tidy by hand each hour.' > "${H}/claude-config/CLAUDE.md"`)
	said := filepath.Join(f.h, "starter.out")
	starter := exec.Command("bash", "-c", `"$@" > "$0" 2>&1; sleep 60`, said, "bash", filepath.Join(f.home, "bin", "swarm.sh"), "upgrade", "e")
	starter.Dir, starter.Env, starter.SysProcAttr = f.p, f.env, &syscall.SysProcAttr{Setpgid: true}
	tellMust(t, starter.Start())
	t.Cleanup(func() { _ = syscall.Kill(-starter.Process.Pid, syscall.SIGKILL) })
	log := filepath.Join(f.p, ".swarm", "upgrade-"+f.v+".log")
	if !movedUpgradeUntil(time.Minute, func() bool { return strings.Contains(movedUpgradeRead(said), "\nwill move: conduct-e b1 b2\n") }) {
		t.Fatalf("the starter never said which agents move:\n%s", movedUpgradeRead(said))
	}
	out := movedUpgradeRead(said)
	m := regexp.MustCompile(`runs detached until every agent is moved: pid ([0-9]+), log (.*)`).FindStringSubmatch(out)
	if m == nil || m[2] != log {
		t.Fatalf("the starter names no worker with log %s:\n%s", log, out)
	}
	worker, err := strconv.Atoi(m[1])
	tellMust(t, err)
	t.Cleanup(func() { _ = syscall.Kill(-worker, syscall.SIGKILL) }) // its session's group, once a check stopped the test early
	if notes, will := strings.Index(out, "  still needed: user-claude:1\n"), strings.Index(out, "\nwill move: "); notes < 0 || notes > will {
		t.Errorf("the lead's note is at %d and will move: at %d; want the note, by id, first:\n%s", notes, will, out)
	}
	f.waitLog(t, "agent start b1 ", "")
	tellMust(t, syscall.Kill(-starter.Process.Pid, syscall.SIGKILL))
	_ = starter.Wait()
	tellMust(t, os.Remove(filepath.Join(f.h, "slowstart")))
	if !movedUpgradeUntil(time.Minute, func() bool { return syscall.Kill(worker, 0) != nil }) {
		t.Fatalf("the worker still runs a minute on; its log:\n%s", movedUpgradeRead(log))
	}
	text := movedUpgradeRead(log)
	if got := upgradeEntryTestLast(text); got != movedUpgradeDone {
		t.Errorf("the log ends on %q; want %q, in:\n%s", got, movedUpgradeDone, text)
	}
	if strings.Contains(text, "by hand each hour") {
		t.Errorf("the log holds the note's own text:\n%s", text)
	}
	var events []string
	for _, l := range strings.Split(movedUpgradeRead(filepath.Join(f.p, ".swarm", "events.tsv")), "\n") {
		if c := strings.Split(l, "\t"); len(c) > 4 && c[1] == upgradeWireEntry {
			outcome, _, _ := strings.Cut(c[4], " ")
			events = append(events, c[2]+" "+outcome)
		}
	}
	if !slices.Equal(events, []string{"e ok"}) {
		t.Errorf("events.tsv's upgrade lines: %q; want the worker's one, e ok", events)
	}
}

// The time limit's case: b1's start may take what is left of the run, whose end is its limit and its stop.
const (
	movedUpgradeWaitMs = 1000
	movedUpgradeStopMs = 14000
)

// b1's start hangs through a TERM (hangstart). If the run ignored an INT, it would go on for as long as the
// start hangs. If its end did not cut the start, or the start were given longer than the run has left (a
// Halt past the bound), or the unwind had no bound of its own while the conductor's prompt hangs too, the
// run would pass its end, or herdr's --timeout would: each goes red. However it ends, no process of it is
// left, it lets the project and the paused conductor go, and b1 is named with how to resume it.
func TestMovedUpgradeStops(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, setup string
		sig         syscall.Signal // sent once b1's start hangs, 0 for none
		env         []string
		rc          int
		why, tally  string
		line        string // a line of the conductor's
		bound       time.Duration
	}{
		{name: "an INT", sig: syscall.SIGINT, rc: 143, why: "was stopped", tally: "upgrade stopped",
			line: "conduct-e: left on 0.21.0: the upgrade was stopped, told to carry on as before", bound: 15 * time.Second},
		{name: "the time limit", rc: 1, why: "reached its time limit", tally: "upgrade stopped (time limit)",
			env:  []string{"SWARM_UPGRADE_WAIT_MS=" + strconv.Itoa(movedUpgradeWaitMs), "SWARM_UPGRADE_STOP_MS=" + strconv.Itoa(movedUpgradeStopMs)},
			line: "conduct-e: left on 0.21.0: the upgrade reached its time limit, told to carry on as before", bound: 30 * time.Second},
		{name: "a TERM while the conductor's prompt hangs", setup: `; touch "${H}/hangprompt"`, sig: syscall.SIGTERM, rc: 143,
			why: "was stopped", tally: "upgrade stopped", bound: 25 * time.Second,
			line: "conduct-e: left on 0.21.0: the upgrade was stopped, and it could not be told to carry on in time: tell it by hand"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := upgradeEntryTestSetup(t, `touch "${H}/hangstart"`+tc.setup)
			f.env = append(f.env, tc.env...)
			r := f.startUnder(t, upgradeEntryTestStopsDefault, "e")
			f.waitLog(t, "agent start b1 ", "")
			if tc.sig != 0 {
				tellMust(t, syscall.Kill(r.cmd.Process.Pid, tc.sig))
			}
			rc, out := r.wait(t, tc.bound)
			tally := tc.tally + ": 0 moved, 3 left (exit " + strconv.Itoa(tc.rc) + "); not moved: b1 b2 conduct-e"
			if got := upgradeEntryTestLast(out); rc != tc.rc || got != tally {
				t.Errorf("exit %d, last line %q; want %d, %q", rc, got, tc.rc, tally)
			}
			b1 := "b1: left on 0.21.0: the upgrade " + tc.why + "; not started again; if pane w:b1 shows a shell, claude --resume s1, run in " +
				f.h + "/wt w:b1, brings the session back"
			for _, want := range []string{b1, tc.line} {
				if !slices.Contains(strings.Split(out, "\n"), want) {
					t.Errorf("no line %q in:\n%s", want, out)
				}
			}
			if left := f.stubsGone(2 * time.Second); len(left) > 0 {
				t.Errorf("stub processes %v still run after the run ended", left)
			}
			for _, file := range []string{upgradeWirePid, ".swarm/inbox/conduct-e.upgrade"} {
				if !movedUpgradeGone(filepath.Join(f.p, file)) {
					t.Errorf("%s is still there after the run ended", file)
				}
			}
			if tc.sig == 0 {
				movedUpgradeTimeout(t, f)
			}
		})
	}
}

// movedUpgradeTimeout checks that b1's start was given no longer than the run's end allows.
func movedUpgradeTimeout(t *testing.T, f upgradeEntryTestFx) {
	t.Helper()
	m := regexp.MustCompile(`(?m)^agent start b1 .* --timeout ([0-9]+) `).FindStringSubmatch(f.log())
	if m == nil {
		t.Fatalf("herdr.log has no start of b1 with a --timeout:\n%s", f.log())
	}
	if ms, err := strconv.Atoi(m[1]); err != nil || ms > movedUpgradeWaitMs+movedUpgradeStopMs {
		t.Errorf("b1's start was given %s ms; want at most the run's %d", m[1], movedUpgradeWaitMs+movedUpgradeStopMs)
	}
}

// movedUpgradeBacklogSetup adds y1, a builder whose story has no epic, and the backlog's conductor, CB, both
// idle on the old version, beside epic e's agents.
func movedUpgradeBacklogSetup() string {
	return `CB="$(cd "${P}" && env SWARM_PROJECT="${P}" SWARMDEV_BIN='` + os.Args[0] + `' ` + runMainEnv + `=1 bash "${SWARM}" _conductor backlog)"
printf -- '---\nkind: code\nstatus: ready\n---\n\n# y1\n' > "${P}/docs/stories/y1.md"
printf 'w:k conductor\n' > "${P}/.swarm/state/${CB}"; printf 'w:y1 y1\n' > "${P}/.swarm/state/backlog"
printf '%s w:k sk\ny1 w:y1 sy\n' "${CB}" >> "${H}/agents"
printf '2026-10-22\tconduct\t%s\tclaude\topus\thigh\tsk\n2026-10-22\tcode\ty1\tclaude\tsonnet\thigh\tsy\n' "${CB}" >> "${P}/.swarm/agents.tsv"
for n in "${CB}" y1; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
argv "${CB}" opus --session-id sk > "${H}/argv-w:k"; argv y1 sonnet --session-id sy > "${H}/argv-w:y1"
sed -i.bak 's/}]$/},{"sessionId":"sk","status":"idle"},{"sessionId":"sy","status":"idle"}]/' "${H}/claude.json"`
}

// If the backlog's scope took in an epic's agents too, conduct-e, b1 and b2 would be asked and restarted
// beside y1 and the backlog's conductor, and this goes red; so it does if that conductor moved before y1, or
// wrote no handover first.
func TestMovedUpgradeBacklog(t *testing.T) {
	t.Parallel()
	f := upgradeEntryTestSetup(t, movedUpgradeBacklogSetup())
	rc, out := f.run(t, "backlog")
	want := "prompt w:k|keys w:y1|start y1|prompt w:y1|keys w:k|start " + conductor.Name(f.p, conductor.Backlog) + "|prompt w:k"
	if got := f.order(); rc != 0 || got != want {
		t.Errorf("upgrade backlog: exit %d, order %q; want 0, %q\n%s", rc, got, want, out)
	}
	if got, want := upgradeEntryTestLast(out), "upgrade done: 2 moved, 0 left (exit 0)"; got != want {
		t.Errorf("the tally: %q, want %q", got, want)
	}
	if hand, err := filepath.Glob(f.p + "/.swarm/handover-backlog-*.md"); err != nil || len(hand) != 1 {
		t.Errorf("the backlog conductor's handovers: %v, %v; want one", hand, err)
	}
}

// movedUpgradeTree is b1's worktree: its commit, git's status, and both changed files.
func movedUpgradeTree(t *testing.T, f upgradeEntryTestFx) string {
	t.Helper()
	wt := f.p + "-wt/b1"
	out, err := exec.Command("sh", "-c", `git -C "$1" rev-parse HEAD && git -C "$1" status --porcelain && cat "$1/f" "$1/untracked"`, "sh", wt).CombinedOutput()
	if err != nil {
		t.Fatalf("reading %s: %v: %s", wt, err, out)
	}
	return string(out)
}

// movedUpgradeRestored runs s1's stored resume command as herdr would after a restart, in a pane whose
// PROVIDER_KEY is restored-key, over a claude that keeps its environment and exits 5. It gives that
// environment and the command's exit code.
func movedUpgradeRestored(t *testing.T, f upgradeEntryTestFx) (string, int) {
	t.Helper()
	bin, env := filepath.Join(f.h, "restore-bin"), filepath.Join(f.h, "restored.env")
	tellMust(t, os.Mkdir(bin, 0o755))
	writeExecutable(t, filepath.Join(bin, "claude"), "#!/bin/sh\nenv > \""+env+"\"\nexit 5\n")
	argv := strings.Split(strings.TrimRight(movedUpgradeRead(filepath.Join(f.h, "claude-config", "swarm-dev", "resume", "s1.argv")), "\n"), "\n")
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = f.h
	cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "HOME=" + f.h, "PROVIDER_KEY=restored-key", runMainEnv + "=1"}
	out, _ := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Fatalf("s1.argv's command %q did not start: %s", argv, out)
	}
	return movedUpgradeRead(env), cmd.ProcessState.ExitCode()
}

// If the restart lost agent_env's names, an agent on another provider would stop at its start, and again at
// each herdr restart; if s1.restore were readable by others, so would its names and paths be; if a restart
// reset the worktree, b1's uncommitted work would go: each goes red. In the same run b2's session goes
// between its round's read and its restart's own, Claude Code's 9th: if that were not skipped as closed, b2
// would be left and the run fail. The run leaves none of its temp files behind.
func TestMovedUpgradeKeepsTheRest(t *testing.T) {
	t.Parallel()
	f := upgradeEntryTestSetup(t, `echo '8 s/{"sessionId":"s2","status":"idle"},//' > "${H}/flip"`)
	before := movedUpgradeTree(t, f)
	rc, out := f.run(t, "e")
	lines := strings.Split(out, "\n")
	if got, want := upgradeEntryTestLast(out), "upgrade done: 2 moved, 0 left (exit 0)"; rc != 0 || got != want || !slices.Contains(lines, "skipped (closed): b2") ||
		!strings.Contains(out, "b2: its Claude session is gone, so it is not restarted") || strings.Contains(f.log(), "send-keys w:b2") {
		t.Errorf("exit %d, tally %q; want 0, %q, and b2 closed by its restart's own read and sent no key, in:\n%s", rc, got, want, out)
	}
	if launch := movedUpgradeRead(filepath.Join(f.h, "launch-w:b1")); !strings.Contains(launch, "export PROVIDER_KEY=provider-key\n") {
		t.Errorf("b1's wrapper exports no PROVIDER_KEY:\n%s", launch)
	}
	if env, code := movedUpgradeRestored(t, f); code != 5 || !strings.Contains(env, "PROVIDER_KEY=restored-key\n") {
		t.Errorf("s1's resume command: exit %d, claude's environment:\n%s\nwant claude's 5, and PROVIDER_KEY kept", code, env)
	}
	resume := filepath.Join(f.h, "claude-config", "swarm-dev", "resume")
	if fi, err := os.Stat(filepath.Join(resume, "s1.restore")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("s1.restore: %v, %v; want a file at 0600", fi, err)
	}
	if !movedUpgradeGone(filepath.Join(resume, "s1.py")) {
		t.Error("there is an s1.py beside s1.restore")
	}
	if after := movedUpgradeTree(t, f); after != before {
		t.Errorf("b1's dirty worktree is\n%s\nwant it as it was:\n%s", after, before)
	}
	if left, err := filepath.Glob(filepath.Join(f.h, "tmp", upgradeWireTempName+"*")); err != nil || len(left) > 0 {
		t.Errorf("the run left %v (%v) in its temp folder", left, err)
	}
}

// If the command read no session log (an empty Projects), b1, which Claude Code lists as busy for a
// background shell, would never be restarted though its turn has ended: the first case goes red. If it took
// any log as an ended turn, b1 would be stopped mid-turn: the second does.
func TestMovedUpgradeReadsTheSessionLog(t *testing.T) {
	t.Parallel()
	const entry = `{"type":"assistant","message":{"model":"m","stop_reason":"%s","content":[{"type":"%s"}]}}`
	for _, tc := range []struct {
		name, stop, content, waitMs string
		rc                          int
		moved                       bool
		tally                       string
	}{
		{"its turn has ended", "end_turn", "text", "20000", 0, true, movedUpgradeDone},
		{"a tool call with no result", "tool_use", "tool_use", "200", 1, false, "upgrade stopped (time limit): 2 moved, 1 left (exit 1); not moved: b1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := upgradeEntryTestSetup(t, `claude_list idle busy idle; mkdir -p "${H}/claude-config/projects/p"
printf '`+entry+`\n' `+tc.stop+` `+tc.content+` > "${H}/claude-config/projects/p/s1.jsonl"`)
			f.env = append(f.env, "SWARM_UPGRADE_WAIT_MS="+tc.waitMs)
			rc, out := f.run(t, "e")
			if got := upgradeEntryTestLast(out); rc != tc.rc || got != tc.tally {
				t.Errorf("exit %d, tally %q; want %d, %q, in:\n%s", rc, got, tc.rc, tc.tally, out)
			}
			if log := f.log(); strings.Contains(log, "pane send-keys w:b1 ") != tc.moved || !strings.Contains(log, "pane send-keys w:b2 ") {
				t.Errorf("want b2 sent a key, and b1: %v, in:\n%s", tc.moved, log)
			}
		})
	}
}
