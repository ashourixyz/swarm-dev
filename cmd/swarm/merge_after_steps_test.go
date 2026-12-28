package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// mergeAfterStepsTestPid is the merge's pid each step that takes one is handed.
const mergeAfterStepsTestPid = 4242

// mergeAfterStepsTestSwarm is a bin/swarm.sh that records each run's arguments, SWARM_PROJECT, stdin and,
// for a tell, its message file under its own folder, prints a line on stdout and one on stderr, and exits
// with the code in rc (0 with none). With hang in its folder it sleeps first.
const mergeAfterStepsTestSwarm = `#!/bin/sh
d="$(dirname "$0")"
[ ! -e "$d/hang" ] || sleep 30
{ echo "args [$*]"; echo "project [$SWARM_PROJECT]"; echo "stdin [$(cat)]"
  [ "$1" != tell ] || echo "message [$(cat "$4")]"; } > "$d/record"
echo "stub said $1"
echo "swarm: stub's last line" >&2
rc=0; [ ! -e "$d/rc" ] || read -r rc < "$d/rc"
exit "$rc"
`

// mergeAfterStepsTestOn is the steps over a call in env's frame, merge's stdin "in", and its stdout and
// stderr.
func mergeAfterStepsTestOn(env []string) (mergeAfterSteps, *bytes.Buffer, *bytes.Buffer) {
	out, errs := &bytes.Buffer{}, &bytes.Buffer{}
	c := &call{stdin: strings.NewReader("in"), stdout: out, stderr: errs, frame: readFrame(env), store: store.Files{}}
	return mergeAfterSteps{c: c}, out, errs
}

// mergeAfterStepsTestStub is storyNoteTestNew's project with mergeAfterStepsTestSwarm as its swarm.sh,
// and the steps over it; the stub's folder is the last value.
func mergeAfterStepsTestStub(t *testing.T) (mergeAfterSteps, *bytes.Buffer, string) {
	t.Helper()
	p := storyNoteTestNew(t, map[string]string{"epics/e": "status: active"})
	s, out, _ := mergeAfterStepsTestOn(p.env)
	bin := filepath.Join(s.c.frame.home, "bin")
	if err := os.WriteFile(filepath.Join(bin, "swarm.sh"), []byte(mergeAfterStepsTestSwarm), 0o755); err != nil {
		t.Fatal(err)
	}
	return s, out, bin
}

// mergeAfterStepsTestDie is the steps over storyNoteTestNew's project with merge's own die file, which it
// gives last, and the stdout of reconcile and the ready tell, which print there, second.
func mergeAfterStepsTestDie(t *testing.T) (mergeAfterSteps, *bytes.Buffer, string) {
	t.Helper()
	p := storyNoteTestNew(t, map[string]string{"epics/e": "status: active"})
	s, out, _ := mergeAfterStepsTestOn(p.env)
	s.c.frame.dieFile = filepath.Join(t.TempDir(), "die")
	return s, out, s.c.frame.dieFile
}

// mergeAfterStepsTestTemp sets TMPDIR to a folder of its own, and gives it.
func mergeAfterStepsTestTemp(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv(nextEnvTmp, tmp)
	return tmp
}

// mergeAfterStepsTestLeft fails the test when tmp holds any file.
func mergeAfterStepsTestLeft(t *testing.T, tmp string) {
	t.Helper()
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("%s holds %d file(s); want the step's temp file removed", tmp, len(left))
	}
}

// reconcile's die line comes back from a die file of its own, never merge's: if it were not read, merge
// would log `reconcile - failed (exit 1)` in place of reconcile's line, and if it went to merge's die
// file, reconcile's line would become the merge's outcome. A passing reconcile gives 0 and no line, so
// merge logs nothing for it. Each goes red here.
func TestMergeAfterStepsReconcile(t *testing.T) {
	tmp := mergeAfterStepsTestTemp(t)
	s, errs, die := mergeAfterStepsTestDie(t)
	if code, line := s.Reconcile(mergeAfterStepsTestPid); code != 0 || line != "" {
		t.Errorf("a reconcile with nothing to do: exit %d, line %q; want 0 and none (stderr %q)", code, line, errs)
	}
	t.Setenv(reconcileWaitVar, "x")
	want := "reconcile: " + reconcileWaitVar + " is a whole number of seconds from 0 up to " + strconv.Itoa(maxWaitSeconds) + ", not 'x'"
	if code, line := s.Reconcile(mergeAfterStepsTestPid); code != reconcileDied || line != want {
		t.Errorf("a reconcile that dies: exit %d, line %q; want %d and %q", code, line, reconcileDied, want)
	}
	if got := readyTellTestRead(die); got != "" {
		t.Errorf("merge's die file holds %q; want nothing", got)
	}
	mergeAfterStepsTestLeft(t, tmp)
}

// A story's merge reconciles a merged build whose builder is open: the close needs the backlog
// conductor's name, which binary_run hands reconcile and may not hand merge. If Reconcile did not work it
// out, reconcile would die on the close with "SWARMDEV_BACKLOG_CONDUCTOR is unset", and this goes red.
func TestMergeAfterStepsReconcileClosesABuild(t *testing.T) {
	mergeAfterStepsTestTemp(t)
	f := reconcileTestSetup(t, `  "pr view") echo '{"state":"MERGED"}' ;;`)
	bin := filepath.Join(f.c.frame.home, "bin")
	writeExecutable(t, filepath.Join(bin, "swarm.sh"), "#!/bin/sh\n")
	writeExecutable(t, filepath.Join(bin, "claude"), "#!/bin/sh\necho '[]'\n")
	writeExecutable(t, filepath.Join(bin, "herdr"), `#!/bin/sh
[ "$1 $2" != "agent list" ] || echo '{"result":{"agents":[{"name":"s","pane_id":"w:2","agent_status":"idle"}]}}'
`)
	f.c.frame.agentsLog = f.proj + "/.swarm/agents.tsv"
	f.c.frame.env[agentHerdrEnv], f.c.frame.env[frameEnvClosingDir] = "1", f.proj+"/.swarm/closing"
	for _, k := range []string{frameEnvStepUpPartway, frameEnvStepUpBusy, frameEnvCloseIdleSeconds, frameEnvCloseCmdSeconds, frameEnvCloseIdlePoll} {
		f.c.frame.env[k] = "3"
	}
	for name, text := range map[string]string{"agents.tsv": "2026-12-01\tbuild\ts\tclaude\tsonnet\thigh\t-\n", "state/s": "w:2 s\n"} {
		if err := os.WriteFile(f.proj+"/.swarm/"+name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code, die := mergeAfterSteps{c: f.c}.Reconcile(mergeAfterStepsTestPid)
	if want := "build kept: s's builder pane is still open"; code != 0 || die != "" || !strings.Contains(f.out.String(), want) {
		t.Errorf("exit %d, die %q, stdout %q; want 0, no die and %q", code, die, f.out.String(), want)
	}
	if f.c.frame.backlogSet {
		t.Error("merge's own frame gained the backlog name; want it on reconcile's copy alone")
	}
}

// A ready tell whose reconcile a signal stopped ends at once with reconcile's code, as os.Exit ended the
// entry's own process, but merge goes on to release its lock and claim: if the exit were os.Exit, this
// test's process would end, and if it only kept the code, the tell would go on to note conductors.
func TestMergeAfterStepsStopped(t *testing.T) {
	ran := false
	code := mergeAfterStepsStopped(func(exit func(int)) int {
		exit(signalsExitBase + 15)
		ran = true
		return 0
	})
	if code != signalsExitBase+15 || ran {
		t.Errorf("an exit of %d: gave %d, went on %v; want %d and a stop at once", signalsExitBase+15, code, ran, signalsExitBase+15)
	}
	if code := mergeAfterStepsStopped(func(func(int)) int { return 1 }); code != 1 {
		t.Errorf("a run that returned 1 gave %d; want 1", code)
	}
	defer func() {
		if p := recover(); p != "other" {
			t.Errorf("another panic came back as %v; want it passed on", p)
		}
	}()
	mergeAfterStepsStopped(func(func(int)) int { panic("other") })
}

// The story note reaches the conductor with merge's caveat, and says so on merge's stdout.
func TestMergeAfterStepsStoryNote(t *testing.T) {
	p := storyNoteTestNew(t, map[string]string{"epics/e": "status: active", "stories/s": "status: done\nepic: e"})
	s, out, errs := mergeAfterStepsTestOn(p.env)
	if code := s.StoryNote(storyNoteTestURL, "s", "e", "CI on main is red"); code != 0 || out.String() != "noted conduct-e\n" || errs.Len() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and the noted line alone", code, out, errs)
	}
	if want := "The PR " + storyNoteTestURL + " of story s just merged, but CI on main is red.\n"; !strings.Contains(p.inbox(), want) {
		t.Errorf("the inbox holds %q; want %q in it", p.inbox(), want)
	}
}

// The ready tell runs with merge's URL and says on merge's stdout why it told no conductor: here, a
// checkout with no upstream to pull the board from.
func TestMergeAfterStepsReadyTell(t *testing.T) {
	s, out, die := mergeAfterStepsTestDie(t)
	code := s.ReadyTell(mergeAfterStepsTestPid, storyNoteTestURL, fixMainTestRed, "docs/stories/a.md", "", fixMainTestRed+"^1")
	want := "no conductor started for " + storyNoteTestURL + ": the board's checkout has no upstream to pull it from; pull the board, then run swarm.sh next\n"
	if code != 0 || out.String() != want {
		t.Errorf("exit %d, stdout %q; want 0 and %q", code, out, want)
	}
	if got := readyTellTestRead(die); got != "" {
		t.Errorf("merge's die file holds %q; want nothing", got)
	}
}

// fix-main writes the red's story with merge's target and its note: line, and the clear then fails while
// the state lock cannot be taken, and retires the story once it can.
func TestMergeAfterStepsFixMainThenClear(t *testing.T) {
	w := fixMainTestSetup(t)
	s, out, errs := mergeAfterStepsTestOn(w.env)
	if code := s.FixMain("s1", "O/r", fixMainTestRed, "main", "test (failure) https://github.com/o/r/actions/runs/99/job/5", "the rerun failed too"); code != 0 ||
		!strings.HasSuffix(out.String(), "\nstory: "+w.story+"\n") {
		t.Errorf("fix-main: exit %d, stdout %q, stderr %q; want 0 and the story: line last", code, out, errs)
	}
	text := refsRead(t, w.story)
	for _, want := range []string{"`swarm.sh merge` merged s1, and CI on main", "\nnote: the rerun failed too\nFAIL tests/a_test.sh\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("the story lacks %q: %q", want, text)
		}
	}
	out.Reset()
	errs.Reset()
	t.Setenv(stateLockWaitVar, "x")
	if code := s.ClearRed(fixMainTestKey, fixMainTestGreen, "CI on main is green"); code != fixMainFailed || out.Len() != 0 ||
		!strings.Contains(errs.String(), stateLockWaitVar+" is a whole number of seconds") {
		t.Errorf("a clear with a bad lock wait: exit %d, stdout %q, stderr %q; want %d and its line", code, out, errs, fixMainFailed)
	}
	if _, err := os.Stat(w.story); err != nil {
		t.Errorf("the story after a clear that failed: %v; want it kept", err)
	}
	t.Setenv(stateLockWaitVar, "")
	out.Reset()
	if want := "retired: fix-main-" + fixMainTestRed[:7] + " (CI on main is green)\n"; s.ClearRed(fixMainTestKey, fixMainTestGreen, "CI on main is green") != 0 || out.String() != want {
		t.Errorf("the clear: stdout %q; want %q", out, want)
	}
	w.noLock(t)
}

// A Finish PR's conductor is named, its pane read from herdr, and its close waiter started with merge's
// pid: if the start were skipped, nothing would wait to close it, and this goes red.
func TestMergeAfterStepsFinishClose(t *testing.T) {
	s, out, bin := mergeAfterStepsTestStub(t)
	name := s.Conductor("e")
	if pane := s.AgentPane(name); name != "conduct-e" || pane != "w:7" {
		t.Errorf("epic e's conductor %q in pane %q; want conduct-e in w:7", name, pane)
	}
	if pane := s.AgentPane("conduct-f"); pane != "" {
		t.Errorf("conduct-f, which herdr does not list, in pane %q; want none", pane)
	}
	s.c.frame.env[frameEnvClosingDir], s.c.frame.env[frameEnvCloseIdleSeconds] = t.TempDir(), "1200"
	if code := s.CloseIdleStart(name, "w:7", mergeAfterStepsTestPid); code != 0 || !strings.HasPrefix(out.String(), "conduct-e closes once this command has exited, ") {
		t.Errorf("exit %d, stdout %q; want 0 and conduct-e's line", code, out)
	}
	want := "args [_close-when-idle conduct-e w:7 " + strconv.Itoa(mergeAfterStepsTestPid) + "]\nproject [" + s.c.frame.project + "]\nstdin []\n"
	if got := reconcileArmsWaiterLog(filepath.Join(bin, "record"), want); got != want {
		t.Errorf("the waiter ran with %q; want %q", got, want)
	}
}

// release_parent's read passes the checked base and names what any other parent ships; the upgrade
// says each step it skips, and warns with the copy to run when it stops.
func TestMergeAfterStepsRelease(t *testing.T) {
	proj, root, originMain, later := readerReleaseReadsProject(t)
	s, out, errs := mergeAfterStepsTestOn([]string{envProject + "=" + proj, envHome + "=" + root})
	merge := strings.Repeat("a", 40)
	readerReleaseReadsServe(t, root, `{"parents":[{"sha":"`+originMain+`"}]}`, "0")
	if why := s.ReleaseParent("o/r", merge, "main", originMain); why != "" {
		t.Errorf("a merge onto the checked base: %q; want nothing", why)
	}
	readerReleaseReadsServe(t, root, `{"parents":[{"sha":"`+later+`"}]}`, "0")
	want := "aaaaaaa's first parent is " + later[:7] + ", not " + originMain[:7] + ", the base the release check read, so it ships " + later[:7] + " unchecked"
	if why := s.ReleaseParent("o/r", merge, "main", originMain); why != want {
		t.Errorf("a merge onto a later commit: %q; want %q", why, want)
	}
	t.Setenv(envClaudeConfig, "/cfg")
	words := []string{"o/r", merge, "0.49.0", "0", "main", "checked", "", "", "", "", "1", "swarm-dev@swarm-dev", "swarm-dev", "1", root, "", "", ""}
	s.ReleaseUpgrade(words)
	if got := out.String(); got != "the plugin's plugin.json names no GitHub repository, so it is not updated\n" {
		t.Errorf("an upgrade with no plugin.json: stdout %q (stderr %q); want its line alone", got, errs)
	}
	for _, tc := range []struct{ cached, market string }{{"1", "swarm-dev"}, {"", "<marketplace>"}} {
		out.Reset()
		words[13] = tc.cached
		s.ReleaseUpgrade(append(words, "extra"))
		want := "warning: the plugin update after the merge stopped (the swarm binary exited " + strconv.Itoa(exitUsage) +
			"), so it may be part done: run swarm.sh update, then /cfg/plugins/cache/" + tc.market + "/swarm-dev/0.49.0/bin/swarm.sh upgrade in each project with agents\n"
		if out.String() != want {
			t.Errorf("an upgrade that stopped, cached %q: stdout %q; want %q", tc.cached, out, want)
		}
	}
}

// The nudge hands tell the message under _pull-forward's tell: line, from a temp file it removes, with
// stdin on /dev/null, and gives tell's code and last line, stderr included. An answer with no tell: line
// sends nothing: if it did, a builder whose worktree was pulled would be told to pull. A tell past its
// wait is cut with within's code.
func TestMergeAfterStepsNudge(t *testing.T) {
	tmp := mergeAfterStepsTestTemp(t)
	s, out, bin := mergeAfterStepsTestStub(t)
	record := filepath.Join(bin, "record")
	answer := "tell: it has uncommitted changes\nPull origin's story/s into your worktree.\nThen push.\n"
	code, last, err := s.Nudge("s", answer, 120)
	if code != 0 || last != "swarm: stub's last line" || err != nil || out.Len() != 0 {
		t.Errorf("a nudge sent: exit %d, last %q, err %v, merge's stdout %q; want 0, the stub's last line, nothing", code, last, err, out)
	}
	if got := readyTellTestRead(record); !strings.HasPrefix(got, "args [tell s nudge "+tmp+"/swarm-pull.") ||
		!strings.HasSuffix(got, "]\nproject ["+s.c.frame.project+"]\nstdin []\nmessage [Pull origin's story/s into your worktree.\nThen push.]\n") {
		t.Errorf("tell ran with %q; want the nudge, the project, no stdin and the message", got)
	}
	mergeAfterStepsTestLeft(t, tmp)
	if err := os.WriteFile(filepath.Join(bin, "rc"), []byte("3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, last, err := s.Nudge("s", answer, 120); code != 3 || last != "swarm: stub's last line" || err != nil {
		t.Errorf("a nudge that fails: exit %d, last %q, err %v; want 3 and the stub's last line", code, last, err)
	}
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Nudge("s", "pulled: s's worktree to abc1234\n", 120); err == nil || readyTellTestRead(record) != "" {
		t.Errorf("an answer with no tell: line: err %v, tell ran with %q; want an error and no tell", err, readyTellTestRead(record))
	}
	if err := os.WriteFile(filepath.Join(bin, "hang"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, err := s.Nudge("s", answer, 0); code != bridgeCutExit || err != nil {
		t.Errorf("a tell past its wait: exit %d, err %v; want %d", code, err, bridgeCutExit)
	}
	mergeAfterStepsTestLeft(t, tmp)
}
