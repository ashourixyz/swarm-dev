// Package iface holds the four interfaces the rules packages take in place of starting a process or
// touching a file: the agent runner, the code host, the repo and the store. Each has exactly one
// implementation, under internal/adapter/. The types an interface's methods take or give sit here
// beside it.
//
// Each interface holds only the methods a ported command calls: a port adds the ones it needs.
package iface

import "context"

import "io/fs"

import "time"

// AgentRunner starts, reads and stops the agents. herdr is its one implementation
// (internal/adapter/herdr). It embeds what an agent's start runs (internal/start): the workspaces and
// panes it opens, the shell it types into, the start and report, the version checks, the brief and the
// renames.
type AgentRunner interface {
	Workspaces
	Panes
	Shells
	Starts
	Versions
	Prompts
	Names
	// Version runs herdr --version from PATH and gives what it printed, killing herdr once bound
	// passes. The error is for a herdr that could not start, that failed, or that bound cut short.
	Version(bound time.Duration) (string, error)
	// Agents runs herdr agent list from PATH and gives its stdout, the JSON list of every agent herdr
	// holds, killing herdr once bound passes. The error is for a herdr that could not start, that
	// failed, or that bound cut short.
	Agents(bound time.Duration) ([]byte, error)
	// Panes runs herdr pane list from PATH and gives its stdout, the JSON list of every pane, killing
	// herdr once bound passes. The error is for a herdr that could not start or that failed, and wraps
	// context.DeadlineExceeded when bound cut it short.
	Panes(bound time.Duration) ([]byte, error)
	// Workspaces runs herdr workspace list from PATH and gives its stdout, the JSON list of every
	// workspace, killing herdr once bound passes. The error is for a herdr that could not start or that
	// failed, and wraps context.DeadlineExceeded when bound cut it short.
	Workspaces(bound time.Duration) ([]byte, error)
	// Tabs runs a bare herdr tab list from PATH, no workspace named, and gives its stdout, the JSON list
	// of every tab, killing herdr once bound passes. The error is for a herdr that could not start or
	// that failed, and wraps context.DeadlineExceeded when bound cut it short.
	Tabs(bound time.Duration) ([]byte, error)
	// Processes runs ps -A -o columns from PATH and gives its stdout, killing ps once bound passes.
	// The error is for a ps that could not start, that failed, or that bound cut short.
	Processes(columns string, bound time.Duration) (string, error)
	// ProcessesWide runs ps -A -ww -o columns from PATH and gives its stdout, killing ps once bound
	// passes. -ww keeps each line whole, however long, where Processes' ps may cut it at the
	// terminal's width. The error is for a ps that could not start, that failed, or that bound cut
	// short.
	ProcessesWide(columns string, bound time.Duration) (string, error)
	// FileHeld reports whether a process holds path, made absolute and its symlinks resolved, open. It
	// reads /proc/*/fd where /proc/self/fd is a folder, and otherwise runs lsof -t -w -- <path> from
	// PATH, either stopped once bound passes. Only lsof's exit 1 with nothing on stdout or stderr is not
	// held, and its exit 0 is held. The error says it is not known: path is no regular file, the scan
	// or lsof was cut short by bound, or lsof could not start or gave any other exit or output.
	FileHeld(path string, bound time.Duration) (bool, error)
	// ReadPane runs herdr agent read <pane> --source recent-unwrapped from PATH and gives its stdout,
	// killing herdr once bound passes. cut reports that bound passed first, or was not positive so
	// herdr never started; the text is then empty. The error is for a herdr that could not start, that
	// failed, or that bound cut short; on a failed exit the text is still what herdr printed.
	ReadPane(pane string, bound time.Duration) (text string, cut bool, err error)
	// Events dials herdr's unix socket at socket, giving up at deadline. The error is for a socket that
	// could not be reached by then.
	Events(socket string, deadline time.Time) (EventStream, error)
	// Sleep runs sleep from PATH with arg as given, such as 20 or 0.600, as bash's pauses do, so a
	// test's stub sleep logs and steers each pause. sleep is killed when ctx ends. The error is for a
	// sleep that could not start, that failed, or that ctx cut short.
	Sleep(ctx context.Context, arg string) error
	// ClaudeAgents runs claude agents --json from PATH and gives its stdout, killing claude when ctx
	// ends, so the caller's deadline bounds it. The error is for a claude that could not start, that
	// failed, or that ctx cut short.
	ClaudeAgents(ctx context.Context) ([]byte, error)
}

// EventStream is one connection to herdr's socket, which reads and writes one line at a time.
type EventStream interface {
	// Send writes line and a newline, giving up at deadline. A line holding a newline is refused.
	Send(line []byte, deadline time.Time) error
	// ReadLine gives the next line herdr sent, without its newline, giving up at deadline however
	// slowly herdr sends it. Part of a line read before the deadline is kept for the next call. Past
	// the deadline the error wraps os.ErrDeadlineExceeded; once herdr closes the connection it wraps
	// io.EOF.
	ReadLine(deadline time.Time) ([]byte, error)
	// Close closes the connection.
	Close() error
}

// CodeHost reads and changes pull requests, checks and merges. gh is its one implementation
// (internal/adapter/gh).
type CodeHost interface {
	// Run runs gh from PATH with args, stdin closed, and gives what it wrote and how it ended. It reads
	// gh's output to its end, which a process gh started can hold open after gh exits. When ctx ends
	// before that, gh is killed, the reading stops and the result is cut short. The context is the
	// caller's bound: one with a deadline bounds the run, and one with none, as the Python ci_gate's calls have,
	// leaves gh to end on its own unless the caller cancels it.
	Run(ctx context.Context, args ...string) GhResult
}

// GhResult is what one gh run gave. At most one of NoStart, CutShort and Signal is set; when none is,
// gh exited with Exit.
type GhResult struct {
	// Stdout and Stderr hold every byte gh wrote to each, bytes that are not UTF-8 included. A run cut
	// short holds what Run had read when ctx ended.
	Stdout, Stderr []byte
	// Exit is gh's exit code, or -1 when gh did not exit: NoStart, CutShort or Signal then says why.
	Exit int
	// Signal is the number of the signal that killed gh, or 0 when none did. The kill that cuts a run
	// short sets CutShort, not Signal.
	Signal int
	// NoStart is why gh could not start, such as no gh on PATH, or nil when it started.
	NoStart error
	// CutShort reports that ctx ended before gh and its output did, so gh was killed and Run stopped
	// reading then, or that ctx had already ended, so gh never started.
	CutShort bool
}

// Repo reads and changes the git repository and its worktrees, and runs the signer programs git
// names. git is its one implementation (internal/adapter/git).
type Repo interface {
	// Run runs git -C call.Dir with call.Args, with call.Stdin on its stdin (none when it is empty) and
	// call.Env added to the process's own environment, and kills it once call.Bound passes. The error is only for a git that could not
	// start, or a Bound that is not positive.
	Run(call GitCall) (GitResult, error)
	// RunSigner is only for git and the signer programs git names (gpg, gpg-connect-agent, ssh-add,
	// ssh-keygen). It runs call.Argv with no stdin and stderr dropped, in a session of its own, and
	// kills that whole process group once call.Bound passes. The error is only for a program that
	// could not start, an empty Argv, or a Bound that is not positive.
	RunSigner(call SignerCall) (SignerResult, error)
	// LookPath gives the path a bare name finds on PATH, as shutil.which does. A name found through a
	// relative entry of PATH (an empty one, ".", or any other folder that is not absolute) is an
	// error, so the caller treats it as not found, where shutil.which gives the relative path. With
	// PATH unset or empty, every name is an error, where shutil.which falls back to the system's
	// default path.
	LookPath(name string) (string, error)
	// Probe runs the one fixed command probe names from PATH, with no stdin and its output dropped,
	// and kills it once bound passes. It reports whether the command exited 0 within bound. The error
	// is only for a program that could not start, a probe it does not know, or a bound that is not
	// positive.
	Probe(probe Probe, bound time.Duration) (bool, error)
}

// Probe is one of the fixed commands Repo.Probe runs, each a start whose time or exit says something
// about the machine.
type Probe int

// The commands Repo.Probe runs.
const (
	ProbeGitVersion Probe = iota + 1 // git --version: a start that does next to nothing, to time
	ProbeDockerInfo                  // docker info: exits 0 only when a docker daemon answers
)

// GitCall is one run of git through Repo.Run.
type GitCall struct {
	Dir   string        // the folder git runs in, passed as git -C <Dir>
	Env   []string      // KEY=value pairs added to the process's own environment; a later one wins
	Bound time.Duration // how long git may run before it is killed; must be positive
	Args  []string      // the arguments after -C <Dir>
	Stdin string        // the bytes git reads on its stdin; empty gives git no stdin, as /dev/null does
	// MaxLines, when positive, is how many lines of stdout Run reads: at that many it stops reading,
	// closes the pipe and kills git, as head -n stops git. Zero reads stdout to its end.
	MaxLines int
}

// GitResult is what one git run gave.
type GitResult struct {
	Code     int    // the exit status, or minus the signal that killed git, as Python's returncode
	Stdout   string // the bytes git wrote to its stdout, unchanged
	Stderr   string // the bytes git wrote to its stderr, unchanged
	TimedOut bool   // the bound passed before git and its output were done; Code and the output are then what it left
	Cut      bool   // stdout reached the call's MaxLines, Stdout holds those lines alone, and Run killed git
}

// SignerCall is one run of git, or of a signer program git names, through Repo.RunSigner.
type SignerCall struct {
	Dir   string        // the folder the program runs in; "" runs it in the caller's own, as sign_call did
	Bound time.Duration // how long the program's process group may run before it is killed; must be positive
	Argv  []string      // the program, a path or a bare name found on PATH as LookPath finds it, then its arguments
}

// SignerResult is what one run through Repo.RunSigner gave.
type SignerResult struct {
	Code     int    // the exit status, or minus the signal that killed the program, as Python's returncode
	Stdout   string // the bytes the program wrote to its stdout, raw; the caller reads them as text
	TimedOut bool   // the bound passed before the program and its output were done, and its group was killed
}

// Store reads and writes .swarm/, the board's files and the files bin/swarm.sh hands the binary. It
// also reads a file bash names in an argument, such as .claude.json. internal/adapter/store is its one
// implementation.
// It also says whether a lock's holder still runs, what python3 --version says, the machine's
// load and core count, and whether a folder's make knows a target.
type Store interface {
	// ReadFile returns all of path's bytes, or the error the read returned.
	ReadFile(path string) ([]byte, error)
	// Stat returns path's file info, following a symlink. Its error wraps fs.ErrNotExist or
	// fs.ErrPermission where the stat failed for that reason.
	Stat(path string) (fs.FileInfo, error)
	// Lstat returns path's file info without following a last symlink. Its error wraps as Stat's does.
	Lstat(path string) (fs.FileInfo, error)
	// RealPath returns the physical path `cd <dir> && pwd -P` prints, failing for a missing path or a file.
	// It does not fail for a folder the caller may not enter, and gives a leading // as one slash.
	RealPath(dir string) (string, error)
	// AppendLine makes path's parent folders as mkdir -p does, then adds line and a newline to the end
	// of path in one write, making the file 0666 before the umask if it is missing.
	AppendLine(path, line string) error
	// Glob returns the paths under dir that pattern matches, sorted, as Python's
	// glob.glob(os.path.join(glob.escape(dir), pattern)) does: dir is literal, and a pattern level that
	// does not start with a dot matches no dot name. Its one error is filepath.ErrBadPattern, which a
	// pattern with an empty, . or .. level gets too.
	Glob(dir, pattern string) ([]string, error)
	// ReadDir returns path's entries sorted by name, dot names included, each with its type and a
	// symlink not followed, as os.listdir and os.walk list a folder. Its error is the *fs.PathError the
	// os gave, so a caller can read its errno, such as ENOENT or ENOTDIR.
	ReadDir(path string) ([]fs.DirEntry, error)
	// IsFile reports whether path, its symlinks followed, is a regular file, as os.path.isfile does.
	IsFile(path string) bool
	// MkdirAll makes path and each missing folder above it, as mkdir -p does, returning the os error.
	MkdirAll(path string) error
	// WriteAtomic makes path hold data through a temp file in path's folder renamed over it. When a step
	// fails it removes the temp file, leaves path as it was and returns the os error.
	WriteAtomic(path string, data []byte) error
	// WriteFile makes path hold data and nothing else, as Python's open(path, "w") and one write do,
	// returning the os error.
	WriteFile(path string, data []byte) error
	// WriteFilePerm makes path hold data and nothing else. A new file is made with perm before the
	// umask, as open(2) makes it, so a copy gets its template's mode as cp gives it; a file already
	// there is truncated and keeps its mode. It returns the os error.
	WriteFilePerm(path string, data []byte, perm fs.FileMode) error
	// KeepMeta sets dest's permission bits to src's mode & 0o777 and its access and modification times
	// to src's, to the nanosecond, as os.chmod and os.utime(ns=...) do, following symlinks, returning
	// the os error.
	KeepMeta(src, dest string) error
	// Rename moves the file oldpath to newpath, over any file there, as Python's os.replace does,
	// returning the os error.
	Rename(oldpath, newpath string) error
	// Remove deletes the file or symlink path, never a folder, returning the os error.
	Remove(path string) error
	// CreateExclusive makes path holding data, or fails with an error wrapping fs.ErrExist when
	// path is there, as an open with O_CREAT|O_EXCL does. When the write fails it removes path again.
	CreateExclusive(path string, data []byte) error
	// MakeDir makes the folder path, or fails with an error wrapping fs.ErrExist when anything is
	// there, as mkdir(2) does, so of two callers at once one makes it. Its parent must be there.
	MakeDir(path string) error
	// RemoveDir deletes the folder path when it is empty, never a file, returning the os error.
	RemoveDir(path string) error
	// RemoveAll deletes path and everything under it, as rm -rf does: nil when nothing is there, and
	// a symlink removed, never followed. Otherwise it returns the os error.
	RemoveAll(path string) error
	// MakePrivateDir makes the folder path at 0700 whatever the umask, short of one that takes the
	// owner's read bit: a mkdir, then a chmod that follows no symlink. A folder already there is kept
	// and set to 0700. It makes no parent: it fails with the os error when the parent is missing, and
	// with an error wrapping fs.ErrExist when a file or symlink is at path.
	MakePrivateDir(path string) error
	// Chmod sets path's permission bits to mode, as chmod(1) with an octal mode does, following a
	// symlink, returning the os error.
	Chmod(path string, mode fs.FileMode) error
	// MkdirTemp makes a new folder at 0700 in dir, named pattern with its last * taken by a random
	// string, as mktemp -d does, and returns its path. An empty dir is $TMPDIR, or /tmp when that is
	// unset or empty, as ${TMPDIR:-/tmp} gives.
	MkdirTemp(dir, pattern string) (string, error)
	// WritePrivate makes path hold data at mode 0600 whatever the umask: it removes the file or
	// symlink at path, then makes path afresh with O_CREAT|O_EXCL and a chmod. So an old file's mode,
	// a symlink's target and a hard link's other name are never written through.
	WritePrivate(path string, data []byte) error
	// Alive reports whether process pid runs, one another user owns too; false for a pid of 0 or
	// less, which would name a process group.
	Alive(pid int) bool
	// WriteLine makes path hold line and a newline, and nothing else.
	WriteLine(path, line string) error
	// AppendLines adds each line, with a newline, to the end of path, making the file if it is missing.
	AppendLines(path string, lines []string) error
	// ReadTail returns path's bytes from n before its end to the end, all of them for a file shorter
	// than n, and the size the file had. Its error wraps fs.ErrNotExist for a missing path.
	ReadTail(path string, n int64) (tail []byte, size int64, err error)
	// ReadFrom returns path's bytes past offset, none for an offset at or past its end. Its error
	// wraps as ReadTail's does.
	ReadFrom(path string, offset int64) ([]byte, error)
	// Inode returns path's inode number, its symlinks followed, as perl's stat reads it, which no
	// fs.FileInfo method gives. Its error wraps fs.ErrNotExist for a missing path.
	Inode(path string) (uint64, error)
	// WalkFiles returns each regular file under dir, at any depth, whose name ends in suffix, mapped
	// to its mtime. dir is taken literally, and a dot name below it is skipped, as Python's recursive
	// glob of **/*<suffix> skips it. Its error is the os error for a dir that cannot be listed.
	WalkFiles(dir, suffix string) (map[string]time.Time, error)
	// PythonVersion runs python3 --version from PATH and gives what it printed, killing python3 once
	// bound passes, for doctor's check of the Python bin/lib needs. The error is for a python3 that
	// could not start, that failed, or that bound cut short.
	PythonVersion(bound time.Duration) (string, error)
	// MachineLoad runs uptime, under LC_ALL=C, and getconf _NPROCESSORS_ONLN from PATH and gives what
	// each printed on stdout, killing each once bound passes, for story --strict's check of max_load:
	// "" for one that could not start, that failed, or that bound cut short.
	MachineLoad(bound time.Duration) (uptime, cores string)
	// HasMakeTarget runs make -n target from PATH in dir, with stdin, stdout and stderr on /dev/null,
	// in a process group of its own that is killed whole once bound passes. It reports whether make
	// exited 0 within bound: false past the bound or on any failure.
	HasMakeTarget(dir, target string, bound time.Duration) bool
}
