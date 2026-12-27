package iface

import "os"

// GhThrough runs the real gh for the gh shim (bin/gh-shim/gh), which must hand gh its own streams,
// where CodeHost's Run closes stdin and captures the output. It sits in its own file, so CodeHost is
// unchanged. internal/adapter/gh's Shim implements it.
type GhThrough interface {
	// Through runs the gh at path with args, files as its stdin, stdout and stderr, and this
	// process's environment, and waits for gh to end, not for a process gh started that still holds
	// a file. It has no bound: the shim is gh to its caller, which bounds the call. It catches TERM,
	// INT and HUP while gh runs and forwards each, INT as TERM; one ignored when the process started
	// stays ignored. gh starts with INT and QUIT ignored, as bash's & starts a job, and is ended when
	// this process is killed outright. On Linux it starts gh itself, and the error is for a gh that
	// could not start. Elsewhere one sh starts gh, and the error is for that sh: a gh at path the sh
	// cannot run gives its code, 127 or 126, and its line on stderr, as bash's run of it does.
	Through(path string, args []string, files GhFiles) (GhExit, error)
}

// GhFiles are the three files gh gets as its own: the descriptors themselves, never a copy through a
// pipe, so gh can read the caller's stdin as it wants and the run ends when gh does.
type GhFiles struct {
	Stdin, Stdout, Stderr *os.File
}

// GhExit is how a Through run ended.
type GhExit struct {
	// Code is gh's exit code; 128+N for a gh signal N killed; 130 when an INT came and gh died on the
	// TERM it was forwarded as, as an interrupted gh in the foreground would.
	Code int
	// Signal is the last signal caught while gh ran, by its name as bash's trap gives it (TERM, INT or
	// HUP), or empty when none came. A caller keeps nothing of a run a signal cut.
	Signal string
}
