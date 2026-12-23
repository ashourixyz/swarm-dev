package iface

// ProcSignal is a signal Procs sends: TERM, STOP, KILL or USR1 to one pid, TERM or KILL to a group,
// and no other.
type ProcSignal int

// The signals Procs sends. The zero ProcSignal is none of them, so a value left unset is refused,
// never sent as some default.
const (
	ProcTerm ProcSignal = iota + 1
	ProcStop
	ProcKill
	ProcUsr1
)

// Procs says whether a process lives and signals one process or one group. herdr is its one
// implementation (internal/adapter/herdr/signal.go).
type Procs interface {
	// Alive reports whether pid is a process that has not exited. It is false for a pid no process
	// has and for a zombie, one that has exited and has not been waited, read from the process table's
	// state, since kill -0 succeeds on a zombie. A pid that is not positive is never alive.
	Alive(pid int) bool
	// Signal sends sig (TERM, STOP, KILL or USR1) to pid alone, never to its group or its children. A
	// pid that is not positive is refused, since kill(2) reads 0 and -1 as many processes, and so is one
	// past pid_t's 32 bits, which kill(2) would read as 0 or -1. The error is for a refused pid or
	// signal, or one kill(2) could not send, such as to a pid no process has.
	Signal(pid int, sig ProcSignal) error
	// SignalGroup sends sig, TERM or KILL alone, to every process in the group pgid names. A pgid
	// below 2 is refused and nothing is sent, since kill(2) reads -1 as every process this user may
	// signal and -0 as this process's own group, and so is one past pid_t's 32 bits, whose negative
	// kill(2) would read as 0 or -1. The error is for a refused pgid or signal, or one kill(2) could
	// not send, such as to a group no process is in.
	SignalGroup(pgid int, sig ProcSignal) error
}
