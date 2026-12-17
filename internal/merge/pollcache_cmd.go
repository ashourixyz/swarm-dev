package merge

import (
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The poll cache's command form, as the Python poll cache's command and run have it, for the binary's
// _poll-cache entry: `_poll-cache <dir> <max-age> -- gh <args...>` prints gh's stdout, from an entry
// under <dir> younger than <max-age> seconds or from a run of gh, and exits as gh did. The watch entry's reads (internal/watch's reads.go) run it in process.

const (
	// pollUsage is the command form's usage line.
	pollUsage = "usage: _poll-cache <dir> <max-age seconds> -- gh <args...>"
	// pollUsageExit is the exit of a call whose arguments do not parse, as the Python poll cache's command
	// gives it.
	pollUsageExit = 2
	// pollProgram is the one command the form runs, as the code host runs only gh. The Python poll cache runs
	// any command, and its one caller passes gh.
	pollProgram = "gh"
	// pollNoStartExit is the exit when gh cannot start, as the Python poll cache's run gives it.
	pollNoStartExit = 127
	// pollSignalExit plus n is the exit when signal n killed gh, as the Python poll cache's run gives it.
	pollSignalExit = 128
	// pollNoStartLine starts the line a gh that cannot start writes on stderr, as the Python poll cache's
	// "poll_cache: %s: " does. Python ends it with the errno's text; the Go ends it with its own reason.
	pollNoStartLine = "poll_cache: " + pollProgram + ": "
)

// PollCmd is what the command form works through: the code host and the store, the pid a lock it
// takes holds, which is the process's own, and a waiter's pause between looks at another reader's
// lock, which must sleep unscaled, as Python's time.sleep does. What it prints goes to Stdout and
// Stderr. It writes only under the folder its caller names, as the Python poll cache does; the refusal of
// the project the tests forbid is the frame's (bin/swarm.sh), which the watch entry passes first.
type PollCmd struct {
	Host           iface.CodeHost
	Store          iface.Store
	Pid            int
	Pause          func(time.Duration)
	Stdout, Stderr io.Writer
}

// pollFailed is a gh run that failed, as the Python poll cache's Failed is: the exit code, and gh's stdout
// and stderr, which the command passes on and never keeps.
type pollFailed struct {
	code     int
	out, err []byte
}

func (f *pollFailed) Error() string { return "gh failed with exit " + strconv.Itoa(f.code) }

// PollCache runs the command form on args, as the Python poll cache's command does, and returns its exit
// code. With a max age above 0, a read goes through the cache in <dir> (pollThrough): a kept entry
// of the same argv stands in for gh, and only a run that exits 0 is kept. A max age of 0 runs gh with
// no cache. A run that exits 0 writes gh's stderr first, then its stdout, which a kept read writes
// alone. A failed run writes gh's stdout, then its stderr, so the last line is the error, as when
// both went to one pipe, and returns gh's exit code. Arguments that do not parse write pollUsage on
// stderr and return pollUsageExit, and start no gh.
func PollCache(d PollCmd, args []string) int {
	age, ok := pollArgs(args)
	if !ok {
		_, _ = io.WriteString(d.Stderr, pollUsage+"\n")
		return pollUsageExit
	}
	argv := args[3:]
	on := pollOn{}
	if age > 0 {
		// The command form has no Deps: its age file is the process's, as the Python poll cache's is.
		on = pollOn{c: newPollCache(d.Store, args[0], os.Getenv), maxAge: age, pause: d.Pause, pid: d.Pid}
	}
	read := pollRead{argv: argv, fetch: func() (string, error) { return pollRun(d, argv[1:]) }}
	// context.Background never ends, so no wait or read is cut short, as Python's run has no bound.
	out, err := pollThrough(context.Background(), on, read, func(s string) (string, error) { return s, nil })
	if err != nil {
		// pollRun's *pollFailed is the one error a read gives here, as the accept above gives none.
		f := err.(*pollFailed)
		_, _ = d.Stdout.Write(f.out)
		_, _ = d.Stderr.Write(f.err)
		return f.code
	}
	_, _ = io.WriteString(d.Stdout, unescapeBytes(out))
	return 0
}

// pollArgs returns the max age args give and true, when they parse as the Python poll cache's command
// parses them: a <dir> that is not empty, a <max-age> of digits, --, and then gh with its arguments.
// Python's isdigit also takes other scripts' digits, which no caller passes, and its int any size;
// here they and digits past an int's range are bad usage.
func pollArgs(args []string) (int, bool) {
	if len(args) < 4 || args[0] == "" || args[2] != "--" || args[3] != pollProgram {
		return 0, false
	}
	for i := 0; i < len(args[1]); i++ {
		if !isDigit(args[1][i]) {
			return 0, false
		}
	}
	age, err := strconv.Atoi(args[1])
	return age, err == nil
}

// pollRun runs gh with args through the code host, as the Python poll cache's run does. Python's run has no
// bound, so the context never ends and no run is cut short. On exit 0 it writes gh's stderr on
// d.Stderr and returns gh's stdout as Python's surrogateescape reads it (surrogateEscape), so put
// keeps every byte. Otherwise it returns a *pollFailed with gh's output and its exit code: 128 + n
// when signal n killed gh, and 127, with one line naming why and no output of gh's, when gh cannot
// start.
func pollRun(d PollCmd, args []string) (string, error) {
	run := d.Host.Run(context.Background(), args...)
	switch {
	case run.NoStart != nil:
		return "", &pollFailed{code: pollNoStartExit, err: []byte(pollNoStartLine + innermost(run.NoStart).Error() + "\n")}
	case run.Signal != 0:
		return "", &pollFailed{code: pollSignalExit + run.Signal, out: run.Stdout, err: run.Stderr}
	case run.Exit != 0:
		return "", &pollFailed{code: run.Exit, out: run.Stdout, err: run.Stderr}
	}
	_, _ = d.Stderr.Write(run.Stderr)
	return surrogateEscape(run.Stdout), nil
}

// innermost is the last error in err's chain: why the start failed, such as exec's "executable file
// not found in $PATH" or an errno's text, past the wrappers that name gh again.
func innermost(err error) error {
	for next := errors.Unwrap(err); next != nil; next = errors.Unwrap(err) {
		err = next
	}
	return err
}

// surrogateEscape is b as Python's decode("utf-8", "surrogateescape") gives it, in the form
// pyvalues' writers take a lone surrogate in: each byte that is not part of a UTF-8 character, b,
// becomes U+DC00+b, in the three bytes UTF-8 would give it. A fresh read and a kept one then hold
// the same text, which unescapeBytes turns back into gh's bytes.
func surrogateEscape(b []byte) string {
	var s strings.Builder
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		if r == utf8.RuneError && n == 1 {
			writeRune(&s, 0xdc00+rune(b[0]))
		} else {
			s.Write(b[:n])
		}
		b = b[n:]
	}
	return s.String()
}

// unescapeBytes is s as Python's encode("utf-8", "surrogateescape") gives it: each lone surrogate
// from U+DC80 to U+DCFF becomes the byte it stands for, U+DC00 less, and the rest is kept. Python
// raises UnicodeEncodeError on any other lone surrogate, which only a hand-written entry holds; here
// it is kept as its three bytes.
func unescapeBytes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := pyRune(s[i:])
		if 0xdc80 <= r && r <= 0xdcff {
			b.WriteByte(byte(r - 0xdc00))
		} else {
			b.WriteString(s[i : i+n])
		}
		i += n
	}
	return b.String()
}
