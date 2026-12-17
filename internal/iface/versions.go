package iface

import (
	"errors"
	"time"
)

// ErrNotOnPath is ClaudeVersion's error when no claude is on PATH, so nothing ran.
var ErrNotOnPath = errors.New("not on PATH")

// Versions reads which herdr and Claude Code are installed, and Claude Code's own list of its
// sessions, as internal/startcheck checks them for bash's require_claude and require_herdr_version
// (bin/lib/agents.sh). It sits in its own file, so AgentRunner in iface.go is unchanged. herdr.Runner
// is its one implementation (internal/adapter/herdr). Each method kills its program once bound passes.
type Versions interface {
	// HerdrVersion runs herdr --version from PATH and gives what it printed on stdout alone. The
	// error is for a herdr that could not start, that failed, or that bound cut short.
	HerdrVersion(bound time.Duration) (string, error)
	// ClaudeVersion runs claude --version from PATH and gives what it printed on stdout alone. The
	// error is ErrNotOnPath when PATH holds no claude, and otherwise for a claude that could not
	// start, that failed, or that bound cut short.
	ClaudeVersion(bound time.Duration) (string, error)
	// ClaudeAgentsWithin runs claude agents --json from PATH and gives its stdout, stderr and exit
	// apart. Its Err wraps context.DeadlineExceeded when bound cut it short.
	ClaudeAgentsWithin(bound time.Duration) HerdrCall
}
