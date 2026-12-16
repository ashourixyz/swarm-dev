package iface

import "time"

// Waits waits on an agent, sends keys to a pane and reads a pane's process info, as bash's wait
// (bin/lib/agents.sh) runs herdr. It sits in its own file, so AgentRunner in iface.go is unchanged.
// herdr.Runner is its one implementation (internal/adapter/herdr). Each method kills herdr once the
// bound its caller gives passes; a bound that is not positive is refused and herdr never starts.
type Waits interface {
	// AgentWait runs herdr agent wait pane --timeout timeoutMs and gives its stdout, stderr and exit
	// apart, since a caller reads stderr for herdr's "timeout".
	AgentWait(pane string, timeoutMs int, bound time.Duration) HerdrCall
	// SendKeys runs herdr pane send-keys pane keys, keys one argument as bash passes it.
	SendKeys(pane, keys string, bound time.Duration) HerdrCall
	// ProcessInfo runs herdr pane process-info --pane pane; the caller reads its Stdout.
	ProcessInfo(pane string, bound time.Duration) HerdrCall
}
