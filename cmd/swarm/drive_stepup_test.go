package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// stepUpNoAgents is herdr's agent list with no agent; stepUpBuilderList lists story x's builder in
// pane w1:p2, which .swarm/state names.
const (
	stepUpNoAgents    = `{"result":{"agents":[]}}`
	stepUpBuilderList = `{"result":{"agents":[{"name":"x","pane_id":"w1:p2","agent_status":"working"}]}}`
)

// stepUpFixture is a project whose stories x and y, both ready, each logged step-up:failed after their
// builder was closed and left a .step-up marker whose pid is a dead process, and whose worktrees are
// there, as a step-up that failed to start the next builder leaves them.
func stepUpFixture(t *testing.T) driveFixture {
	t.Helper()
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	marker := "ci-red-2 opus fable code\npid " + strconv.Itoa(dead.ProcessState.Pid()) + "\nclosed\n"
	at := time.Now().Add(-driveAgo)
	f := newDriveFixture(t, map[string]string{
		"docs/epics/e.md":         "---\nstatus: active\n---\n\n# e\n",
		"docs/stories/x.md":       "---\nstatus: ready\nepic: e\nkind: code\n---\n\n# x\n",
		"docs/stories/y.md":       "---\nstatus: ready\nepic: e\nkind: code\n---\n\n# y\n",
		".swarm/briefs/x.step-up": marker,
		".swarm/briefs/y.step-up": marker,
		".swarm/state/tab1":       "w1:p2 builder\n",
		".swarm/state/e":          "w1:p3 conductor\n",
	}, driveRow(at, "step-up:failed", "x", "w8E:p2", "ok (start failed) ~~ version=0.40.0"),
		driveRow(at, "step-up:failed", "y", "w8E:p2", "ok (start failed) ~~ version=0.40.0"),
		driveRow(time.Now(), "tidy", "-", "-", "ok"))
	for _, slug := range []string{"x", "y"} {
		if err := os.MkdirAll(filepath.Join(filepath.Dir(f.proj), "proj-wt", slug), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// The need line once the drive's three resumes of x did not start it.
const stepUpXNeed = "need: step-up: x's step-up failed to start, and the drive's 3 resumes did not start it, " +
	"exit: swarm.sh step-up --resume x once the cause is fixed\n"

// If the drive stops resuming a failed step-up with no builder, resumes two a tick, resumes one more
// than three times, stops with no need line, stops logging its started line (so a tick killed in a
// resume would not count it), or resumes one whose builder herdr lists, this goes red.
func TestDriveResumesAFailedStepUp(t *testing.T) {
	f := stepUpFixture(t)
	f.herdr = stepUpNoAgents
	want := []string{"reconcile", "unblock"}
	for tick := 1; tick <= 4; tick++ {
		drivePinAfter(t, time.Duration(tick-1)*(drive10Minutes+time.Minute))
		r := f.tick()
		resumed, stdout, code := "x", "drive: step-up --resume x\n", 0
		if tick == 4 {
			resumed, stdout, code = "y", stepUpXNeed+"drive: step-up --resume y\n", driveNeedExit
		}
		want = append(want, "step-up --resume "+resumed)
		if got := f.log(); !slices.Equal(got, want) {
			t.Fatalf("tick %d ran:\n%s\nwant:\n%s", tick, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if r.code != code || r.stdout != stdout {
			t.Errorf("tick %d: exit %d, stdout %q, stderr %q; want exit %d, %q", tick, r.code, r.stdout, r.stderr, code, stdout)
		}
		want = append(want, "reconcile", "unblock")
	}
	ev, err := os.ReadFile(filepath.Join(f.proj, ".swarm", "events.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"\tdrive\tstep-up\t", "started ~~ on=x", "ok ~~ on=x"} {
		if !strings.Contains(string(ev), line) {
			t.Errorf("events.tsv has no %q line:\n%s", line, ev)
		}
	}
	f.unlocked()

	listed := stepUpFixture(t)
	listed.herdr = stepUpBuilderList
	drivePinAfter(t, 0)
	listed.tick()
	if got := listed.log(); !slices.Equal(got, []string{"reconcile", "unblock", "step-up --resume y"}) {
		t.Errorf("with x's builder listed the tick ran %q; want y resumed and x left alone", got)
	}
}

// If stalls stops printing the failed step-up's line, prints it for a step-up that still runs, one
// whose builder herdr lists or one herdr cannot rule a builder out of, or ages it from anything but
// the failure, this goes red.
func TestStallsFailedStepUpLine(t *testing.T) {
	xLine := "idle: x's step-up failed to start, for 2h00m, exit: swarm.sh step-up --resume x\n"
	yLine := "idle: y's step-up failed to start, for 2h00m, exit: swarm.sh step-up --resume y\n"
	// x's step-up running: this process on its pid line, and its marker written since the failure.
	running := func(f driveFixture) {
		path := filepath.Join(f.proj, ".swarm", "briefs", "x.step-up")
		if err := os.WriteFile(path, []byte("ci-red-2 opus fable code\npid "+strconv.Itoa(os.Getpid())+"\nclosed\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		herdr string
		setup func(driveFixture)
		want  string
	}{
		"no builder":     {stepUpNoAgents, nil, xLine + yLine},
		"builder listed": {stepUpBuilderList, nil, yLine},
		"herdr unread":   {"not json", nil, ""},
		"x running":      {stepUpNoAgents, running, yLine},
	} {
		f := stepUpFixture(t)
		if tc.setup != nil {
			tc.setup(f)
		}
		var out, errs strings.Builder
		c := &call{stdout: &out, stderr: &errs, frame: f.frame(), store: store.Files{}}
		if code := stallsCmd(c, driveHost{t: t}, stallsRepo{}, driveHerdr{list: tc.herdr}); code != 0 || out.String() != tc.want {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want %q", name, code, out.String(), errs.String(), tc.want)
		}
	}
}
