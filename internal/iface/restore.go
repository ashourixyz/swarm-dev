package iface

// Restorer runs claude in a restored pane, where the resume command stands in for claude itself: on
// the caller's own terminal, under an environment the caller gives whole. Plugin's Claude cannot, as
// it closes stdin and starts a group of its own, which the terminal stops when it reads (SIGTTIN). It
// sits in its own file, so AgentRunner in iface.go is unchanged. herdr.Runner is its one
// implementation (internal/adapter/herdr): it starts claude as the agent runner does, so it needs no
// adapter of its own.
type Restorer interface {
	// RunAttached runs claude with args and waits for it to end, however long that takes. claude is
	// looked up on the PATH env holds, never this process's, as Python's os.execvpe looks a program
	// up, and its environment is env alone, KEY=value pairs of which a later one wins. Its stdin,
	// stdout and stderr are this process's own, and it stays in this process's group, so it reads the
	// terminal. A TERM, HUP or INT this process gets meanwhile is passed to claude, and does not end
	// this process; one this process has ignored stays ignored, by claude too. A terminal's own INT
	// (Ctrl-C while claude does not hold the terminal raw) or HUP goes to the whole group, so claude
	// gets that one from the terminal and once more from here.
	//
	// The result is claude's exit code, the signal that killed it, for which the caller exits 128+N,
	// or NoStart when no claude could start. It never sets Output, Cut or Stop.
	RunAttached(args, env []string) StartResult
	// TTYName is the path of the terminal this process's stdin is, as ttyname(3) names it
	// (/dev/ttys001, /dev/pts/1), or "" when stdin is no terminal or its name cannot be read.
	TTYName() string
}
