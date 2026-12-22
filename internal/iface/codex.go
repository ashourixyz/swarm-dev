package iface

import (
	"io"
	"time"
)

// Codex starts codex, as bash's codex_review does (bin/swarm.sh): its output logged through tee, and
// codex left in the caller's process group, so a harness that kills that group kills codex too. It
// sits in its own file, so AgentRunner in iface.go is unchanged. herdr.Runner is its one
// implementation (internal/adapter/herdr).
type Codex interface {
	// StartCodex runs codex from PATH with start.Args, stdin from /dev/null, and gives the run once
	// codex has started. The error is for a log that could not be made or a codex that could not start.
	StartCodex(start CodexStart) (CodexRun, error)
}

// CodexStart is what one codex run takes.
type CodexStart struct {
	// Args are codex's arguments, such as exec review and its flags.
	Args []string
	// Log is the file codex's stdout and stderr go to, merged, made new at 0600. It belongs in a
	// directory the caller made at 0700 (mktemp -d), so no other user can make or read it first.
	Log string
	// Out gets a copy of all that goes to Log, as tee's stdout does.
	Out io.Writer
	// Grace is how long the copy may run on after codex exits, since a child of codex can hold the
	// pipe open, or Out can stop taking writes; at the grace the copy is given up, as codex_review
	// stops tee after CODEX_GRACE.
	Grace time.Duration
}

// CodexRun is one codex that StartCodex started. It is reaped as soon as it exits, before any Wait, so
// Exited never reports a zombie as running, as kill -0 would.
type CodexRun interface {
	// Pid is codex's process id.
	Pid() int
	// Exited is true once codex has exited and been reaped, and false while it runs.
	Exited() bool
	// Wait returns once codex has exited and the copy of its output has ended, or Grace after the
	// exit, whichever is first, and gives codex's exit code: 128+N for a codex that signal N ended,
	// as bash's wait gives. It may be called more than once.
	Wait() int
}
