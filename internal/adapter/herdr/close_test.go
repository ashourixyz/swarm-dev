package herdr

import "testing"

// If PaneClose changed herdr's arguments, mixed stdout into stderr or dropped stderr, close could not
// read herdr's pane_not_found, which herdr prints on stderr.
func TestPaneCloseKeepsBothStreams(t *testing.T) {
	stub(t, "herdr", `echo "args: $*"; echo "pane_not_found" >&2; exit 1`)
	out, errOut, err := Runner{}.PaneClose("w1-2", runBound)
	if out != "args: pane close w1-2\n" || errOut != "pane_not_found\n" || err == nil {
		t.Errorf("PaneClose() = %q, %q, %v; want the args on stdout, pane_not_found on stderr and an error", out, errOut, err)
	}
}

// If PaneClose called a close that exited 0 a failure, close would refuse a pane herdr closed.
func TestPaneCloseSucceeds(t *testing.T) {
	stub(t, "herdr", `exit 0`)
	if out, errOut, err := (Runner{}).PaneClose("w1-2", runBound); out != "" || errOut != "" || err != nil {
		t.Errorf("PaneClose() = %q, %q, %v; want nothing and nil", out, errOut, err)
	}
}

// If PaneClose ran herdr without its bound, a hung herdr would hang swarm.sh close.
func TestPaneCloseCutAtBound(t *testing.T) {
	stub(t, "herdr", "echo early; exec sleep "+sleepSecs)
	timed(t, "PaneClose", func() {
		if out, errOut, err := (Runner{}).PaneClose("w1-2", cutBound); out != "" || errOut != "" || err == nil {
			t.Errorf("PaneClose() past its bound = %q, %q, %v; want nothing and an error", out, errOut, err)
		}
	})
}
