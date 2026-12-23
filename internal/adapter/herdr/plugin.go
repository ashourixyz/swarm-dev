// The herdr adapter also runs what the plugin's own commands start (iface.Plugin): claude, a script
// of a plugin copy under bash, and an HTTP read. Each call's bound is the ctx it is given; Runner's
// Group and Ctx are not read. No adapter may import another, so the group start and group stop here
// are this adapter's own, as the gh adapter holds its own.

package herdr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// pluginPoll is how often a stop with a grace looks whether the group has emptied, as binary_within
// looks every 0.1 s (bin/lib/binary.sh).
const pluginPoll = 100 * time.Millisecond

// pluginDrain is how long a stopped run goes on reading kept output once its group is stopped,
// before it closes the pipe: a process that left the group (setsid) can hold it open for ever.
const pluginDrain = time.Second

// pluginReap bounds pluginKillRest: how long a stop goes on KILLing its group once the leader is
// reaped, for a child a fork made as the first KILL landed.
const pluginReap = time.Second

// pluginKillPoll is how often pluginKillRest looks whether the group has emptied.
const pluginKillPoll = 10 * time.Millisecond

// pluginFileHosts are the hosts a file:// URL may name, as curl takes them: none, localhost or
// 127.0.0.1. Fetch refuses any other, where dropping it would read a local file the URL never named.
var pluginFileHosts = []string{"", "localhost", "127.0.0.1"}

// errPluginNoPath is Script's NoStart for an empty Path: bash -- with no script would read commands
// from its stdin.
var errPluginNoPath = errors.New("no script path to run")

var _ iface.Plugin = Runner{}

// Claude runs claude from PATH with call.Args, stdin /dev/null, and stdout and stderr this process's
// own, in a process group of its own, stopped as call.Grace says once ctx ends.
func (r Runner) Claude(ctx context.Context, call iface.StartCall) iface.StartResult {
	return pluginRun(ctx, exec.Command("claude", call.Args...), call.Grace, iface.OutputPass) // no-timeout: pluginRun stops its group by call.Grace once ctx ends; merge --release --upgrade bounds ctx at upgradeUpdateWait, and swarm.sh update's ends on TERM, HUP or INT, as bash's unbounded claude plugin update did
}

// Script runs bash -- call.Path call.Args with call.Env added, less each name that starts with
// call.UnsetPrefix when it is set, in a process group of its own, stopped as call.Grace says once ctx
// ends. The -- keeps a Path that starts with - from being read as an option of bash's. Its stdin is
// this process's when call.Stdin is set, and its output goes where call.Output says.
func (r Runner) Script(ctx context.Context, call iface.StartCall) iface.StartResult {
	if call.Path == "" {
		return iface.StartResult{Exit: -1, NoStart: errPluginNoPath}
	}
	cmd := exec.Command("bash", append([]string{"--", call.Path}, call.Args...)...)
	env := os.Environ()
	if call.UnsetPrefix != "" {
		env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, call.UnsetPrefix) })
	}
	cmd.Env = append(env, call.Env...)
	if call.Stdin {
		cmd.Stdin = os.Stdin
	}
	return pluginRun(ctx, cmd, call.Grace, call.Output)
}

// pluginRun starts cmd (pluginStart) and waits for it to be reaped and for its kept output, if out
// keeps it, to be read to its end, as bash's $( ) reads it, however long a process it started holds
// the pipe. When ctx ends first it stops the group (pluginStop), ends the read (pluginDrained) and
// gives a cut or a stop, never the child's exit, so output ctx cut short never reads as whole. A ctx
// already ended starts nothing. Every path that started cmd returns only once Wait has, so the child
// is reaped.
func pluginRun(ctx context.Context, cmd *exec.Cmd, grace time.Duration, out iface.Output) iface.StartResult {
	if ctx.Err() != nil {
		return pluginEnded(ctx)
	}
	r, err := pluginStart(cmd, out)
	if err != nil {
		return iface.StartResult{Exit: -1, NoStart: err}
	}
	// Each is closed once its goroutine has set what it gives, so a read after it sees that.
	var waitErr error
	waited := make(chan struct{})
	go func() {
		waitErr = cmd.Wait()
		close(waited)
	}()
	var body []byte
	read := make(chan struct{})
	go func() {
		if r != nil {
			body, _ = io.ReadAll(r) // its one error is pluginDrained's close, which a stop reports
			_ = r.Close()
		}
		close(read)
	}()
	var res iface.StartResult
	for w, rd := waited, read; w != nil || rd != nil; {
		select {
		case <-w:
			w = nil
		case <-rd:
			rd = nil
		case <-ctx.Done():
			pluginStop(cmd.Process.Pid, grace, waited)
			pluginDrained(read, r)
			res = pluginEnded(ctx)
			res.Output = body
			return res
		}
	}
	res = pluginExited(cmd.ProcessState, waitErr)
	res.Output = body
	return res
}

// pluginStart starts cmd in a process group of its own. Under OutputPass its stdout and stderr are
// this process's own. Under OutputStdout its stdout is a pipe, stderr dropped, and under OutputMerged
// both are that one pipe, so the two keep the order they were written in; it then gives the pipe's
// read end, which ends once the child and all it started have closed theirs.
func pluginStart(cmd *exec.Cmd, out iface.Output) (*os.File, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if out != iface.OutputStdout && out != iface.OutputMerged {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return nil, cmd.Start()
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = w
	if out == iface.OutputMerged {
		cmd.Stderr = w
	}
	err = cmd.Start()
	_ = w.Close() // the child holds its own copy
	if err != nil {
		_ = r.Close()
		return nil, err
	}
	return r, nil
}

// pluginDrained waits up to pluginDrain for read, the read of r, to end, then closes r, which ends
// it, and waits for that. A nil r has nothing to read: read has already ended.
func pluginDrained(read <-chan struct{}, r *os.File) {
	bound, cancel := context.WithTimeout(context.Background(), pluginDrain)
	defer cancel()
	select {
	case <-read:
		return
	case <-bound.Done():
	}
	_ = r.Close()
	<-read
}

// pluginStop stops the group pgid leads, whose leader's Wait closes waited, and returns once that
// Wait has and the group is empty or pluginReap has passed (pluginKillRest). With no grace it KILLs
// the group at once, as within does (bin/lib/merge.sh). With one it TERMs the group, waits up to
// grace for the leader to be reaped and the group to empty, then KILLs what is left, as
// binary_within does (bin/lib/binary.sh): a process in it that traps TERM, such as a nested
// binary_within's perl, then stops its own group first.
func pluginStop(pgid int, grace time.Duration, waited <-chan struct{}) {
	reaped := false
	if grace > 0 {
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
		bound, cancel := context.WithTimeout(context.Background(), grace)
		defer cancel()
		for bound.Err() == nil {
			if !reaped {
				select {
				case <-waited:
					reaped = true
				default:
				}
			}
			if reaped && pluginGroupGone(pgid) {
				return
			}
			clock.Sleep(pluginPoll)
		}
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL) // ESRCH, a group already empty, is the one error and is fine
	if !reaped {
		<-waited
	}
	pluginKillRest(pgid)
}

// pluginKillRest KILLs the group pgid leads again until no process is left in it, or pluginReap has
// passed. On macOS a group KILL that lands while a member forks kills the member but misses the
// child the fork makes, which then runs on, re-parented to init: a script's `sleep 60 &` outlived
// the stop that way. Each pass KILLs whatever such a fork left in the group, so the loop ends once a
// KILL has found every child. A member another user owns, or a zombie init has yet to reap, keeps
// the group from emptying, and the loop ends at the bound.
func pluginKillRest(pgid int) {
	bound, cancel := context.WithTimeout(context.Background(), pluginReap)
	defer cancel()
	for !pluginGroupGone(pgid) && bound.Err() == nil {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		clock.Sleep(pluginKillPoll)
	}
}

// pluginGroupGone reports whether no process is left in the group pgid leads: a signal 0 to it finds
// none (ESRCH). Any other answer, such as a member another user owns, counts as not gone.
func pluginGroupGone(pgid int) bool {
	return errors.Is(syscall.Kill(-pgid, 0), syscall.ESRCH)
}

// pluginEnded is the result for a ctx that has ended: a cut when its deadline passed, else a stop
// with its cause.
func pluginEnded(ctx context.Context) iface.StartResult {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return iface.StartResult{Exit: -1, Cut: true}
	}
	return iface.StartResult{Exit: -1, Stop: context.Cause(ctx)}
}

// pluginExited is the result for a child that ended on its own: its exit code, or the signal that
// killed it. A Wait that could not reap it (no state) gives Exit -1 and Wait's error as NoStart, so
// no caller reads it as a success.
func pluginExited(state *os.ProcessState, err error) iface.StartResult {
	if state == nil {
		return iface.StartResult{Exit: -1, NoStart: err}
	}
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return iface.StartResult{Exit: -1, Signal: int(status.Signal())}
	}
	return iface.StartResult{Exit: state.ExitCode()}
}

// Fetch GETs addr as curl -fsSL does and gives the body: redirects followed, up to Go's ten, a status
// of 400 or more an error, and a file:// URL read from a local regular file (pluginReadFile), a
// missing one, a FIFO, a device, or one on a host pluginFileHosts does not name, an error. The http client has no file transport, so a server's redirect to a file:// URL fails and
// never reads a local file, as curl's -L refuses one. ctx bounds the whole read, the body's included.
func (r Runner) Fetch(ctx context.Context, addr string) ([]byte, error) {
	u, err := url.Parse(addr)
	if err != nil {
		return nil, err
	}
	if u.Scheme == "file" {
		if !slices.Contains(pluginFileHosts, u.Host) {
			return nil, fmt.Errorf("a file URL on host %q, which only names the local files with no host, localhost or 127.0.0.1", u.Host)
		}
		return pluginReadFile(ctx, u.Path)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("the read answered %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// pluginReadFile reads the regular file at path, with ctx checked before each read of it
// (pluginCtxReader), so a read ctx ends before, during or at its end fails with ctx's error. It
// opens path with O_NONBLOCK, so the open of a FIFO never waits for a writer, then refuses anything
// that is not a regular file, such as a FIFO or a device, whose read could wait or run for ever. A
// regular file's read ends at its end, so nothing goes on in the background.
func pluginReadFile(ctx context.Context, path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is no regular file (%s), so it is not read", path, info.Mode().Type())
	}
	return io.ReadAll(pluginCtxReader{ctx: ctx, r: f})
}

// pluginCtxReader reads r, giving ctx's error in place of a read once ctx has ended.
type pluginCtxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c pluginCtxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
