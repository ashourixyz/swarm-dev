package iface

import (
	"context"
	"time"
)

// Plugin runs what the plugin's own commands start: claude, a script of a plugin copy, and an HTTP
// read of a published file. It sits in its own file, so AgentRunner in iface.go is unchanged.
// herdr.Runner is its one implementation (internal/adapter/herdr): it starts programs as the agent
// runner does, so it needs no adapter of its own.
type Plugin interface {
	// Claude runs claude from PATH with call.Args, stdin /dev/null, and stdout and stderr this
	// process's own, in a process group of its own. Once ctx ends it stops that group as call.Grace
	// says and reaps claude before it returns. It reads no other field of call.
	Claude(ctx context.Context, call StartCall) StartResult
	// Script runs bash -- call.Path call.Args with call.Env added to this process's environment, less
	// each name that starts with call.UnsetPrefix when it is set, in a process group of its own. Its
	// stdin is this process's own when call.Stdin is set, else /dev/null, and its output goes where
	// call.Output says. Kept output is read to its end, as bash's $( ) reads it, however long a process
	// the script started holds it. Once ctx ends it stops that group as call.Grace says and reaps bash
	// before it returns, and the result is a cut or a stop, even when bash had exited and only the read
	// was left. An empty Path starts nothing and sets NoStart.
	Script(ctx context.Context, call StartCall) StartResult
	// Fetch reads url as curl -fsSL does: a GET that follows redirects to http and https URLs and
	// fails on a status of 400 or more, giving the body, with ctx bounding the whole read. A file://
	// URL reads a local regular file. It fails on a missing one, on a FIFO or a device, and on a URL
	// that names a host but localhost or 127.0.0.1. The error is also for a url it cannot read, and
	// for one ctx cut short or ended before the read.
	Fetch(ctx context.Context, url string) ([]byte, error)
}

// StartCall is one run through Plugin.Claude or Plugin.Script.
type StartCall struct {
	Path   string        // Script's script, run as bash -- <Path>; Claude does not read it
	Args   []string      // the arguments after claude, or after the script's path
	Env    []string      // Script's KEY=value pairs, added to this process's environment; a later one wins
	Stdin  bool          // Script reads this process's stdin when set, /dev/null when not; its own group reading a terminal is stopped (SIGTTIN)
	Output Output        // where Script's stdout and stderr go
	Grace  time.Duration // once ctx ends, how long the group has after a TERM before a KILL; 0 KILLs it at once
	// UnsetPrefix, when set, drops from the environment Script's child gets each name of this process's
	// that starts with it, as env -u drops one; Env is added after, so a pair in it is kept.
	UnsetPrefix string
}

// Output is where Plugin.Script sends the script's stdout and stderr.
type Output int

// The places Plugin.Script sends its output.
const (
	OutputPass   Output = iota // stdout and stderr this process's own
	OutputStdout               // stdout kept in StartResult.Output, stderr dropped
	OutputMerged               // stdout and stderr kept together in StartResult.Output, in the order written
)

// StartResult is how one run through Plugin.Claude, Plugin.Script or Restorer.RunAttached ended. At
// most one of NoStart, Cut, Stop and Signal is set; when none is, the child exited on its own with Exit.
type StartResult struct {
	// Output is what Script kept under OutputStdout or OutputMerged, up to its end or its stop; nil
	// otherwise.
	Output []byte
	// Exit is the child's exit code, or -1 when it did not exit on its own: NoStart, Cut, Stop or
	// Signal then says why.
	Exit int
	// Signal is the number of a signal that killed the child on its own, or 0. The stop that Cut or
	// Stop reports sets neither Exit nor Signal.
	Signal int
	// NoStart is why the child could not start, such as no claude on PATH, or nil when it started.
	NoStart error
	// Cut reports that ctx's deadline passed before the child ended, so its group was stopped, or
	// before the call, so nothing started. The caller prints within's 142 lines.
	Cut bool
	// Stop is ctx's cause when ctx was cancelled before its deadline, before the child ended or before
	// the call: its group was stopped, or nothing started. cmd/swarm's stopContext cancels it with
	// the signal's name on TERM, HUP or INT, so the caller exits 128+N. nil otherwise.
	Stop error
}
