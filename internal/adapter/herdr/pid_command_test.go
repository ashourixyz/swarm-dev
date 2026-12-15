package herdr

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// If PidCommand dropped -p and the pid, -ww or -o command=, the stub's echo of its arguments would
// differ: a read of every process, or a command line cut at the terminal's width, would read as one.
func TestPidCommandGivesPsOutput(t *testing.T) {
	stub(t, "ps", `echo "args: $*"`)
	got, err := Runner{}.PidCommand(42, runBound)
	if want := "args: -p 42 -ww -o command=\n"; err != nil || got != want {
		t.Errorf("PidCommand(42) = %q, %v; want %q, nil", got, err, want)
	}
}

// If PidCommand took a failed ps (a pid gone between the check and the read) as a good read, the
// caller would read its empty output as a process running something else.
func TestPidCommandFailsOnFailedPs(t *testing.T) {
	stub(t, "ps", `exit 1`)
	if _, err := (Runner{}).PidCommand(42, runBound); err == nil {
		t.Error("PidCommand() on a ps that exits 1 gave no error")
	}
}

// If PidCommand ran ps without its bound, a hung ps would hang next.
func TestPidCommandFailsPastBound(t *testing.T) {
	stub(t, "ps", "exec sleep "+sleepSecs)
	timed(t, "PidCommand", func() {
		if _, err := (Runner{}).PidCommand(42, cutBound); err == nil {
			t.Error("PidCommand() on a ps past its bound gave no error")
		}
	})
}

// The real ps reads this test's own command line, so the flags are ones both macOS's and Linux's ps
// take: this goes red on a ps that refuses them.
func TestPidCommandRealPs(t *testing.T) {
	got, err := Runner{}.PidCommand(os.Getpid(), runBound)
	if err != nil || !strings.Contains(got, os.Args[0]) {
		t.Errorf("PidCommand(%s) = %q, %v; want this test's command line", strconv.Itoa(os.Getpid()), got, err)
	}
}
