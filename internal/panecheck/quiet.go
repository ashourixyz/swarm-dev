package panecheck

import (
	"fmt"
	"time"
)

// QuietDeps is what Quiet reads.
type QuietDeps struct {
	Now          func() time.Time
	StallMinutes int // stall_minutes
	// Background is bg_running: the agent runs a background task.
	Background func(name string) bool
	// Testing is test_running: the pane runs a test suite, at any age.
	Testing func(target string) bool
}

// Quiet is pane_quiet, asked after Check with its Pane.At: the line `stuck: no output for <N>m (<target>)`
// and true when the pane last changed stall_minutes ago or more, the agent runs no background task and
// its pane runs no test suite. An At of 0, an empty read, says nothing.
func (d QuietDeps) Quiet(name, target string, at int64) (string, bool) {
	if at == 0 {
		return "", false
	}
	quiet := (d.Now().Unix() - at) / int64(time.Minute/time.Second)
	if quiet < int64(d.StallMinutes) || d.Background(name) || d.Testing(target) {
		return "", false
	}
	return fmt.Sprintf("stuck: no output for %dm (%s)", quiet, target), true
}
