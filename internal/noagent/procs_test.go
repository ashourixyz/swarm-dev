package noagent

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// procsStore is the real store with Alive answering from a case's stub, as record.sh's kill -0 does.
type procsStore struct {
	store.Files
	c exitCase
}

func (s procsStore) Alive(pid int) bool {
	return pid > 0 && s.c.value("alive", strconv.Itoa(pid)) != ""
}

// procsNew is Procs over the case: its ps file, and the asks and max record.sh ran with.
func procsNew(t *testing.T, c exitCase) Procs {
	t.Helper()
	ps, err := os.ReadFile(filepath.Join(c.root, "ps"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	words := exitWords(t, filepath.Join(exitDir, "max"))
	if len(words) != 1 {
		t.Fatalf("max holds %q, want one number", words)
	}
	nameMax, err := strconv.Atoi(words[0])
	if err != nil {
		t.Fatal(err)
	}
	return Procs{
		Store: procsStore{c: c}, ProjectDir: c.root, PS: ps,
		Asks: exitWords(t, filepath.Join(exitDir, "asks")), NameMax: nameMax,
	}
}

// TestBusy: no_agent_busy's answer for each recorded case: a tell pending for the slug or its builder's
// name, and a wait-pr or merge on one of the URLs, are busy; a URL not given, a command that is not
// swarm.sh's and a swarm.sh with nothing after it are not.
func TestBusy(t *testing.T) {
	for _, r := range exitRows(t, exitFnBusy, "busy-") {
		t.Run(r.name, func(t *testing.T) {
			c := exitNewCase(t, r.name)
			if got := procsNew(t, c).Busy(c.args[0], c.args[1], c.args[2:]); got != exitOK(r.status) {
				t.Errorf("Busy = %v, the bash exited %d", got, r.status)
			}
		})
	}
}

// TestResendBusy: resend_busy's answer for each recorded case, its wait mode among them. It goes red
// when the name cut ignores AGENT_NAME_MAX (resend-long), when --backlog counts without backlog set,
// and when a flag or a number counts as a name a wait is on.
func TestResendBusy(t *testing.T) {
	for _, r := range exitRows(t, exitFnResend, "resend-") {
		t.Run(r.name, func(t *testing.T) {
			c := exitNewCase(t, r.name)
			p := procsNew(t, c)
			var got bool
			if c.args[2] == "wait" {
				got = p.ResendWaitBusy(c.args[0])
			} else {
				got = p.ResendBusy(c.args[0], c.args[1] == "1")
			}
			if got != exitOK(r.status) {
				t.Errorf("resend busy = %v, the bash exited %d", got, r.status)
			}
		})
	}
}

// TestStepUpRunning: step_up_running's answer for each recorded case. It goes red when a gone marker
// counts as not running (stepup-none), when a pid missing from the list is not asked about now
// (stepup-alive-now), and when the marker's last line with no newline is read (stepup-no-newline).
func TestStepUpRunning(t *testing.T) {
	for _, r := range exitRows(t, exitFnRunning, "stepup-") {
		t.Run(r.name, func(t *testing.T) {
			c := exitNewCase(t, r.name)
			if got := procsNew(t, c).StepUpRunning(c.args[0]); got != exitOK(r.status) {
				t.Errorf("StepUpRunning = %v, the bash exited %d", got, r.status)
			}
		})
	}
}

// TestStepUpClosed: step_up_closed's answer for each recorded case: a line that is exactly closed,
// the last one with no newline too.
func TestStepUpClosed(t *testing.T) {
	for _, r := range exitRows(t, exitFnClosed, "stepup-") {
		t.Run(r.name, func(t *testing.T) {
			c := exitNewCase(t, r.name)
			got, err := procsNew(t, c).StepUpClosed(c.args[0])
			if err != nil {
				t.Fatal(err)
			}
			if got != exitOK(r.status) {
				t.Errorf("StepUpClosed = %v, the bash exited %d", got, r.status)
			}
		})
	}
}
