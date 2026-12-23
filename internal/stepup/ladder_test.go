package stepup

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ladder"
)

// ladderTestBusy is the Busy each rig gives, a code no other path returns.
const ladderTestBusy = 5

// ladderRig is LadderDeps over the real store in a temp project, with fakes that log each read and run.
type ladderRig struct {
	LadderDeps
	lock   string
	starts []string // what BuildStarted gives, a read at a time; the last repeats
	model  string
	code   int      // StepUp's exit
	calls  []string // each read and run, in order, with whether the lock was held then
}

// ladderNew is a rig under sonnet,opus for story s1, whose build started at t1 on sonnet: a step-up is due.
func ladderNew(t *testing.T) *ladderRig {
	t.Helper()
	dir := t.TempDir()
	r := &ladderRig{lock: ladder.LockDir(dir, "s1"), starts: []string{"t1"}, model: "sonnet"}
	r.LadderDeps = LadderDeps{
		Store: store.Files{}, ProjectDir: dir, Pid: os.Getpid(), Ladder: "sonnet,opus", Busy: ladderTestBusy,
		BuildStarted: func(slug string) string {
			s := r.starts[0]
			if len(r.starts) > 1 {
				r.starts = r.starts[1:]
			}
			r.log("started " + slug)
			return s
		},
		BuilderModel: func(slug string) string { r.log("model " + slug); return r.model },
		StepUp: func(slug, trigger, findings string) int {
			r.log("step-up " + slug + " " + trigger + " " + findings)
			return r.code
		},
	}
	return r
}

// log notes call, with " locked" when the lock is there naming Pid, and " held" when it names another.
func (r *ladderRig) log(call string) {
	switch data, err := os.ReadFile(filepath.Join(r.lock, "pid")); {
	case err != nil:
	case string(data) == strconv.Itoa(r.Pid)+"\n":
		call += " locked"
	default:
		call += " held"
	}
	r.calls = append(r.calls, call)
}

// hold makes the lock as a taker that is pid left it.
func (r *ladderRig) hold(t *testing.T, pid int) {
	t.Helper()
	if err := os.MkdirAll(r.lock, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.lock, "pid"), []byte(strconv.Itoa(pid)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// ladderGone is the pid of a process that has ended.
func ladderGone(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.ProcessState.Pid()
}

// If the build's start is read under the lock, the step-up runs without its lock, its exit or findings
// are lost, or the lock is left behind, this goes red.
func TestLadderStepRunsTheStepUpUnderTheLock(t *testing.T) {
	for _, code := range []int{0, 1, 3, 4} {
		r := ladderNew(t)
		r.code = code
		if got := LadderStep(r.LadderDeps, "s1", "findings-3", "/f.md"); got != code {
			t.Errorf("step-up exit %d: LadderStep gave %d; want it passed on", code, got)
		}
		want := []string{"started s1", "started s1 locked", "model s1 locked", "step-up s1 findings-3 /f.md locked"}
		if !reflect.DeepEqual(r.calls, want) {
			t.Errorf("step-up exit %d: the calls were %q; want %q", code, r.calls, want)
		}
		if _, err := os.Stat(r.lock); err == nil {
			t.Errorf("step-up exit %d: the lock is still there once LadderStep returned", code)
		}
	}
}

// If the ladder empty reads anything, takes the lock or answers Busy, this goes red.
func TestLadderStepWithTheLadderOffDoesNothing(t *testing.T) {
	r := ladderNew(t)
	r.Ladder = ""
	r.hold(t, os.Getppid())
	if got := LadderStep(r.LadderDeps, "s1", "no-pr", ""); got != ladderNothing || len(r.calls) != 0 {
		t.Errorf("LadderStep gave %d with calls %q; want %d and none", got, r.calls, ladderNothing)
	}
	if data, err := os.ReadFile(filepath.Join(r.lock, "pid")); err != nil || string(data) != strconv.Itoa(os.Getppid())+"\n" {
		t.Errorf("the held lock's pid is %q (%v); want it left as it was", data, err)
	}
}

// If a live holder's lock is taken, or it is not answered Busy, this goes red; a dead holder's is taken over.
func TestLadderStepTakesTheLockOnce(t *testing.T) {
	r := ladderNew(t)
	r.hold(t, os.Getppid())
	if got := LadderStep(r.LadderDeps, "s1", "no-pr", ""); got != ladderTestBusy {
		t.Errorf("a live holder: LadderStep gave %d; want Busy %d", got, ladderTestBusy)
	}
	if want := []string{"started s1 held"}; !reflect.DeepEqual(r.calls, want) {
		t.Errorf("a live holder: the calls were %q; want %q", r.calls, want)
	}
	if _, err := os.Stat(r.lock); err != nil {
		t.Errorf("a live holder's lock was removed: %v", err)
	}
	r = ladderNew(t)
	r.hold(t, ladderGone(t))
	want := []string{"started s1 held", "started s1 locked", "model s1 locked", "step-up s1 no-pr  locked"}
	if got := LadderStep(r.LadderDeps, "s1", "no-pr", ""); got != 0 || !reflect.DeepEqual(r.calls, want) {
		t.Errorf("a dead holder: LadderStep gave %d with calls %q; want 0 with %q", got, r.calls, want)
	}
}

// If any of step_due's three checks is skipped, the step-up runs where none is due and this goes red.
func TestLadderStepNothingDue(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(t *testing.T, r *ladderRig)
		want []string
	}{
		{"a build started since", func(_ *testing.T, r *ladderRig) { r.starts = []string{"t1", "t2"} },
			[]string{"started s1", "started s1 locked"}},
		{"the top rung", func(_ *testing.T, r *ladderRig) { r.model = "opus" },
			[]string{"started s1", "started s1 locked", "model s1 locked"}},
		{"no builder", func(_ *testing.T, r *ladderRig) { r.model = "" },
			[]string{"started s1", "started s1 locked", "model s1 locked"}},
		{"min_model above the next rung", func(_ *testing.T, r *ladderRig) { r.MinModel = "fable" },
			[]string{"started s1", "started s1 locked", "model s1 locked"}},
		{"a step-up waiting on --resume", func(t *testing.T, r *ladderRig) {
			m := r.ProjectDir + resumeBriefs + "s1" + resumeMarker
			if err := os.MkdirAll(filepath.Dir(m), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(m, []byte("no-pr sonnet opus code\npid 1\nclosed\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, []string{"started s1", "started s1 locked", "model s1 locked"}},
	} {
		r := ladderNew(t)
		tc.set(t, r)
		if got := LadderStep(r.LadderDeps, "s1", "stalled", ""); got != ladderNothing || !reflect.DeepEqual(r.calls, tc.want) {
			t.Errorf("%s: LadderStep gave %d with calls %q; want %d with %q", tc.name, got, r.calls, ladderNothing, tc.want)
		}
		if _, err := os.Stat(r.lock); err == nil {
			t.Errorf("%s: the lock is still there once LadderStep returned", tc.name)
		}
	}
}
