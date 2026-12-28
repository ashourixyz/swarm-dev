package main

// These tests check the wiring of the prompt: lines' resume of a sleep or outage stop, through the
// _prompt-lines entry, over a stub swarm.sh that stands for the tell. Its rules are internal/leadstart's,
// whose tests hold each; tests/wait_lead_test.sh and tests/wait_lead_outage_test.sh drive it through wait
// --lead, and tests/diff_fixtures_prompt_stops.sh compares it with the bash it replaced.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// leadStartsTestWait is how long a test waits for the detached tell to end.
const leadStartsTestWait = 30 * time.Second

// leadStartsTestPoll is a project whose one agent, plq in w:p3, sits on a sleep stop, and a run of
// _prompt-lines over it with the plugin root home: what it printed and said.
func leadStartsTestPoll(t *testing.T, root, home, list string) (string, string) {
	t.Helper()
	c, out, errs := promptLinesTestCall(root, home, list, promptLinesTestArgs(root, "w:p3", "20", promptLinesTestPS(t, root, ""))...)
	if code := promptLinesCmd(c); code != 0 {
		t.Errorf("exit %d, want 0", code)
	}
	return out.String(), errs.String()
}

func leadStartsTestProject(t *testing.T) (root, list, resume string) {
	t.Helper()
	root, list = promptLinesTestPoll(t,
		promptLinesTestAgent{name: "plq", pane: "w:p3", status: "idle", screen: promptLinesTestSleep, session: "s-q"})
	return root, list, filepath.Join(root, ".swarm", "lead", "resume", "plq")
}

// If the resume's tell took its arguments at the wrong places, ran on another project, lost its output, was
// not detached from the signals bash's nohup ... & ignored, or was waited on, a sleep stop would be resumed
// nowhere or the poll would hang on it: this goes red. The stub sends itself HUP, INT and QUIT, which
// end it unless they are ignored, then waits for the go file, made once the poll has returned, and logs its
// run; its record names its pid.
func TestLeadStartsResume(t *testing.T) {
	root, list, resume := leadStartsTestProject(t)
	home := leadLinesTestHome(t, `kill -HUP $$; kill -INT $$; kill -QUIT $$
i=0; while [ ! -e "`+filepath.Join(root, "go")+`" ] && [ $i -lt 100 ]; do i=$((i + 1)); sleep 0.1; done
echo "$* in ${SWARM_PROJECT}"; echo "to stderr" >&2`)
	nextTestWrite(t, resume+".out", "an earlier tell's output\n")
	out, errs := leadStartsTestPoll(t, root, home, list)
	if want := "prompt: plq (sleep), exit: none, wait --lead resumed it (swarm.sh tell plq resume <file>)\n"; out != want || errs != "" {
		t.Errorf("printed %q and said %q; want %q and nothing", out, errs, want)
	}
	if b, err := os.ReadFile(resume + ".out"); err != nil || len(b) != 0 {
		t.Errorf("the tell's output as the poll returned is %q (%v), want it emptied: the poll does not wait on the tell", b, err)
	}
	nextTestWrite(t, filepath.Join(root, "go"), "")
	want := "tell plq resume " + resume + ".md in " + root + "\nto stderr\n"
	got := ""
	for end := time.Now().Add(leadStartsTestWait); got != want && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		b, _ := os.ReadFile(resume + ".out")
		got = string(b)
	}
	if got != want {
		t.Errorf("the tell's output is %q, want %q", got, want)
	}
	rec, _ := os.ReadFile(resume + ".pid")
	if pid, _, _ := strings.Cut(string(rec), " "); !leadStartsTestPid(pid) {
		t.Errorf("the record is %q, want the tell's pid first", rec)
	}
}

func leadStartsTestPid(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 1
}

// If a tell that could not start went unsaid, or its record named a live process, the agent would wait on a
// resume that never went: this goes red. The tell's output file is a folder, so nothing starts: stderr says
// why, and the next poll, whose stop is not new, gives the lead the tell.
func TestLeadStartsResumeNotStarted(t *testing.T) {
	root, list, resume := leadStartsTestProject(t)
	if err := os.MkdirAll(resume+".out", 0o755); err != nil {
		t.Fatal(err)
	}
	home := leadLinesTestHome(t, "exit 1")
	if _, errs := leadStartsTestPoll(t, root, home, list); !strings.Contains(errs, promptLinesEntry+": plq's resume did not start: ") {
		t.Errorf("stderr %q does not say the resume did not start", errs)
	}
	out, errs := leadStartsTestPoll(t, root, home, list)
	want := "prompt: plq (sleep), exit: swarm.sh tell plq resume <file>, since wait --lead's resume did not go (" + resume + ".out)\n"
	if out != want || errs != "" {
		t.Errorf("the next poll printed %q and said %q; want %q and nothing", out, errs, want)
	}
}
