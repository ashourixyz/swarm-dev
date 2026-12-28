package idleclose

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// startRig runs Start for name in pane w:1, waiting on pid 777, with dir as its folder and a Run that
// gives waiter 4242 or runErr, and gives its exit code, its two streams and Run's calls.
func startRig(dir, name string, runErr error) (code int, out, errs, runs string) {
	var o, e, r strings.Builder
	code = Start(StartDeps{Store: store.Files{}, Out: &o, Err: &e, Dir: dir, IdleSecs: "1200",
		Run: func(log string, args ...string) (int, error) {
			r.WriteString(log + " [" + strings.Join(args, "][") + "]\n")
			return 4242, runErr
		}}, name, "w:1", 777)
	return code, o.String(), e.String(), r.String()
}

// If a review agent's line or a conductor's loses a word, or is given for the other, if the waiter is not
// given the name, the pane and the pid it waits on, or its log and pid files are named another way, this
// goes red. The lines are bash's close_when_idle's.
func TestStartSaysWhatWillClose(t *testing.T) {
	const tail = "; if that has not happened 1200s after this command exits, it is left open, with a close-when-idle line in .swarm/events.tsv\n"
	for name, want := range map[string]string{
		"review-a": "review-a closes once this command has exited and its turn has ended" + tail,
		"conduct-e": "conduct-e closes once this command has exited, its turn has ended and the lead has collected it " +
			"(collect's swarm.sh close conduct-e, refused or not)" + tail,
	} {
		dir := filepath.Join(t.TempDir(), "a", "closing")
		code, out, errs, runs := startRig(dir, name, nil)
		if code != 0 || out != want || errs != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want 0, %q and nothing", name, code, out, errs, want)
		}
		if want := dir + "/" + name + ".log [" + name + "][w:1][777]\n"; runs != want {
			t.Errorf("%s: ran %q; want %q", name, runs, want)
		}
		if pid, err := os.ReadFile(dir + "/" + name + ".pid"); err != nil || string(pid) != "4242\n" {
			t.Errorf("%s: the pid file holds %q (%v); want 4242", name, pid, err)
		}
	}
}

// If a closing folder that cannot be made starts a waiter, fails the command, or loses the line that says
// how to close the pane by hand, for a review agent or a conductor, this goes red.
func TestStartWithNoClosingDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "closing")
	if err := os.WriteFile(dir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, how := range map[string]string{
		"review-a":  "close it with swarm.sh tidy --yes once it is done",
		"conduct-e": "close it with swarm.sh close conduct-e once it is idle",
	} {
		want := name + " stays open in pane w:1: " + dir + " could not be made, so nothing waits to close it; " + how + "\n"
		if code, out, errs, runs := startRig(dir, name, nil); code != 0 || out != want || errs != "" || runs != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, ran %q; want 0, %q and nothing more", name, code, out, errs, runs, want)
		}
	}
}

// If a waiter that did not start, or whose pid was not kept, is said to close the pane, or its error is
// not said, this goes red: the callers say "left open" on any other exit code than 0.
func TestStartFails(t *testing.T) {
	dir := t.TempDir()
	if code, out, errs, _ := startRig(dir, "review-a", errors.New("no sh")); code != 1 || out != "" || errs != "swarm: no sh\n" {
		t.Errorf("a waiter that did not start: exit %d, stdout %q, stderr %q; want 1, nothing and why", code, out, errs)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Errorf("a waiter that did not start left %v (%v); want no pid file", left, err)
	}
	pid := filepath.Join(dir, "review-a.pid")
	if err := os.Mkdir(pid, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, out, errs, _ := startRig(dir, "review-a", nil); code != 1 || out != "" || !strings.Contains(errs, pid) {
		t.Errorf("a pid file that cannot be written: exit %d, stdout %q, stderr %q; want 1, nothing and why", code, out, errs)
	}
}
