package main

// These tests run wait's --lead form (lead_wait.go) over a stub project, with gh and herdr stubs on PATH
// and the real ps: each step of internal/leadwait's Deps filled as the form fills it. The loop's order,
// cadence and lines are leadwait's own tests'; these hold the wiring, and the failure rule of each read
// the shell's failed-entry cases held, which lw-switch retired.

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/leadwait"
)

// leadWaitTestFix is one stub project: its folder, the plugin root whose swarm.sh logs each bridge call
// and answers nothing, and the stubs' folder, whose gh and herdr log each call to <root>/<name>.log.
type leadWaitTestFix struct {
	root, proj, home, bin string
	env                   []string
}

// leadWaitTestGh answers the heads pass's reads from files under $LEADWAIT_ROOT: repo view names o/r; pr
// list prints prs.json (else none) and fails while pr-list.fail exists; pr view prints head, as gh's --jq
// filter joins the head, the state, the base and the file count, and fails while view.fail exists; a
// graphql read of a PR's review threads finds none open. Every other call fails. Each call is logged to
// gh.log.
const leadWaitTestGh = `#!/bin/sh
echo "$*" >> "$LEADWAIT_ROOT/gh.log"
case "$1 $2" in
  "repo view") echo o/r ;;
  "pr list") [ ! -e "$LEADWAIT_ROOT/pr-list.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
             cat "$LEADWAIT_ROOT/prs.json" 2>/dev/null || echo '[]' ;;
  "pr view") [ ! -e "$LEADWAIT_ROOT/view.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
             echo "` + leadWaitTestHead + ` OPEN main 1" ;;
  "api graphql") case "$*" in
                   *reviewThreads*) echo '{"data":{"repository":{"pullRequest":{"headRefOid":"` + leadWaitTestHead +
	`","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}' ;;
                   *) exit 1 ;;
                 esac ;;
  *) echo "stub: gh $*" >&2; exit 1 ;;
esac
`

// leadWaitTestSwarm is the plugin root's swarm.sh, which the bridges run: a _fix-main run logs its two variables too, and so does a review-agent run, each
// only once it has sent itself HUP, INT and QUIT, so only a run that started with all three ignored, as
// bash's nohup ... & started it, logs them; every other call answers nothing. Each call is logged to swarm.log.
const leadWaitTestSwarm = `#!/bin/bash
echo "$*" >> "$LEADWAIT_ROOT/swarm.log"
case "$1" in _fix-main|review-agent) kill -HUP $$; kill -INT $$; kill -QUIT $$ ;; esac
[ "$1" != _fix-main ] || echo "fix-env $SWARM_PROJECT $SWARM_FIX_MAIN_LOG_SECONDS" >> "$LEADWAIT_ROOT/swarm.log"
[ "$1" != review-agent ] || echo "restart-env $SWARM_PROJECT $SWARM_START_TRY" >> "$LEADWAIT_ROOT/swarm.log"
exit 0
`

// leadWaitTestHead is the PR head the gh stub names, and leadWaitTestURL its PR.
const (
	leadWaitTestHead = "1111111111111111111111111111111111111111"
	leadWaitTestURL  = "https://github.com/o/r/pull/7"
)

// leadWaitTestHerdr lists no agent; while herdr.hang exists, each call writes its pid to herdr.pid and
// hangs.
const leadWaitTestHerdr = `#!/bin/sh
echo "$*" >> "$LEADWAIT_ROOT/herdr.log"
if [ -e "$LEADWAIT_ROOT/herdr.hang" ]; then echo $$ > "$LEADWAIT_ROOT/herdr.pid"; exec sleep 60; fi
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  *) exit 1 ;;
esac
`

// newLeadWaitTestFix makes a project with a git origin of o/r, a board and the stubs, and the frame
// bash hands the binary, with the drive off and one-second polls.
func newLeadWaitTestFix(t *testing.T) *leadWaitTestFix {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &leadWaitTestFix{root: root, proj: filepath.Join(root, "proj"), home: filepath.Join(root, "home"), bin: filepath.Join(root, "bin")}
	for _, d := range []string{filepath.Join(f.proj, "docs", "stories"), filepath.Join(f.proj, ".swarm", "state"), filepath.Join(f.home, "bin"), f.bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, filepath.Join(f.home, "bin", "swarm.sh"), leadWaitTestSwarm)
	writeExecutable(t, filepath.Join(f.bin, "gh"), leadWaitTestGh)
	writeExecutable(t, filepath.Join(f.bin, "herdr"), leadWaitTestHerdr)
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/o/r.git"}} {
		cmd := exec.Command("git", append([]string{"-C", f.proj}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	lead := filepath.Join(f.proj, ".swarm", "lead")
	f.env = []string{
		"PATH=" + f.bin + ":/usr/bin:/bin", "LEADWAIT_ROOT=" + root, "HOME=" + root, "GH_CONFIG_DIR=" + root,
		envHome + "=" + f.home, envProject + "=" + f.proj, envBoard + "=" + filepath.Join(f.proj, "docs"),
		envBoardRel + "=docs/", envBoardInRepo + "=1",
		frameEnvEventsLog + "=" + filepath.Join(f.proj, ".swarm", "events.tsv"),
		frameEnvAgentsLog + "=" + filepath.Join(f.proj, ".swarm", "agents.tsv"),
		frameEnvClaudeProjects + "=" + filepath.Join(root, "claude"),
		frameEnvAgentNameMax + "=32", frameEnvAgentKinds + "=code docs chore", frameEnvBuilderRoles + "=code docs",
		frameEnvNoAgentStarts + "=story agent", frameEnvBacklogConductor + "=conduct-backlog",
		frameEnvStateDir + "=" + filepath.Join(f.proj, ".swarm", "state"), frameEnvLeadDir + "=" + lead,
		frameEnvLeadManual + "=" + filepath.Join(lead, "manual"), frameEnvPaneDir + "=" + filepath.Join(f.proj, ".swarm", "panes"),
		frameEnvHerdrListWait + "=30", frameEnvEnvReadyMs + "=1000", frameEnvHerdrStartMs + "=1000",
		frameEnvPromptTimeoutMs + "=1000", frameEnvSlowPromptTimeoutMs + "=1000", frameEnvStartsPerReview + "=3",
		envCfgPrefix + "question_minutes=30", envCfgPrefix + "queue_minutes=30", envCfgPrefix + "max_load=off",
		envCfgPrefix + "merge=human", envCfgPrefix + "stall_minutes=105", envCfgPrefix + reviewThreadsBotsKey + "=machine",
		leadEnvDrive + "=off", leadEnvPoll + "=1", "SWARM_NOTIFY=off",
	}
	return f
}

// story writes a story file on the board.
func (f *leadWaitTestFix) story(t *testing.T, slug, frontMatter string) {
	t.Helper()
	nextTestWrite(t, filepath.Join(f.proj, "docs", "stories", slug+".md"), "---\nkind: code\n"+frontMatter+"---\n")
}

// path is rel under the project.
func (f *leadWaitTestFix) path(rel string) string { return filepath.Join(f.proj, rel) }

// read is rel's text under the project, "" when it is not there.
func (f *leadWaitTestFix) read(rel string) string {
	b, _ := os.ReadFile(f.path(rel))
	return string(b)
}

// call is a call of wait with args over the fixture's frame and the real store; PATH and the stubs'
// root are set for the test, as the adapters read them from the process.
func (f *leadWaitTestFix) call(t *testing.T, extra []string, args ...string) (*call, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	env := append(slices.Clone(f.env), extra...)
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == "PATH" || k == "LEADWAIT_ROOT" || k == "HOME" || k == "GH_CONFIG_DIR" {
			t.Setenv(k, v)
		}
	}
	t.Setenv("HERDR_PANE_ID", "")
	var out, errs bytes.Buffer
	return &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, frame: readFrame(env), store: store.Files{}}, &out, &errs
}

// run is one in-process run of the form's loop with the fixture's frame, signals from sigs.
func (f *leadWaitTestFix) run(t *testing.T, sigs chan leadwait.Signal, timeout string, extra ...string) (code int, out, errs string) {
	t.Helper()
	c, o, e := f.call(t, extra, leadWaitFlag, timeout)
	code = leadWaitRun(c, sigs, timeout)
	return code, o.String(), e.String()
}

// leadWaitTestDeps is the form's Deps for one run over the fixture, for a test to wrap one step of.
func (f *leadWaitTestFix) deps(t *testing.T, sigs chan leadwait.Signal, extra ...string) (*leadWaitWire, leadwait.Deps, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	c, o, e := f.call(t, extra, leadWaitFlag)
	w, err := newLeadWaitWire(c, sigs)
	if err != nil {
		t.Fatalf("newLeadWaitWire: %v", err)
	}
	return w, w.deps(), o, e
}

// runDeps runs leadwait.Run over d for one read (timeout 0), the settings as the form reads them.
func (f *leadWaitTestFix) runDeps(w *leadWaitWire, d leadwait.Deps) int {
	s := w.env.settings
	s.Timeout = "0"
	return leadwait.Run(s, d)
}

// If the form read the queue through any other step order, saved no seen on a quiet first read, printed a
// line already seen, or filled the held: producer wrong, the lead would be woken for what it already
// knows or not for a new hold: this goes red.
func TestLeadWaitHeldStory(t *testing.T) {
	f := newLeadWaitTestFix(t)
	f.story(t, "x", "status: ready\nheld_for: paused\n")
	code, out, errs := f.run(t, nil, "0")
	if code != 1 || out != "" {
		t.Fatalf("wait --lead 0 on a first read: code %d, stdout %q, stderr %q; want 1 and nothing printed", code, out, errs)
	}
	if seen := f.read(".swarm/lead/seen"); seen != "held: x (paused)\n" {
		t.Errorf("seen after the first read = %q, want the held line saved", seen)
	}
	if f.read(".swarm/lead/pid") != "" {
		t.Errorf("the pid file stands after the run; want it released")
	}
	// A project whose seen is there, with a hold that is new to it.
	f = newLeadWaitTestFix(t)
	nextTestWrite(t, f.path(".swarm/lead/seen"), "")
	f.story(t, "x", "status: ready\nheld_for: paused\n")
	code, out, errs = f.run(t, nil, "0")
	if code != 0 || out != "held: x (paused)\n" {
		t.Errorf("wait --lead 0 with a new held story: code %d, stdout %q, stderr %q; want 0 and its held: line alone", code, out, errs)
	}
	if ev := f.read(".swarm/events.tsv"); !strings.Contains(ev, "\tlead-woken\tx\t") || !strings.HasSuffix(ev, "\tok (held)\n") {
		t.Errorf("events.tsv = %q, want a lead-woken line for x", ev)
	}
}

// If the form handed the loop no clock, no pause or a poll it does not read, wait --lead 1100 would not
// end at its timeout with the timeout: line: this goes red.
func TestLeadWaitTimeout(t *testing.T) {
	f := newLeadWaitTestFix(t)
	start := time.Now()
	code, out, errs := f.run(t, nil, "1100")
	if want := "timeout: nothing new in 1 min, exit: swarm.sh wait --lead\n"; code != 1 || out != want {
		t.Errorf("wait --lead 1100: code %d, stdout %q, stderr %q; want 1 and %q", code, out, errs, want)
	}
	if took := time.Since(start); took < time.Second || took > 20*time.Second {
		t.Errorf("wait --lead 1100 took %v; want about two polls", took)
	}
}

// leadWaitTestLog is a stub's log under root, "" when it logged nothing.
func leadWaitTestLog(root, name string) string {
	b, _ := os.ReadFile(filepath.Join(root, name))
	return string(b)
}

// write makes rel under the fixture's root hold text.
func (f *leadWaitTestFix) write(t *testing.T, rel, text string) {
	t.Helper()
	nextTestWrite(t, filepath.Join(f.root, rel), text)
}

// review puts story slug in review with its PR, which waits on the user's merge.
func (f *leadWaitTestFix) review(t *testing.T, slug string) {
	t.Helper()
	f.story(t, slug, "status: review\nprs: "+leadWaitTestURL+"\n")
}

// If the heads pass did not run its _lead-heads in-process over the waiting PRs, or a pass whose gh read
// failed let the queue drop the merge: line the last good pass read green, a green PR waiting on the
// user would leave seen, and print again as new on the next good poll: this goes red.
func TestLeadWaitHeadsFaultKeepsMergeLines(t *testing.T) {
	f := newLeadWaitTestFix(t)
	f.review(t, "s")
	// The head's CI was read green before and seen holds its line, so the pass reads only its head.
	merge := "merge: s " + leadWaitTestURL
	nextTestWrite(t, f.path(".swarm/lead/green"), leadWaitTestURL+" "+leadWaitTestHead+"\n")
	nextTestWrite(t, f.path(".swarm/lead/seen"), merge+"\n")
	if code, out, errs := f.run(t, nil, "0"); code != 1 || out != "" {
		t.Fatalf("the good poll: code %d, stdout %q, stderr %q; want nothing new", code, out, errs)
	}
	if got := f.read(".swarm/lead/heads"); got != "green "+merge+"\n" {
		t.Fatalf("verdicts after the good pass = %q, want the PR green", got)
	}
	if seen := f.read(".swarm/lead/seen"); seen != merge+"\n" {
		t.Fatalf("seen after the good pass = %q, want %q", seen, merge)
	}
	f.write(t, "view.fail", "")
	code, out, errs := f.run(t, nil, "0")
	if code != 1 || out != "" {
		t.Errorf("a poll whose heads read fails: code %d, stdout %q, stderr %q; want 1 and nothing new", code, out, errs)
	}
	if seen := f.read(".swarm/lead/seen"); seen != merge+"\n" {
		t.Errorf("seen after the failed pass = %q, want the merge: line the last good pass had", seen)
	}
}

// If the form made a fresh run memory each heads pass, every pass would read each repo's name from gh
// again, where bash's LEAD_REPOS read it once a run: this goes red.
func TestLeadWaitHeadsMemoryHeldForTheRun(t *testing.T) {
	f := newLeadWaitTestFix(t)
	f.story(t, "s", "status: ready\n")
	// A TERM sent as the second heads pass reads the PRs ends the run once that read is done, however long a
	// pass takes on a busy machine; the timeout is far past it.
	sigs := make(chan leadwait.Signal, 1)
	w, d, out, errs := f.deps(t, sigs, leadEnvHeadsEvery+"=1")
	openPRs, passes := d.OpenPRs, 0
	d.OpenPRs = func() ([]byte, error) {
		if passes++; passes == 2 {
			sigs <- leadwait.SigTERM
		}
		return openPRs()
	}
	s := w.env.settings
	s.Timeout = "60000"
	defer w.sleepsEnd()
	if code := leadwait.Run(s, d); code != 143 || passes != 2 {
		t.Fatalf("wait --lead: code %d after %d heads passes, stdout %q, stderr %q; want the TERM's 143 after 2", code, passes, out, errs)
	}
	log := leadWaitTestLog(f.root, "gh.log")
	if lists, views := strings.Count(log, "pr list -R o/r "), strings.Count(log, "repo view "); lists < 2 || views != 1 {
		t.Errorf("gh.log over %d heads passes holds %d repo views; want one a run:\n%s", lists, views, log)
	}
}

// leadWaitTestConflict is a pr list answer of one story PR that conflicts with its base.
const leadWaitTestConflict = `[{"url":"` + leadWaitTestURL + `","headRefName":"story/c","headRefOid":"` + leadWaitTestHead +
	`","mergeable":"CONFLICTING","createdAt":"2026-01-01T00:00:00Z","statusCheckRollup":[],"isCrossRepository":false}]`

// conflictSeen seeds pr-heads with story slug's conflict on leadWaitTestHead first seen a minute ago,
// before this run's first heads pass, so the first pass to read it CONFLICTING prints its conflict: line.
func (f *leadWaitTestFix) conflictSeen(t *testing.T, slug string) {
	t.Helper()
	ago := strconv.FormatInt(clock.Real().Unix()-60, 10)
	nextTestWrite(t, f.path(".swarm/lead/pr-heads"), slug+" "+leadWaitTestHead+" "+ago+" "+ago+"\n")
}

// If a failed read of the open story PRs replaced the rows the PR lines read, or the poll dropped the
// conflict: line the last good poll printed, a conflict would print again once the read came back: this
// goes red.
func TestLeadWaitOpenPRsFaultKeepsRows(t *testing.T) {
	f := newLeadWaitTestFix(t)
	f.story(t, "c", "status: ready\n")
	f.write(t, "prs.json", leadWaitTestConflict)
	f.conflictSeen(t, "c")
	code, out, errs := f.run(t, nil, "0")
	if code != 0 || !strings.HasPrefix(out, "conflict: c "+leadWaitTestURL) {
		t.Fatalf("the good poll: code %d, stdout %q, stderr %q; want its conflict: line", code, out, errs)
	}
	rows, line := f.read(".swarm/lead/prs"), strings.TrimSuffix(out, "\n")
	w, d, o, e := f.deps(t, nil)
	d.OpenPRs = func() ([]byte, error) { return nil, os.ErrDeadlineExceeded }
	if code := f.runDeps(w, d); code != 1 || o.Len() != 0 {
		t.Errorf("a poll whose open-PR read fails: code %d, stdout %q, stderr %q; want 1 and nothing new", code, o, e)
	}
	if got := f.read(".swarm/lead/prs"); got != rows {
		t.Errorf("rows after the failed read = %q, want the last good pass's %q", got, rows)
	}
	if seen := f.read(".swarm/lead/seen"); !strings.Contains(seen, line+"\n") {
		t.Errorf("seen after the failed read = %q, want the conflict: line kept", seen)
	}
}

// If a failed events or bases read ended the poll, or skipped the queue, a new held story would not wake
// the lead while the read failed: this goes red.
func TestLeadWaitEventsAndBasesFaultsGoOn(t *testing.T) {
	for _, step := range []string{"events", "bases"} {
		t.Run(step, func(t *testing.T) {
			f := newLeadWaitTestFix(t)
			nextTestWrite(t, f.path(".swarm/lead/seen"), "")
			f.story(t, "x", "status: ready\nheld_for: paused\n")
			w, d, o, e := f.deps(t, nil)
			ran := false
			switch step {
			case "events":
				d.Events = func() bool { ran = true; return false }
			case "bases":
				d.Bases = func() error { ran = true; return os.ErrDeadlineExceeded }
			}
			if code := f.runDeps(w, d); !ran || code != 0 || o.String() != "held: x (paused)\n" {
				t.Errorf("a poll whose %s read fails: ran %v, code %d, stdout %q, stderr %q; want the held: line", step, ran, code, o, e)
			}
		})
	}
}

// If a queue whose read failed (the holds, read twice, the second time failing) let the poll save seen,
// or let the run end with any other code than the read's, the lead would lose what the last good poll
// saw: this goes red.
func TestLeadWaitQueueFaultKeepsSeen(t *testing.T) {
	f := newLeadWaitTestFix(t)
	f.story(t, "c", "status: ready\n")
	nextTestWrite(t, f.path(".swarm/board-state/stories/c"), "protected: x\n")
	f.write(t, "prs.json", leadWaitTestConflict)
	f.conflictSeen(t, "c")
	if code, out, errs := f.run(t, nil, "0"); code != 0 || out == "" {
		t.Fatalf("the good poll: code %d, stdout %q, stderr %q; want its lines", code, out, errs)
	}
	seen := f.read(".swarm/lead/seen")
	f.story(t, "x", "status: ready\nheld_for: paused\n")
	state := f.path(".swarm/board-state/stories/c")
	leadReadsTestLock(t, state)
	code, out, errs := f.run(t, nil, "0")
	if code != 1 || out != "wait-failed: exit 1, exit: swarm.sh wait --lead\n" || !strings.Contains(errs, "protected_holds exited 1") {
		t.Errorf("a poll whose holds read fails: code %d, stdout %q, stderr %q; want 1, the wait-failed: line and why", code, out, errs)
	}
	if err := os.Chmod(state, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := f.read(".swarm/lead/seen"); got != seen {
		t.Errorf("seen after the failed queue = %q, want the last good poll's %q", got, seen)
	}
	// The queue's own failure, through the step, holds the same.
	w, d, o, _ := f.deps(t, nil)
	d.Queue = func(int64) (string, int) { return "held: x (paused)", 3 }
	if code := f.runDeps(w, d); code != 3 || o.String() != "wait-failed: exit 3, exit: swarm.sh wait --lead\n" {
		t.Errorf("a queue that fails with 3: code %d, stdout %q; want 3 and the wait-failed: line", code, o)
	}
	if got := f.read(".swarm/lead/seen"); got != seen {
		t.Errorf("seen after the queue failed = %q, want the last good poll's %q", got, seen)
	}
}

// If the usage step waited on a hung estimate past USAGE_WAIT, or printed its line or no warning once
// cut, a hung read of the session logs would hold every poll: this goes red.
func TestLeadWaitUsageCutAtItsBound(t *testing.T) {
	f := newLeadWaitTestFix(t)
	nextTestWrite(t, f.path(".swarm/lead/seen"), "")
	hang := make(chan struct{})
	defer close(hang)
	defer func(run func(*call) int, wait time.Duration) { leadWaitUsageRun, leadWaitUsageWait = run, wait }(leadWaitUsageRun, leadWaitUsageWait)
	leadWaitUsageRun = func(c *call) int {
		_, _ = io.WriteString(c.stdout, "usage: estimate 99% of the week\n")
		<-hang
		return 0
	}
	leadWaitUsageWait = 200 * time.Millisecond
	type result struct {
		code      int
		out, errs string
	}
	done := make(chan result, 1)
	go func() {
		code, out, errs := f.run(t, nil, "0", envCfgPrefix+leadWaitUsageKey+"=80")
		done <- result{code, out, errs}
	}()
	select {
	case r := <-done:
		want := "warning: wait --lead could not read the usage estimate (exit 142), so this poll has no usage: line\n"
		if r.code != 1 || r.out != "" || !strings.Contains(r.errs, want) {
			t.Errorf("a hung estimate: code %d, stdout %q, stderr %q; want 1, no usage: line and %q", r.code, r.out, r.errs, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the poll still waits on a hung usage estimate 10 s on; want it cut at USAGE_WAIT")
	}
	// While a cut estimate still runs, the next poll starts no other: each warns as cut.
	var calls atomic.Int32
	leadWaitUsageRun = func(c *call) int { calls.Add(1); <-hang; return 0 }
	w, _, _, e := f.deps(t, nil, envCfgPrefix+leadWaitUsageKey+"=80")
	for range 3 {
		if line := w.usage(); line != "" {
			t.Errorf("a poll with a hung estimate printed %q; want no usage: line", line)
		}
	}
	if calls.Load() != 1 || strings.Count(e.String(), "(exit 142)") != 3 {
		t.Errorf("three polls over a hung estimate started %d and warned %q; want one started and three warnings", calls.Load(), e)
	}
}

// If a drive tick that failed ended the poll, or said nothing, a drive that cannot run would hide the
// queue from the lead: this goes red.
func TestLeadWaitTickFaultWarns(t *testing.T) {
	f := newLeadWaitTestFix(t)
	nextTestWrite(t, f.path(".swarm/lead/seen"), "")
	f.story(t, "x", "status: ready\nheld_for: paused\n")
	w, d, o, e := f.deps(t, nil, leadEnvDrive+"=on")
	d.Tick = func(bool) int { return 1 }
	code := f.runDeps(w, d)
	if want := "warning: wait --lead: the drive's tick failed (exit 1); the wait goes on\n"; code != 0 || o.String() != "held: x (paused)\n" || !strings.Contains(e.String(), want) {
		t.Errorf("a failed tick: code %d, stdout %q, stderr %q; want the held: line and %q", code, o, e, want)
	}
}

// leadWaitTestStart starts the test binary as `swarm.sh wait <args>`, so ps shows the command lead_holder
// looks for, over the fixture's frame with extra, its stdout and stderr to buffers.
func (f *leadWaitTestFix) start(t *testing.T, extra []string, args ...string) (*exec.Cmd, *bytes.Buffer) {
	t.Helper()
	return f.startShut(t, false, extra, args...)
}

// startShut is start, and with shut a stdout that takes no write, as a closed terminal's: a /dev/null open to
// read, since Go opens /dev/null to write in place of a stdout closed at the start.
func (f *leadWaitTestFix) startShut(t *testing.T, shut bool, extra []string, args ...string) (*exec.Cmd, *bytes.Buffer) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"wait"}, args...)...)
	cmd.Args[0] = filepath.Join(f.home, "bin", "swarm.sh")
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARMDEV_") || strings.HasPrefix(kv, "SWARM_") || strings.HasPrefix(kv, "HERDR_")
	})
	cmd.Env = append(append(append(base, runMainEnv+"=1"), f.env...), extra...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if shut {
		null, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = null.Close() }()
		cmd.Stdout = null
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// leadWaitTestExit reaps it; one a test left running is killed here.
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	return cmd, &out
}

// waitPid waits up to 10 s for the pid file to name pid.
func (f *leadWaitTestFix) waitPid(t *testing.T, pid int) {
	t.Helper()
	for range 100 {
		if strings.TrimSpace(f.read(".swarm/lead/pid")) == strconv.Itoa(pid) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("the pid file never named %d: %q", pid, f.read(".swarm/lead/pid"))
}

// leadWaitTestExit is cmd's exit code once it ends, within 10 s.
func leadWaitTestExit(t *testing.T, cmd *exec.Cmd) int {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		return 0
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("the run did not end within 10 s, and was killed (%v)", <-done)
	}
	return -1
}

// If the form did not catch one of leadSignals' signals, or said the wrong line on it, a run that a newer one
// replaced or a signal ended would end as a kill does, with no line and its pid file left; and if a line it
// could not write changed its exit, a run whose terminal closed would not exit as the signal says: this goes red.
func TestLeadWaitUsr1Replaced(t *testing.T) {
	// A test run started with INT or HUP ignored, as a background job is, would start the runs so too, and
	// leadSignals leaves those ignored: caught here, each run starts with them at their default.
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(caught)
	const replaced = "replaced: a newer wait --lead watches now\n"
	failed := func(code string) string { return "wait-failed: exit " + code + ", exit: swarm.sh wait --lead\n" }
	for _, c := range []struct {
		name string
		sig  syscall.Signal
		shut bool // the run's stdout takes no write
		code int
		out  string
	}{
		{"USR1", syscall.SIGUSR1, false, 143, replaced},
		{"INT", syscall.SIGINT, false, 130, failed("130")},
		{"HUP", syscall.SIGHUP, false, 129, failed("129")},
		{"TERM", syscall.SIGTERM, false, 143, failed("143")},
		{"HUP with no stdout", syscall.SIGHUP, true, 129, ""},
		{"USR1 with no stdout", syscall.SIGUSR1, true, 143, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newLeadWaitTestFix(t)
			cmd, out := f.startShut(t, c.shut, nil, "--lead", "20000")
			f.waitPid(t, cmd.Process.Pid)
			if err := cmd.Process.Signal(c.sig); err != nil {
				t.Fatal(err)
			}
			if code := leadWaitTestExit(t, cmd); code != c.code || out.String() != c.out {
				t.Errorf("%s to wait --lead: exit %d, output %q; want %d and %q", c.name, code, out, c.code, c.out)
			}
			if pid := f.read(".swarm/lead/pid"); pid != "" {
				t.Errorf("the pid file after %s holds %q; want it gone", c.name, pid)
			}
		})
	}
}

// If the form's lock were not pidlock.Lead with its USR1 filled, a second wait --lead would wait on the
// first or run beside it: this goes red.
func TestLeadWaitSecondRunTakesOver(t *testing.T) {
	f := newLeadWaitTestFix(t)
	first, out := f.start(t, nil, "--lead", "20000")
	f.waitPid(t, first.Process.Pid)
	code, said, errs := f.run(t, nil, "0")
	if code != 1 || said != "" || !strings.Contains(errs, "stopping the earlier run (pid "+strconv.Itoa(first.Process.Pid)+")") {
		t.Errorf("the second run: code %d, stdout %q, stderr %q; want it to stop the first and read once", code, said, errs)
	}
	if code := leadWaitTestExit(t, first); code != 143 || out.String() != "replaced: a newer wait --lead watches now\n" {
		t.Errorf("the first run: exit %d, output %q; want 143 and the replaced: line", code, out)
	}
}

// If an argv with --lead elsewhere, last, lost the wait-failed: line bash's wait_lead_form traps said
// after wait's other form, or one with --until-report last said it, or --past beside a leading --lead
// were not refused under the form's lines, or --stall --lead watched the board: this goes red.
func TestLeadWaitOtherForms(t *testing.T) {
	f := newLeadWaitTestFix(t)
	env := append(slices.Clone(f.env), "HERDR_ENV=")
	// --lead elsewhere, and last: wait's other form dies, and the form says the wait-failed: line after it,
	// as bash's traps did around it.
	code, out, errs := runMain(t, env, "", "wait", "x", "--lead")
	if code != 1 || out != "wait-failed: exit 1, exit: swarm.sh wait --lead\n" || !strings.Contains(errs, "swarm: ") {
		t.Errorf("wait x --lead: code %d, stdout %q, stderr %q; want wait's other form to die, then one wait-failed: line", code, out, errs)
	}
	code, out, errs = runMain(t, env, "", "wait", "--past", "abc", "x", "--lead")
	if code != 1 || out != "wait-failed: exit 1, exit: swarm.sh wait --lead\n" || !strings.Contains(errs, "takes no --lead") {
		t.Errorf("wait --past abc x --lead: code %d, stdout %q, stderr %q; want 1, the refusal and one wait-failed: line", code, out, errs)
	}
	// --lead after --stall is taken for the agent's name, and no agent has it. It needs a herdr pane,
	// which the test says itself: CI's runner is in none.
	code, out, errs = runMain(t, append(slices.Clone(f.env), "HERDR_ENV=1"), "", "wait", "--stall", "--lead")
	if code != 1 || out != "wait-failed: exit 1, exit: swarm.sh wait --lead\n" || !strings.Contains(errs, "--lead: no agent") {
		t.Errorf("wait --stall --lead: code %d, stdout %q, stderr %q; want no agent of that name, then one wait-failed: line", code, out, errs)
	}
	// --until-report last: no lead line, as bash set no traps.
	code, out, _ = runMain(t, env, "", "wait", "x", "--lead", "--until-report")
	if code != 1 || out != "" {
		t.Errorf("wait x --lead --until-report: code %d, stdout %q; want 1 and no line", code, out)
	}
	code, out, errs = runMain(t, env, "", "wait", "--lead", "--past", "abc", "x")
	if code != 1 || out != "wait-failed: exit 1, exit: swarm.sh wait --lead\n" || !strings.Contains(errs, "takes no --lead") {
		t.Errorf("wait --lead --past abc x: code %d, stdout %q, stderr %q; want 1, the refusal and one wait-failed: line", code, out, errs)
	}
	// With --until-report last, bash sets no traps: the refusal says no line.
	code, out, errs = runMain(t, env, "", "wait", "--lead", "--past", "abc", "x", "--until-report")
	if code != 1 || out != "" || !strings.Contains(errs, "takes no --until-report") {
		t.Errorf("wait --lead --past abc x --until-report: code %d, stdout %q, stderr %q; want 1, the refusal and no line", code, out, errs)
	}
}

// If the fix-main start took FixStart's argv at the wrong places, dropped its variables or its log,
// started the run with HUP, INT or QUIT not ignored, or named the repo from anything but the run memory, a
// red base head would start no fix-main run, the wrong one, or one with other signals than bash's
// nohup ... & gave it: this goes red.
func TestLeadWaitFixRunStarts(t *testing.T) {
	f := newLeadWaitTestFix(t)
	// The fix run reads the process list through ps on PATH, and waits while any process on the machine
	// runs a swarm.sh merge of an o/r PR, as other tests' do: a ps of the test's own shows no merge.
	writeExecutable(t, filepath.Join(f.bin, "ps"), "#!/bin/sh\necho '1 /sbin/launchd'\n")
	sha := strings.Repeat("a", 40)
	nextTestWrite(t, f.path(".swarm/lead/bases"), "o/r main "+sha+" red 100\n")
	w, _, _, _ := f.deps(t, nil)
	w.mem.Repos = ". o/r\n"
	if err := w.fixRuns(); err != nil {
		t.Fatal(err)
	}
	want, env := "_fix-main . main "+sha+"\n", "fix-env "+f.proj+" 60\n"
	leadWaitTestLogged(f.root, env)
	got := leadWaitTestLog(f.root, "swarm.log")
	if !strings.Contains(got, want) || !strings.Contains(got, env) {
		t.Errorf("swarm.log = %q, want the run %q with %q", got, want, env)
	}
	if row := strings.Fields(f.read(".swarm/lead/fixes")); len(row) != 8 || row[4] != "1" || row[7] != "run" {
		t.Errorf("fixes = %q, want one run started for the head", f.read(".swarm/lead/fixes"))
	}
	if log := f.read(".swarm/lead/fix-main-aaaaaaa.log"); !strings.Contains(log, "run 1 of 2") {
		t.Errorf("the run's log = %q, want its start line", log)
	}
}

// If the no-agent lines' review restart took Restart's argv at the wrong places, dropped its two
// variables, its output file or its pid file, started its run with HUP, INT or QUIT not ignored, or
// asked a bash arm for it, a review agent whose start was cut short would start nowhere, in the
// wrong project or at the wrong try, or with other signals than bash's nohup ... & gave it: this goes red.
func TestLeadWaitReviewRestartStarts(t *testing.T) {
	f := newLeadWaitTestFix(t)
	nextTestWrite(t, f.path(".swarm/events.tsv"), "2026-12-23T10:00:00Z\treview-agent\ts1\t-\t"+
		"review-agent: review-s1 did not start for "+leadWaitTestURL+" (try 1 of 3)\n")
	c, _, _ := f.call(t, nil)
	x, err := newNoAgentWire(c)
	if err != nil {
		t.Fatal(err)
	}
	if !x.restart(3)("s1", leadWaitTestURL, 2) {
		t.Fatal("the restart at try 2 started nothing")
	}
	want, env := "review-agent s1 "+leadWaitTestURL+"\n", "restart-env "+f.proj+" 2\n"
	leadWaitTestLogged(f.root, env)
	got := leadWaitTestLog(f.root, "swarm.log")
	if !strings.Contains(got, want) || !strings.Contains(got, env) || strings.Contains(got, "review-restart") {
		t.Errorf("swarm.log = %q, want the run %q with %q and no review-restart arm", got, want, env)
	}
	if pid := strings.TrimSpace(f.read(".swarm/lead/review-s1.restart.pid")); pid == "" || strings.Trim(pid, "0123456789") != "" {
		t.Errorf("the restart's pid file = %q, want its pid", pid)
	}
	if _, err := os.Stat(f.path(".swarm/lead/review-s1.restart")); err != nil {
		t.Errorf("the restart's output file: %v", err)
	}
	if log := f.read(".swarm/events.tsv"); !strings.Contains(log, "\treview-agent:restart\ts1\t") || !strings.Contains(log, "started (try 2 of 3)") {
		t.Errorf("events.tsv = %q, want the review-agent:restart line at try 2 of 3", log)
	}
	if x.restart(3)("s1", leadWaitTestURL, 2) {
		t.Error("a second restart at try 2, which the first's review-agent:restart line spent, started again")
	}
}

// If the form read the backlog conductor's name only from its frame, wait would need
// internal/framefields' fieldsBacklogEntries to name it; and if it worked the name out other than
// `_conductor backlog` does, its lines would name another agent: this goes red.
func TestLeadWaitBacklogName(t *testing.T) {
	f := newLeadWaitTestFix(t)
	f.env = slices.DeleteFunc(f.env, func(kv string) bool { return strings.HasPrefix(kv, frameEnvBacklogConductor+"=") })
	if code, out, errs := f.run(t, nil, "0"); code != 1 || out != "" {
		t.Fatalf("wait --lead 0 with no backlog name in the frame: code %d, stdout %q, stderr %q; want 1 and nothing printed", code, out, errs)
	}
	c, _, _ := f.call(t, nil, leadWaitFlag)
	w, err := newLeadWaitWire(c, nil)
	if err != nil {
		t.Fatalf("newLeadWaitWire: %v", err)
	}
	if want := conductor.Name(f.proj, leadWaitBacklog); w.backlog != want || c.frame.backlog != want {
		t.Errorf("the backlog name: the form's %q, the frame's %q; want conductor_name backlog's %q", w.backlog, c.frame.backlog, want)
	}
}

// leadWaitTestStartWait is how long a detached start's stub may take to log its last line: a start goes
// through sh, then bash, on a machine other builds load.
const leadWaitTestStartWait = 30 * time.Second

// leadWaitTestLogged waits, up to leadWaitTestStartWait, for swarm.log under root to hold line.
func leadWaitTestLogged(root, line string) {
	for end := time.Now().Add(leadWaitTestStartWait); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if strings.Contains(leadWaitTestLog(root, "swarm.log"), line) {
			return
		}
	}
}

// leadWaitTestStore is the disk store, recording each path written through WriteFile and WritePrivate.
type leadWaitTestStore struct {
	store.Files
	plain, private *[]string
}

func (s leadWaitTestStore) WriteFile(path string, data []byte) error {
	*s.plain = append(*s.plain, path)
	return s.Files.WriteFile(path, data)
}

func (s leadWaitTestStore) WritePrivate(path string, data []byte) error {
	*s.private = append(*s.private, path)
	return s.Files.WritePrivate(path, data)
}

// leadWaitTestGonePid is a pid no process can have, past Linux's highest pid_max and macOS's 99999.
const leadWaitTestGonePid = 4999999

// If the poll wrote its process list, every user's command lines, at the store's default mode, left the
// file once the prompt step ended, or left the one a killed run had written, a token on a command line
// would sit in the project; and if it swept a live run's list, that run's step would lose it: this goes
// red.
func TestLeadWaitPollPsPrivate(t *testing.T) {
	f := newLeadWaitTestFix(t)
	nextTestWrite(t, f.path(".swarm/lead/seen"), "")
	killed := f.path(".swarm/lead"+leadWaitPSFile) + "." + strconv.Itoa(leadWaitTestGonePid)
	live := f.path(".swarm/lead"+leadWaitPSFile) + "." + strconv.Itoa(os.Getppid())
	nextTestWrite(t, killed, "a killed run's list\n")
	nextTestWrite(t, live, "a live run's list\n")
	c, _, _ := f.call(t, nil, leadWaitFlag)
	var plain, private []string
	c.store = leadWaitTestStore{plain: &plain, private: &private}
	w, err := newLeadWaitWire(c, nil)
	if err != nil {
		t.Fatalf("newLeadWaitWire: %v", err)
	}
	f.runDeps(w, w.deps())
	ps := f.path(".swarm/lead"+leadWaitPSFile) + "." + strconv.Itoa(os.Getpid())
	if !slices.Contains(private, ps) || slices.Contains(plain, ps) {
		t.Errorf("the process list %s: written private %v, plain %v; want it through WritePrivate alone", ps, private, plain)
	}
	if _, err := os.Stat(ps); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the process list after the poll: %v; want it removed", err)
	}
	if _, err := os.Stat(killed); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a killed run's process list after the poll: %v; want it swept", err)
	}
	if got := f.read(strings.TrimPrefix(live, f.proj+"/")); got != "a live run's list\n" {
		t.Errorf("a live run's process list after the poll = %q; want it kept", got)
	}
}
