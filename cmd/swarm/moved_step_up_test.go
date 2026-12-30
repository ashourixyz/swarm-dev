package main

// What a step-up, its resume and a restart leave behind when a signal stops them partway. Each runs as a
// process of its own over moved_agents_test.go's project and stubs, and the signal goes to its whole group,
// as a Ctrl-C and a pane's close send it. The tests after those are of findings tells on and below the
// ladder's top rung, some over moved_tell_test.go's project.

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// movedStepUpBound is the most each wait takes: for herdr's call to hang, for the run to end, for its group
// to empty and for what it left running apart to end.
const movedStepUpBound = 60 * time.Second

// movedStepUpHangs makes a stub's call hang, once it has said so in under-way.
const movedStepUpHangs = `: > "$H/under-way"; exec sleep 600` + "\n"

// movedStepUpConductor puts s in epic rl, and its builder in the tab of rl's conductor, pane w:3, so a close
// of the builder closes its pane alone.
const movedStepUpConductor = `story s "kind: code" "epic: rl"
rm "$P/.swarm/state/s"; printf '%s\n' "w:3 conduct-rl" "w:1 s" > "$P/.swarm/state/rl"; echo "conduct-rl w:3 idle" >> "$R/agents"
`

// movedStepUpUntil waits movedStepUpBound at most for ok, and gives whether it came.
func movedStepUpUntil(ok func() bool) bool {
	for end := time.Now().Add(movedStepUpBound); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			return false
		}
	}
	return true
}

// movedStepUpStop runs `swarm.sh args` as the leader of a process group, with herdr's call hung by the hook
// file named, sends sig to the group once that call is under way, and gives the run's exit code and output.
// It fails the test unless the group then empties by itself and the run's TMPDIR, a folder of its own, ends empty.
func movedStepUpStop(r *movedAgentsRig, sig syscall.Signal, hook string, args ...string) (int, string) {
	r.t.Helper()
	tmp := filepath.Join(r.root, "tmp")
	tellMust(r.t, os.Mkdir(tmp, 0o755))
	r.write(hook, movedStepUpHangs)
	out, err := os.Create(filepath.Join(r.root, "out"))
	tellMust(r.t, err)
	defer func() { _ = out.Close() }()
	held, hold, err := os.Pipe() // as in the rig's run: held ends once every process the run started has
	tellMust(r.t, err)
	defer func() { _ = held.Close() }()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir, cmd.Env = r.proj, append(slices.Clone(r.env), "TMPDIR="+tmp)
	cmd.Stdout, cmd.Stderr, cmd.ExtraFiles = out, out, []*os.File{hold}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// A child of this process starts with INT and HUP ignored when this process has them so, as a test run in the
	// background or an earlier test's ignoreStops leaves them. One caught here starts at its default.
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, stopSignals()...)
	err = cmd.Start()
	signal.Stop(caught)
	_ = hold.Close()
	tellMust(r.t, err)
	group := cmd.Process.Pid
	ended := make(chan struct{})
	go func() { _ = cmd.Wait(); close(ended) }() // its exit is read below
	kill := func() { _ = signalsKillGroup(group); <-ended }

	if !movedStepUpUntil(func() bool { _, err := os.Stat(filepath.Join(r.root, "under-way")); return err == nil }) {
		kill()
		r.t.Fatalf("%q never reached herdr's hung call:\n%s\n%s", args, r.read("out"), r.read("herdr.log"))
	}
	tellMust(r.t, syscall.Kill(-group, sig))
	select {
	case <-ended:
	case <-time.After(movedStepUpBound):
		r.t.Errorf("%q still ran %s after its %s", args, movedStepUpBound, sig)
		kill()
	}
	if !movedStepUpUntil(func() bool { return signalsGroupGone(group) }) {
		left, _ := exec.Command("pgrep", "-lg", strconv.Itoa(group)).Output()
		r.t.Errorf("%q ended, and %s later its group still held:\n%s", args, movedStepUpBound, left)
		kill()
	}
	// The note's wake check runs apart from the group, and ends by itself.
	_ = held.SetReadDeadline(time.Now().Add(movedStepUpBound))
	if _, err := io.Copy(io.Discard, held); err != nil {
		r.t.Errorf("a process %q started apart from its group still ran %s on: %v", args, movedStepUpBound, err)
	}
	left, err := os.ReadDir(tmp)
	tellMust(r.t, err)
	r.is("what is left in TMPDIR", fmt.Sprint(left), "[]")
	return cmd.ProcessState.ExitCode(), r.read("out")
}

// movedStepUpEnd is how a run that exited code ended: that, the step-up:failed outcomes, the marker, the
// notes its conductor got and the story's step lock.
func movedStepUpEnd(r *movedAgentsRig, code int) string {
	marker, lock := r.marker(), "held"
	if strings.HasSuffix(r.read("proj/.swarm/briefs/s.step-up"), "\nclosed\n") {
		marker = "closed"
	}
	if _, err := os.Stat(filepath.Join(r.proj, ".swarm", "locks", "step-up-s")); os.IsNotExist(err) {
		lock = "free"
	}
	return fmt.Sprintf("exit %d, failed [%s], marker %s, noted [%s], lock %s", code, r.events("step-up:failed", "s"), marker, r.events("tell:note", "conduct-rl"), lock)
}

// A step-up, a _step-up, a resume and a restart, each stopped by a signal while herdr starts the new builder,
// end with that signal's exit (a _step-up with its own, 4, and its line), leave no process and no temp file,
// and free the story's lock. The step-ups log one failed line, keep the marker closed for a resume, and tell
// the conductor once, but for the resume. If one catches a signal no more, or loses any of that, its case goes red.
func TestMovedStepUpStoppedInItsStart(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	const said = "step-up failed: s stopped after its builder was closed"
	for _, c := range []struct {
		args, before string
		says         string // in its output; with a "!", not in it
		end          string // N is 128 plus the signal's number
	}{
		{"step-up s stalled", "", "!" + said, "exit N, failed [ok (exit N)], marker closed, noted [ok], lock free"},
		{"_step-up s stalled", "", said, "exit 4, failed [ok (exit N)], marker closed, noted [ok], lock free"},
		// The step-up it resumes failed to start its builder, logged that and told the conductor.
		{"step-up --resume s", `echo 'echo "start refused" >&2; exit 1' > "$R/on-agent-start"`, "!" + said,
			"exit N, failed [ok (start failed),ok (exit N)], marker closed, noted [ok], lock free"},
		// The builder it replaces is gone.
		{"restart s", `echo "conduct-rl w:3 idle" > "$R/agents"`, "!" + said, "exit N, failed [], marker gone, noted [], lock free"},
	} {
		for _, sig := range allStops {
			t.Run(c.args+" "+stopName(sig), func(t *testing.T) {
				t.Parallel()
				r := movedAgentsNew(t, bin, movedAgentsLadder, "sonnet")
				r.sh(movedStepUpConductor + c.before)
				if strings.Contains(c.args, stepUpResumeFlag) {
					if code, out := r.run(nil, "step-up", "s", "stalled"); code != 1 {
						t.Fatalf("the step-up to resume exited %d, want 1:\n%s", code, out)
					}
				}
				n := map[syscall.Signal]string{syscall.SIGTERM: "143", syscall.SIGINT: "130", syscall.SIGHUP: "129"}[sig]
				code, out := movedStepUpStop(r, sig, "on-agent-start", strings.Fields(c.args)...)
				r.says(out, c.says)
				r.is("the end", movedStepUpEnd(r, code), strings.ReplaceAll(c.end, "N", n))
			})
		}
	}
}

// A step-up stopped while herdr still closes the old builder's pane failed partway: it logs that, tells the
// conductor and keeps its marker, not closed, and starts no builder. If the stop is read as a pane that
// would not close, or is not caught, this goes red.
func TestMovedStepUpStoppedInTheClose(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), movedAgentsLadder, "sonnet")
	r.sh(movedStepUpConductor)
	code, _ := movedStepUpStop(r, syscall.SIGTERM, "on-pane-close", "step-up", "s", "stalled")
	r.is("the end", movedStepUpEnd(r, code), "exit 143, failed [ok (exit 143)], marker kept, noted [ok], lock free")
	r.is("the builders started", strconv.Itoa(r.calls("agent start")), "0")
}

// movedStepUpTopRung is b1's build, idle on the top rung of sonnet,opus, with prior findings rounds since a step-up
// put it there and one before it, and its story in status: one a step-up could run on when that is ready.
func movedStepUpTopRung(t *testing.T, config, status string, prior int) *movedTellFx {
	t.Helper()
	f := movedTellSetup(t)
	movedTellLadder(f, "sonnet,opus", prior)
	f.write("proj/.claude/swarm/config", f.read("proj/.claude/swarm/config")+config)
	f.write("proj/.swarm/events.tsv", "2026-10-27T08:00:00Z\ttell:findings\tb1\t-\tok\n"+
		"2026-10-27T08:30:00Z\tescalate\tb1\tw:9\tok (findings-3: sonnet -> opus)\n"+f.read("proj/.swarm/events.tsv"))
	f.write("proj/docs/stories/b1.md", "---\nkind: code\nstatus: "+status+"\n---\n")
	tellMust(t, os.MkdirAll(filepath.Join(f.root, "proj-wt", "b1"), 0o755))
	_, _ = f.run(f.command(f.proj, nil, "git", "remote", "add", "origin", filepath.Join(f.root, "origin.git")))
	writeExecutable(t, filepath.Join(f.root, "bin", "gh"), "#!/bin/sh\necho '[]'\n") // no PR
	f.idle()
	return f
}

// With top_rung_rounds = 3, a build on the ladder's top rung is sent its 2nd findings since it got there, and its
// 3rd hold the story for the lead, unless a step-up could not run on it. If tell reads another number than the
// setting's, counts a round from before the step-up, or holds a story in review, a case goes red.
func TestMovedStepUpTopRungRounds(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, status string
		prior        int
		want         string // the exit, the prompts, the held and the review-finished lines
		says         string
	}{
		{"the 2nd is sent", "ready", 1, "0 1 [] []", "told b1"},
		{"the 3rd is held", "ready", 2, "1 0 [ok (top-rung: findings round 3 on opus)] [ok ~~ round=5 verdict=held]", "these were findings round 3 on or above the ladder's top rung"},
		{"the 3rd is sent to a story in review", "review", 2, "0 1 [] []", "was not held for the lead"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedStepUpTopRung(t, "top_rung_rounds = 3\n", c.status, c.prior)
			out, code := f.tell("b1", "findings", "fix the guard")
			f.expect("the end", fmt.Sprint(code, f.prompts("w:9"), f.logged("held", "b1"), f.logged("review-finished", "b1")), c.want)
			f.expect("it says "+c.says+": "+out, strings.Contains(out, c.says), true)
		})
	}
}

// A story held on the top rung keeps its builder, and next names it for the lead. A reset gives its kind back and
// leaves the kept findings, which then go to the builder as a first round, and hold it again when _top-rung-hold
// is given them. If one of those reads or writes the hold otherwise, this goes red.
func TestMovedStepUpTopRungHoldAndReset(t *testing.T) {
	t.Parallel()
	f := movedStepUpTopRung(t, "", "ready", 1)
	// herdr lists b1's tab, so a close of the builder would go through, and be logged.
	writeExecutable(t, filepath.Join(f.root, "bin", "herdr"), strings.Replace(f.read("bin/herdr"), "\n",
		"\n"+`[ "$1 $2" != "tab list" ] || { echo '{"result":{"tabs":[{"tab_id":"w:t1","label":"b1"}]}}'; exit; }`+"\n", 1))
	kept := filepath.Join(f.proj, ".swarm", "briefs", "b1.held-findings.md")
	held := func(want ...string) {
		t.Helper()
		f.expect("the held lines", f.logged("held", "b1"), want)
		f.expect("the kept findings", f.read("proj/.swarm/briefs/b1.held-findings.md"), "fix the guard\n")
	}
	const second = "ok (top-rung: findings round 2 on opus)"
	_, code := f.tell("b1", "findings", "fix the guard")
	f.expect("the exit, and the closes", fmt.Sprint(code, strings.Count(f.read("calls"), " close ")), "1 0")
	held(second)
	f.remove("proj/docs/epics/e.md") // an epic to plan comes before the lead's stories
	next, _ := f.swarm(nil, "next")
	f.expect("next names it: "+next, strings.HasPrefix(next, "held b1 (top-rung), exit: swarm.sh reset b1 <reason>\nescalated b1\nb1 is held (top-rung): "), true)
	out, code := f.swarm(nil, "reset", "b1", "rescoped")
	state := f.read("proj/.swarm/board-state/stories/b1")
	f.expect("the reset: "+out, fmt.Sprint(code, f.logged("reset:held", "b1"), strings.Contains(state, "kind: lead")), "0 [ok (rescoped)] false")
	out, code = f.swarm(nil, "tell", "b1", "findings", kept)
	f.expect("the kept findings' tell: "+out, fmt.Sprint(code, f.prompts("w:9")), "0 1")
	held(second)
	out, code = f.swarm(nil, "_top-rung-hold", "b1", kept, "2")
	f.expect("the second hold's exit: "+out, code, 0)
	held(second, second)
}

// A findings tell that steps the build up in place of being sent ends the review round, on its own line. If that
// line loses its round= or verdict=, this goes red.
func TestMovedStepUpTellEndsItsRound(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), movedAgentsLadder, "sonnet")
	r.write("fix.md", "fix it\n")
	r.sh(movedAgentsTold)
	code, out := r.run(nil, "tell", "s", "findings", r.root+"/fix.md")
	r.is("the exit and the step-up", fmt.Sprint(code, " ", r.events("escalate", "s")), "1 ok (findings-3: sonnet -> opus)")
	if lines := mainLoggedLines(t, r.proj); !slices.ContainsFunc(lines, func(l string) bool {
		return strings.HasPrefix(l, "tell:findings|s|") && strings.Contains(l, "it was stepped up") && strings.HasSuffix(l, " ~~ round=3 verdict=findings")
	}) {
		t.Errorf("logged %q; want the tell's line to say it was stepped up and end round=3 verdict=findings; it printed:\n%s", lines, out)
	}
}

// The goal of a findings tell goes to the pane the tell was sent to, TELL_PANE, not to the one the builder is
// listed in, and stops after the goal setting's turns. If _findings-goal reads either elsewhere, this goes red.
func TestMovedStepUpFindingsGoal(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), "goal = 4\n", "sonnet")
	r.sh(movedAgentsQuick + `echo sess-s > "$R/sid"; sed -i.x s/idle/busy/ "$R/claude.json"`)
	code, out := r.run([]string{"TELL_PANE=w:7"}, "_findings-goal", "s", strconv.FormatInt(time.Now().Unix(), 10), r.root+"/goal.md", "review")
	if n := r.calls("agent prompt w:7 /goal The goal: the review agent's findings, sent to you just before this goal, are addressed"); code != 0 || n != 1 {
		t.Errorf("exit %d with %d goals sent to w:7, want 0 and one:\n%s\n%s", code, n, out, r.read("herdr.log"))
	}
	r.says(r.read("goal.md"), "It is met once both hold, or stop after 4 more turns.")
}

// _restart-session and _stall-reads only read, so a run of either logs no line. If bin/readonly/ loses the file that
// says so, each run adds one to events.tsv, and this goes red.
func TestMovedStepUpReadsLogNothing(t *testing.T) {
	for _, name := range []string{"_restart-session", stepUpStallReads} {
		if !isReadOnly(store.Files{}, readOnlyHome, name) {
			t.Errorf("a run of %s is logged; want it read-only", name)
		}
	}
}
