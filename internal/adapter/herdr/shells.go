package herdr

import (
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Shells = Runner{}

// shellsMargin is how long past the --timeout it passes a herdr call that waits on its own may run
// before it is killed, so herdr's own timeout, and the error it prints then, ends the call first.
const shellsMargin = 10 * time.Second

// PaneRun runs herdr pane run pane line from PATH, as clean_env types the agent's environment line,
// killing herdr once panesWait passes.
func (r Runner) PaneRun(pane, line string) iface.HerdrCall {
	return panesRun(r, panesWait, "pane", "run", pane, line)
}

// PaneWaitOutput runs herdr pane wait-output pane --match match --timeout <timeout in ms> from PATH,
// as clean_env waits for its marker, killing herdr once shellsMargin past timeout passes.
func (r Runner) PaneWaitOutput(pane, match string, timeout time.Duration) iface.HerdrCall {
	return panesRun(r, timeout+shellsMargin, "pane", "wait-output", pane, "--match", match, "--timeout", shellsMs(timeout))
}

// shellsMs is d in whole milliseconds, as herdr's --timeout takes it.
func shellsMs(d time.Duration) string {
	return strconv.FormatInt(d.Milliseconds(), 10)
}
