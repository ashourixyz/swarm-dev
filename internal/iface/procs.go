package iface

// ProcSignal is a signal Procs.Signal sends: TERM, STOP or KILL, and no other.
type ProcSignal int

// The signals Procs.Signal sends. The zero ProcSignal is none of them, so a value left unset is
// refused, never sent as some default.
const (
	ProcTerm ProcSignal = iota + 1
	ProcStop
	ProcKill
)

// Procs says whether a process lives and signals one process. herdr is its one implementation
// (internal/adapter/herdr/signal.go).
type Procs interface {
	// Alive reports whether pid is a process that has not exited. It is false for a pid no process
	// has and for a zombie, one that has exited and has not been waited, read from the process table's
	// state, since kill -0 succeeds on a zombie. A pid that is not positive is never alive.
	Alive(pid int) bool
	// Signal sends sig to pid alone, never to its group or its children. A pid that is not positive is
	// refused, since kill(2) reads 0 and -1 as many processes. The error is for a refused pid or
	// signal, or one kill(2) could not send, such as to a pid no process has.
	Signal(pid int, sig ProcSignal) error
}
