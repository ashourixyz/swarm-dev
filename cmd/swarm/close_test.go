package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/closepanes"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/ladder"
)

// closeTestSwarm is a bin/swarm.sh that logs each call to calls beside it, its arguments joined by |,
// then answers as the arm would: _step-up exits the number in ladder (1, a refusal, with none),
// _review-pass fails (not reviewed), and _conduct-epic prints the name without conduct-. Every other arm
// prints nothing and exits 0.
const closeTestSwarm = `#!/usr/bin/env bash
d="$(dirname "$0")"
(IFS='|'; printf '%s\n' "$*") >> "$d/calls"
case "$1" in
  _step-up) exit "$(cat "$d/ladder" 2>/dev/null || echo 1)" ;;
  _review-pass) exit 1 ;;
  _conduct-epic) echo "${2#conduct-}" ;;
esac
exit 0
`

// closeTestHerdr is a herdr whose agent list holds conduct-x, done, on pane w1:p1, which it reads as
// ended on an API error; it logs each pane read to reads beside it, and every other call fails.
const closeTestHerdr = `#!/usr/bin/env bash
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"conduct-x","pane_id":"w1:p1","agent_status":"done"}]}}' ;;
  "agent read") echo "$3" >> "$(dirname "$0")/reads"; [[ "$3" != w1:p1 ]] || echo '⏺ API Error: 529 Overloaded' ;;
  *) exit 1 ;;
esac
`

// closeTestGh is a gh that fails every call, so heads_green reads no head.
const closeTestGh = "#!/usr/bin/env bash\nexit 1\n"

// closeTestPR is an open PR's URL and its gh list, closeTestClosedPRs a closed one's.
const (
	closeTestPR        = "https://github.com/o/r/pull/1"
	closeTestOpenPRs   = `[{"url":"` + closeTestPR + `","state":"OPEN","headRefOid":"abc123"}]`
	closeTestClosedPRs = `[{"url":"` + closeTestPR + `","state":"CLOSED","headRefOid":"abc123"}]`
)

// closeTestFx is one close's world: a project with a board, a stub plugin root, herdr and gh stubs on
// PATH, and fakes for the panes and builds that log what the close asked of them.
type closeTestFx struct {
	t          *testing.T
	proj, home string
	bin        string // the herdr and gh stubs' folder
	out, err   bytes.Buffer
	c          *call
	// What the fakes answer.
	shut    closeagent.ShutResult
	missing string
	session string
	prs     string
	found   closeagent.FailedResult
	// What the fakes were asked.
	alls     []bool
	shuts    []string
	sessions []string
	fails    []bool
	clears   []string
}

// closeTestSetup makes the fixture, goal off, with story s ready on the board.
func closeTestSetup(t *testing.T) *closeTestFx {
	t.Helper()
	f := &closeTestFx{t: t, proj: t.TempDir(), home: t.TempDir()}
	bin := t.TempDir()
	f.bin = bin
	closeTestWrite(t, filepath.Join(f.home, "bin", "swarm.sh"), closeTestSwarm)
	closeTestWrite(t, filepath.Join(bin, "herdr"), closeTestHerdr)
	closeTestWrite(t, filepath.Join(bin, "gh"), closeTestGh)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	f.story("s")
	f.c = &call{stdin: strings.NewReader(""), stdout: &f.out, stderr: &f.err, store: store.Files{}, frame: frame{
		home: f.home, project: f.proj, board: f.proj + "/docs", eventsLog: f.proj + "/.swarm/events.tsv",
		agentsLog: f.proj + "/.swarm/agents.tsv", claudeProjects: f.proj + "/claude", agentNameMax: "32",
		settings: []setting{{key: closeGoalKey, value: closeGoalOff}},
		env: map[string]string{agentHerdrEnv: "1", frameEnvStepUpPartway: "4", frameEnvStepUpBusy: "5",
			frameEnvLeadDir: f.proj + "/.swarm/lead", frameEnvStateDir: f.proj + "/.swarm/state",
			frameEnvPaneDir: f.proj + "/.swarm/panes"},
	}}
	return f
}

// closeTestWrite writes an executable file, making its folder.
func closeTestWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, path, body)
}

// story puts a ready story called slug on the board.
func (f *closeTestFx) story(slug string) {
	closeTestWrite(f.t, f.proj+"/docs/stories/"+slug+".md", "---\nstatus: ready\nkind: code\n---\n# "+slug+"\n")
}

// panes is the fake closeOpener: it logs each call's all, and its Shut and Session log their names.
func (f *closeTestFx) panes(all bool) (closeagent.Panes, error) {
	f.alls = append(f.alls, all)
	return closeagent.Panes{
		Shut: func(name string) (closeagent.ShutResult, error) {
			f.shuts = append(f.shuts, name)
			return f.shut, nil
		},
		Session: func(name string) string {
			f.sessions = append(f.sessions, name)
			return f.session
		},
		Herdr:   func(string) (string, bool) { return "", true },
		Missing: func() string { return f.missing },
	}, nil
}

// builds is the fake Builds: Failed gives f.prs and f.found and logs its drop, nothing is unpushed, and
// Clear logs its why and, with drop, prints a dropped: line as clear_build does.
func (f *closeTestFx) builds() closeagent.Builds {
	return closeagent.Builds{
		Resolve: func(slug string) (string, string, error) { return "/src", "/src-wt/" + slug, nil },
		Failed: func(_ string, drop bool) (string, closeagent.FailedResult) {
			f.fails = append(f.fails, drop)
			return f.prs, f.found
		},
		Impossible: func(string) (string, bool) { return "", false },
		Unpushed:   func(string, string, string) (string, bool) { return "", false },
		Clear: func(_, wt, _, why, _ string, drop bool) error {
			f.clears = append(f.clears, why)
			if drop {
				_, _ = fmt.Fprintf(f.c.stdout, "dropped: the worktree %s\n", wt)
			}
			return nil
		},
	}
}

// wantIncident fails the test unless events.tsv holds one incident line, on slug with outcome and slug=.
func (f *closeTestFx) wantIncident(slug, outcome string) {
	f.t.Helper()
	log, _ := os.ReadFile(f.c.frame.eventsLog)
	var got []string
	for line := range strings.Lines(string(log)) {
		if cols := strings.Split(strings.TrimSuffix(line, "\n"), "\t"); len(cols) == 5 && cols[1] == "incident" {
			got = append(got, cols[2]+"|"+cols[4])
		}
	}
	if want := slug + "|" + outcome + " ~~ slug=" + slug; len(got) != 1 || got[0] != want {
		f.t.Errorf("events.tsv's incidents are %q; want only %q", got, want)
	}
}

// close runs runClose on args.
func (f *closeTestFx) close(args ...string) int {
	f.c.args = args
	return runClose(f.c, f.panes, f.builds())
}

// calls is what the stub swarm.sh was given, one call a line.
func (f *closeTestFx) calls() string {
	data, _ := os.ReadFile(filepath.Join(f.home, "bin", "calls"))
	return string(data)
}

// ladder turns the ladder on with s's builder on sonnet, so a step-up of s is due, and makes the stub's
// _step-up exit code.
func (f *closeTestFx) ladder(code string) {
	f.c.frame.settings = append(f.c.frame.settings, setting{key: ladderStepLadderKey, value: "sonnet,opus"})
	closeTestWrite(f.t, f.proj+"/.swarm/agents.tsv", "2026-12-17\tcode\ts\tclaude\tsonnet\thigh\tsid-s\n")
	closeTestWrite(f.t, filepath.Join(f.home, "bin", "ladder"), code+"\n")
}

// If the flags' order goes unchecked, `close x --all --drop` closes x with --all left as its cause;
// this goes red. --drop then --all is the order the arm takes.
func TestCloseFlagsGoLastInOrder(t *testing.T) {
	f := closeTestSetup(t)
	if code := f.close("x", "--all", "--drop"); code != closeDied {
		t.Errorf("close x --all --drop exited %d; want %d", code, closeDied)
	}
	if want := "swarm: " + closeOrder + "\n"; f.err.String() != want {
		t.Errorf("close x --all --drop said %q; want %q", f.err.String(), want)
	}
	if len(f.alls) != 0 || len(f.shuts) != 0 {
		t.Errorf("close x --all --drop read panes %v and shut %v; want neither", f.alls, f.shuts)
	}
	f.err.Reset()
	if code := f.close("x", "--drop", "--all"); code != 0 || f.err.Len() != 0 {
		t.Errorf("close x --drop --all exited %d, said %q; want 0 and nothing", code, f.err.String())
	}
	if len(f.alls) != 1 || !f.alls[0] || len(f.fails) != 1 || !f.fails[0] {
		t.Errorf("close x --drop --all gave panes all %v and Failed drop %v; want [true] and [true]", f.alls, f.fails)
	}
}

// Without herdr (HERDR_ENV not 1), close dies as require_herdr does, before anything is read.
func TestCloseNeedsHerdr(t *testing.T) {
	f := closeTestSetup(t)
	delete(f.c.frame.env, agentHerdrEnv)
	if code := f.close("s"); code != closeDied || f.err.String() != "swarm: "+tellNoHerdr+"\n" || len(f.alls) != 0 {
		t.Errorf("outside herdr: exit %d, stderr %q, panes %v; want %d, %q, none", code, f.err.String(), f.alls, closeDied, tellNoHerdr)
	}
}

// An unknown cause dies with close_agent's line, and nothing shuts.
func TestCloseRefusesAnUnknownCause(t *testing.T) {
	f := closeTestSetup(t)
	code := f.close("s", "nope")
	want := "swarm: close: the cause must be met, impossible, stalled, bound, paused or cleared-on-error (swarm.sh close <name> [cause])\n"
	if code != closeDied || f.err.String() != want || len(f.shuts) != 0 {
		t.Errorf("close s nope: exit %d, stderr %q, shut %v; want %d, %q, none", code, f.err.String(), f.shuts, closeDied, want)
	}
}

// A bare close of a failed build whose PR is open keeps it: the heads' checks read (gh fails, so not
// read) and review read (none), the story put in review in process (reviewMarkState) with its PR and
// its kept: note, the pane shut, the kept line logged and printed, and nothing cleared.
func TestCloseKeepsABuildWithAnOpenPR(t *testing.T) {
	f := closeTestSetup(t)
	f.prs, f.found = closeTestOpenPRs, closeagent.FailedBuild
	if code := f.close("s"); code != 0 {
		t.Fatalf("close s exited %d; stderr %q", code, f.err.String())
	}
	note := "checks not read, not reviewed"
	if call := "_review-pass|s|abc123"; !strings.Contains(f.calls(), call+"\n") {
		t.Errorf("swarm.sh was not given %q; it got:\n%s", call, f.calls())
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: f.c.frame.board, ProjectDir: f.proj}
	var state []string
	for _, key := range []string{"status", "prs", "held_by", "kept"} {
		v, _, err := r.GetFM(f.proj+"/docs/stories/s.md", key)
		if err != nil {
			t.Fatalf("read %s: %v", key, err)
		}
		state = append(state, strings.TrimSpace(string(v)))
	}
	if got, want := strings.Join(state, "|"), "review|"+closeTestPR+"||"+clock.Real().Format(time.DateOnly)+" close ("+note+")"; got != want {
		t.Errorf("s's status|prs|held_by|kept is %q; want %q", got, want)
	}
	want := "kept (" + note + "): s is in review with its PR " + closeTestPR + ", its branch story/s and its worktree, and nothing was counted or cleared; it is not offered to merge until swarm.sh review s " + closeTestPR + " marks it reviewed. swarm.sh close s --drop closes the PR and sends the story back to ready\n"
	if f.out.String() != want {
		t.Errorf("close s printed %q; want %q", f.out.String(), want)
	}
	log, _ := os.ReadFile(f.c.frame.eventsLog)
	if !strings.Contains(string(log), "\tkept\ts\t") || !strings.Contains(string(log), "ok ("+closeTestPR+"; "+note+")") {
		t.Errorf("events.tsv has no kept line for s: %q", log)
	}
	if len(f.shuts) != 1 || len(f.clears) != 0 {
		t.Errorf("close s shut %v and cleared %v; want [s] and nothing", f.shuts, f.clears)
	}
}

// A met close of a failed build with no open PR counts it: its idle-no-pr incident, no step-up (the
// ladder off), the pane shut, attempts: raised to 1 and the build cleared. Its builder is no escalate
// build, so the escalation, run in process, changes nothing.
func TestCloseCountsAndClearsAFailedBuild(t *testing.T) {
	f := closeTestSetup(t)
	f.prs, f.found = closeTestClosedPRs, closeagent.FailedBuild
	if code := f.close("s", "met"); code != 0 {
		t.Fatalf("close s met exited %d; stderr %q", code, f.err.String())
	}
	f.wantIncident("s", "idle-no-pr: closed (met) with no open or merged PR on story/s")
	if f.calls() != "" {
		t.Errorf("swarm.sh was given:\n%s\nwant nothing", f.calls())
	}
	if len(f.clears) != 1 || f.clears[0] != "attempt 1 at s failed" {
		t.Errorf("close s met cleared %q; want [attempt 1 at s failed]", f.clears)
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: f.c.frame.board, ProjectDir: f.proj}
	if v, _, err := r.GetFM(f.proj+"/docs/stories/s.md", "attempts"); err != nil || strings.TrimSpace(string(v)) != "1" {
		t.Errorf("attempts: is %q (%v); want 1", v, err)
	}
	if _, err := os.Stat(f.proj + "/.swarm/escalated/s"); !os.IsNotExist(err) {
		t.Errorf("close s met of a code build wrote a lead block (%v); want none", err)
	}
}

// The counted close of an escalate build escalates it in process, as escalate_story did: kind: lead,
// its block and its escalated line, said on stdout, with no swarm.sh call for it. If close asked the
// arm, or skipped the escalation, this goes red.
func TestCloseEscalatesAnEscalateBuild(t *testing.T) {
	f := closeTestSetup(t)
	closeTestWrite(t, f.c.frame.agentsLog, "2026-11-01T00:00:00Z\tescalate\ts\tclaude\tfable\tx\tsid-1\n")
	f.prs, f.found = closeTestClosedPRs, closeagent.FailedBuild
	if code := f.close("s", "met"); code != 0 {
		t.Fatalf("close s met exited %d; stderr %q", code, f.err.String())
	}
	if strings.Contains(f.calls(), "_escalate-story") {
		t.Errorf("close asked swarm.sh for the escalation: %q", f.calls())
	}
	if want := "escalated: s is kind: lead now, for the lead to reset or drop\n"; !strings.HasSuffix(f.out.String(), want) {
		t.Errorf("close s met printed %q; want it to end %q", f.out.String(), want)
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: f.c.frame.board, ProjectDir: f.proj}
	if v, _, err := r.GetFM(f.proj+"/docs/stories/s.md", "kind"); err != nil || strings.TrimSpace(string(v)) != "lead" {
		t.Errorf("kind: is %q (%v); want lead", v, err)
	}
	if b, err := os.ReadFile(f.proj + "/.swarm/escalated/s"); err != nil || !strings.HasPrefix(string(b), "**Escalated.** Attempt 1,") {
		t.Errorf("the block is %q (%v); want it to start **Escalated.** Attempt 1,", b, err)
	}
	log, _ := os.ReadFile(f.c.frame.eventsLog)
	if !strings.Contains(string(log), "\tescalated\ts\t") || !strings.Contains(string(log), "ok (attempts 1, 1 PRs)") {
		t.Errorf("events.tsv has no escalated line for s: %q", log)
	}
}

// --drop clears a build whose PR is open, in place of keeping it, and its dropped: lines reach stdout.
func TestCloseDropPrintsTheDroppedLines(t *testing.T) {
	f := closeTestSetup(t)
	f.prs, f.found = closeTestOpenPRs, closeagent.FailedBuild
	if code := f.close("s", "met", "--drop"); code != 0 {
		t.Fatalf("close s met --drop exited %d; stderr %q", code, f.err.String())
	}
	if len(f.fails) != 1 || !f.fails[0] {
		t.Errorf("Failed was given drop %v; want [true]", f.fails)
	}
	if want := "dropped: the worktree /src-wt/s\n"; f.out.String() != want {
		t.Errorf("close s met --drop printed %q; want %q", f.out.String(), want)
	}
	if strings.Contains(f.calls(), "_review-state") || len(f.clears) != 1 {
		t.Errorf("close s met --drop kept the build (calls %q, clears %v); want it cleared", f.calls(), f.clears)
	}
}

// --all reaches the panes, once, as all; without it all is false.
func TestCloseAllReachesThePanes(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{{[]string{"conduct-x", "--all"}, true}, {[]string{"conduct-x"}, false}} {
		f := closeTestSetup(t)
		f.session = "idle"
		if code := f.close(tc.args...); code != 0 {
			t.Fatalf("close %v exited %d; stderr %q", tc.args, code, f.err.String())
		}
		if len(f.alls) != 1 || f.alls[0] != tc.want {
			t.Errorf("close %v called panes with %v; want [%v]", tc.args, f.alls, tc.want)
		}
	}
}

// A conductor's close reads its state (Busy) and shuts its pane over one panes call. Idle, it closes;
// busy, its pane from herdr's list is read, and the API error its turn ended on lets it close too.
func TestCloseConductorReadsThePanesOnce(t *testing.T) {
	for state, want := range map[string]string{"idle": "", "busy": "w1:p1\n"} {
		f := closeTestSetup(t)
		f.session = state
		closeTestWrite(t, f.proj+"/.swarm/state/x", "w1:p1 conduct-x\n")
		if code := f.close("conduct-x"); code != 0 {
			t.Fatalf("%s: close conduct-x exited %d; stderr %q", state, code, f.err.String())
		}
		if len(f.alls) != 1 || len(f.sessions) != 1 || len(f.shuts) != 1 {
			t.Errorf("%s: panes called %d times, Session %v, Shut %v; want once each", state, len(f.alls), f.sessions, f.shuts)
		}
		if reads, _ := os.ReadFile(f.bin + "/reads"); string(reads) != want {
			t.Errorf("%s: herdr read the panes %q; want %q", state, reads, want)
		}
	}
}

// If a close took a busy conductor herdr does not list as stopped on an API error, or read a pane for it,
// this goes red.
func TestCloseBusyConductorWithNoPaneIsNotStopped(t *testing.T) {
	f := closeTestSetup(t)
	stopped := (&closeWire{c: f.c}).apiStopped("conduct-y")
	if reads, _ := os.ReadFile(f.bin + "/reads"); stopped || len(reads) != 0 || f.err.Len() != 0 {
		t.Errorf("apiStopped = %v after pane reads %q, stderr %q; want false, no read and nothing", stopped, reads, f.err.String())
	}
}

// A busy conductor whose turn has ended is between turns for a close, but never with a background task
// live, however old, as the close would kill it. If close's read lets an old task through as a tell's
// does, this goes red.
func TestCloseBetweenKeepsAnOldTask(t *testing.T) {
	for log, want := range map[string]bool{closeIdleEnded: true, closeIdleOldTask: false} {
		f := closeTestSetup(t)
		closeTestWrite(t, f.proj+"/.swarm/state/x", "w1:p1 conduct-x\n")
		closeTestWrite(t, f.proj+"/.swarm/agents.tsv", "2026-11-01T00:00:00Z\tconduct\tconduct-x\tclaude\tm\tx\tsid-1\n")
		closeTestWrite(t, f.proj+"/claude/p/sid-1.jsonl", log)
		if got := (&closeWire{c: f.c}).between("conduct-x", "idle"); got != want {
			t.Errorf("between on the log %q = %v, want %v", log, got, want)
		}
	}
}

// A pane close that was refused (a long name's cut on another agent's pane) dies naming the name as
// given, and nothing is counted or cleared. A cut two recorded names share dies before any pane is read.
func TestCloseRefusedCutNameDies(t *testing.T) {
	name := strings.Repeat("a", closeagent.CutLen)
	f := closeTestSetup(t)
	f.shut, f.prs, f.found = closeagent.ShutRefused, closeTestClosedPRs, closeagent.FailedBuild
	if code := f.close(name, "stalled"); code != closeDied {
		t.Errorf("a refused close exited %d; want %d", code, closeDied)
	}
	want := "swarm: " + fmt.Sprintf(closeRefused, name) + "\n"
	if f.err.String() != want || len(f.clears) != 0 {
		t.Errorf("a refused close said %q and cleared %v; want %q and nothing", f.err.String(), f.clears, want)
	}
	f = closeTestSetup(t)
	for _, n := range []string{name + "-one", name + "-two"} {
		closeTestWrite(t, f.proj+"/.swarm/briefs/"+n+".md", "")
	}
	want = "swarm: " + fmt.Sprintf(closeShared, name, name+"-one, "+name+"-two") + "\n"
	if code := f.close(name); code != closeDied || f.err.String() != want || len(f.alls) != 0 {
		t.Errorf("a shared cut: exit %d, stderr %q, panes %v; want %d, %q, none", code, f.err.String(), f.alls, closeDied, want)
	}
}

// A step-up that failed partway, or another one holding s's step lock, ends the close with its die
// before the pane shuts.
func TestCloseLadderPartwayAndBusyDie(t *testing.T) {
	for _, tc := range []struct {
		code string
		held bool
		why  string
	}{
		{"4", false, "close: s's step-up failed partway, after its builder was closed, so nothing more was closed or counted; wait --lead tells the lead, so leave s alone"},
		{"0", true, "close: another step-up or a restart of s is running and may be starting its next builder, so nothing was closed or counted: wait on s, then close it if it still needs closing"},
	} {
		f := closeTestSetup(t)
		f.prs, f.found = closeTestClosedPRs, closeagent.FailedBuild
		f.ladder(tc.code)
		if tc.held {
			closeTestWrite(t, filepath.Join(ladder.LockDir(f.proj, "s"), "pid"), strconv.Itoa(os.Getpid())+"\n")
		}
		if code := f.close("s"); code != closeDied || f.err.String() != "swarm: "+tc.why+"\n" || len(f.shuts) != 0 {
			t.Errorf("step-up exit %s, lock held %v: close exited %d, said %q, shut %v; want %d, %q, nothing", tc.code, tc.held, code, f.err.String(), f.shuts, closeDied, tc.why)
		}
	}
}

// A close that found no pane or record says so on stderr and exits 0, but not when it ended a build whose
// builder had closed already (kept, counted, or cleared as impossible), and never as _close-agent, which
// reconcile runs.
func TestCloseSaysWhenItFoundNothing(t *testing.T) {
	const why = "close: nothing found"
	for _, tc := range []struct {
		label string
		args  []string
		prs   string // a failed build's PRs, "" for no failed build
		agent bool   // _close-agent
		want  string
	}{
		{label: "a mistyped name", args: []string{"skeptic-s"}, want: "swarm: " + why + "\n"},
		{label: "a mistyped name with --drop", args: []string{"skeptic-s", "--drop"}, want: "swarm: " + why + "\n"},
		{label: "a build with its PR open", args: []string{"s"}, prs: closeTestOpenPRs},
		{label: "a build --drop clears", args: []string{"s", "--drop"}, prs: closeTestOpenPRs},
		{label: "a build impossible --drop clears", args: []string{"s", "impossible", "--drop"}},
		{label: "_close-agent", args: []string{"skeptic-s"}, agent: true},
	} {
		f := closeTestSetup(t)
		f.missing, f.prs = why, tc.prs
		if tc.prs != "" {
			f.found = closeagent.FailedBuild
		}
		run := runClose
		if tc.agent {
			run = runCloseAgent
		}
		f.c.args = tc.args
		if code := run(f.c, f.panes, f.builds()); code != 0 || f.err.String() != tc.want || len(f.shuts) != 1 {
			t.Errorf("%s: exit %d, stderr %q, shut %v; want 0, %q and one shut", tc.label, code, f.err.String(), f.shuts, tc.want)
		}
	}
}

// _close-agent exits as its pane was left: closed, kept (with NOT_CLOSED said) or refused.
func TestCloseAgentExitsAsThePaneWasLeft(t *testing.T) {
	for _, tc := range []struct {
		shut closeagent.ShutResult
		code int
		out  string
	}{
		{closeagent.ShutClosed, closepanes.ExitClosed, ""},
		{closeagent.ShutKept, closepanes.ExitKept, "not closed: s's pane is still open, so nothing was counted or cleared; close it again once herdr answers\n"},
		{closeagent.ShutRefused, closepanes.ExitRefused, ""},
	} {
		f := closeTestSetup(t)
		f.shut = tc.shut
		f.c.args = []string{"s"}
		if code := runCloseAgent(f.c, f.panes, f.builds()); code != tc.code || f.out.String() != tc.out {
			t.Errorf("shut %d: _close-agent exited %d, printed %q; want %d, %q", tc.shut, code, f.out.String(), tc.code, tc.out)
		}
	}
}

// A 33-character name's idle-no-pr incident passes its slug, which agent_fields cannot work out from a
// name past AGENT_NAME_MAX.
func TestCloseIncidentPassesTheSlug(t *testing.T) {
	name := strings.Repeat("b", closeagent.CutLen+1)
	f := closeTestSetup(t)
	f.story(name)
	f.prs, f.found = closeTestClosedPRs, closeagent.FailedBuild
	if code := f.close(name); code != 0 {
		t.Fatalf("close exited %d; stderr %q", code, f.err.String())
	}
	f.wantIncident(name, "idle-no-pr: closed (no cause) with no open or merged PR on story/"+name)
}

// If the close read a git that failed or could not start as a project with no origin, it would skip the
// Finish PR read and close a conductor whose merge --board may be running: this goes red. Only git's own
// word that there is no origin is none.
func TestCloseWireOrigin(t *testing.T) {
	dir := t.TempDir()
	w := &closeWire{c: &call{frame: frame{project: dir}}}
	if got, err := w.origin(); got != "" || err == nil {
		t.Errorf("origin of a folder that is no repo: %q, %v; want an error", got, err)
	}
	refsGit(t, dir, "init", "-q")
	if got, err := w.origin(); got != "" || err != nil {
		t.Errorf("origin of a repo with none: %q, %v; want none and no error", got, err)
	}
	refsGit(t, dir, "remote", "add", "origin", "https://github.com/o/r")
	if got, err := w.origin(); got != "https://github.com/o/r" || err != nil {
		t.Errorf("origin: %q, %v; want https://github.com/o/r", got, err)
	}
	t.Setenv("PATH", t.TempDir())
	if got, err := w.origin(); got != "" || err == nil {
		t.Errorf("origin with no git on PATH: %q, %v; want an error", got, err)
	}
}

// If a close goes on past a lead block it cannot write, this goes red: with a file where .swarm/escalated/
// belongs, close s paused of a failed build says so, clears nothing and leaves s in review as it was.
func TestCloseUnwritableBlockKeepsTheBuild(t *testing.T) {
	f := closeTestSetup(t)
	f.prs, f.found = closeTestClosedPRs, closeagent.FailedBuild
	state := f.proj + "/.swarm/board-state/stories/s"
	const before = "status: review\nprs: [" + closeTestPR + "]\n"
	closeTestWrite(t, state, before)
	closeTestWrite(t, f.proj+"/.swarm/escalated", "")
	if code := f.close("s", "paused"); code != closeDied || !strings.Contains(f.err.String(), f.proj+"/.swarm/escalated") {
		t.Errorf("close s paused exited %d, stderr %q; want %d and .swarm/escalated named", code, f.err.String(), closeDied)
	}
	if got, err := os.ReadFile(state); err != nil || string(got) != before {
		t.Errorf("s's board state is %q (%v); want it left as %q", got, err, before)
	}
	if len(f.clears) != 0 {
		t.Errorf("close s paused cleared %q; want nothing", f.clears)
	}
}

// If close does not read the lead's hold from events.tsv, this goes red: a failed build of a held story,
// with the ladder on, is paused with the hold's why, and gets no step-up, no attempt and no incident.
func TestCloseReadsTheLeadHold(t *testing.T) {
	f := closeTestSetup(t)
	f.prs, f.found = closeTestClosedPRs, closeagent.FailedBuild
	f.ladder("0")
	closeTestWrite(t, f.c.frame.eventsLog, "2026-12-17T00:00:00Z\thold\ts\t-\tlead (paused for the design)\n")
	if code := f.close("s"); code != 0 {
		t.Fatalf("close s exited %d; stderr %q", code, f.err.String())
	}
	if want := "paused: s is held by the lead (paused for the design), so this close counted no attempt"; !strings.HasPrefix(f.out.String(), want) {
		t.Errorf("close s printed %q; want it to start %q", f.out.String(), want)
	}
	if strings.Contains(f.calls(), "_step-up") {
		t.Errorf("close s of a held story ran a step-up: %q", f.calls())
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: f.c.frame.board, ProjectDir: f.proj}
	if v, _, err := r.GetFM(f.proj+"/docs/stories/s.md", "attempts"); err != nil || strings.TrimSpace(string(v)) != "" {
		t.Errorf("attempts: is %q (%v); want none counted", v, err)
	}
	if log, _ := os.ReadFile(f.c.frame.eventsLog); strings.Contains(string(log), "\tincident\t") {
		t.Errorf("close s of a held story logged an incident: %q", log)
	}
	if want := "the build of s stopped under the lead's hold (paused for the design), which is not an attempt"; len(f.clears) != 1 || f.clears[0] != want {
		t.Errorf("close s cleared %q; want [%q]", f.clears, want)
	}
}
