package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The bridge runs another swarm.sh command as a process of its own: `bash <SWARMDEV_HOME>/bin/swarm.sh
// <name> <args>` with SWARM_PROJECT set to the frame's project, so the nested run resolves this project
// from any cwd. Every other variable passes as the binary got it, but those the call adds (bridgeEnv) or
// drops (bridgeUnset), and the SWARMDEV_ names, which swarm.sh sets itself. SWARM_GH_VIA passes:
// main sets it before the entry runs (mainGhEnv), so the nested call logs its gh calls under the same via
// and knows it is nested. stdin, stdout and stderr are the call's own, and the exit code is the nested call's.
// A tell runs it three more ways: with one run's own variables and its last swarm: line kept
// (bridgeWith, bridgeLast), detached and not waited on (bridgeStart), and as a child the caller polls
// and waits on (bridgeChild). wait --lead's detached starts go through bridgeStart too. The waiter
// that closes a finished pane starts through bridgeOrphan. bridgeProgram runs another version's binary.
//
// This is the one file of cmd/ that may import os/exec (internal/layers' bridgeFile).

// envSwarmProject names the project for the nested swarm.sh, as the binary's frame reads it (internal/frame).
const envSwarmProject = "SWARM_PROJECT"

// swarm runs bin/swarm.sh's command name with args, its stdout to stdout, and returns its exit code. A
// frame with no home fails with exitUsage, since the script would be a path relative to the cwd. A bash that
// cannot start, or a run a signal ends (it has no exit code), fails as die() does, with exit 1. A call with a
// context of its own (status's signal catch) runs it through bridgeWithin under that context, so the
// context's end kills bash and all it started.
func (c *call) swarm(stdout io.Writer, name string, args ...string) int {
	if c.ctx != nil {
		return c.bridgeWithin(c.ctx, stdout, name, args...)
	}
	if c.frame.home == "" {
		return c.die(exitUsage, name+": the frame names no plugin root (SWARMDEV_HOME), so there is no swarm.sh to run")
	}
	script := filepath.Join(c.frame.home, "bin", "swarm.sh")
	cmd := exec.Command("bash", append([]string{script, name}, args...)...)
	c.bridgeWire(cmd, stdout)
	return c.bridgeExit(cmd.Run(), script, name)
}

// bridgeCutExit is bridgeWithin's exit code for a run its context cut, or never started, as within's
// 142 (bin/lib/merge.sh).
const bridgeCutExit = 142

// bridgeGrace is how long, once bridgeWithin has sent bash's group TERM, it waits for the group to
// empty and for bash to be waited for before it gives up on it: a program that left the group can hold
// its output open. signalsEndGroup gives a group still not empty after its KILL up to one more
// bridgeGrace, so a run is cut by twice it past its deadline at the most.
const bridgeGrace = time.Second

// bridgePoll is how often bridgeWithin, once it has sent the group TERM, looks whether it has emptied.
const bridgePoll = 10 * time.Millisecond

// bridgeWithin runs swarm.sh's command name as swarm does, for an entry that must not wait past a
// deadline, as _lead-stop's Stop hook must not. It is bound by ctx as within bounds a command
// (bin/lib/merge.sh): bash starts in a process group of its own (signals.go's signalsGroupAttr), and
// once ctx ends signalsEndGroup ends that whole group: SIGTERM, then, once it is empty or bridgeGrace
// has passed, SIGKILL, and a read for up to bridgeGrace more while a member the KILL has not yet
// emptied (one not reaped yet) holds it, so nothing bash started runs on past the deadline, even when
// bash itself has exited and a child of its still holds its output. The TERM comes first for within:
// its perl traps it and kills the read it started in a group of its own, which a SIGKILL of bash's
// group would leave running. Until then it waits as swarm does. A ctx already done starts nothing. A
// run ctx cut, or never started, gives bridgeCutExit and prints nothing; one that ended first gives what
// swarm would. Any other program that leaves the group (setsid) is out of its reach, as it is out of
// within's.
func (c *call) bridgeWithin(ctx context.Context, stdout io.Writer, name string, args ...string) int {
	return c.bridgeGroupRun(ctx, 0, stdout, name, args...)
}

// bridgeJoined is bridgeWithin with bash in the process group pgid leads (signalsJoinGroupAttr), as
// upgrade's fresh start runs swarm.sh restart in the group its guard leads (upgrade.go), so the guard's
// KILL reaches it too. Once ctx ends, bash alone is KILLed, as the group is its owner's to end.
func (c *call) bridgeJoined(ctx context.Context, pgid int, stdout io.Writer, name string, args ...string) int {
	return c.bridgeGroupRun(ctx, pgid, stdout, name, args...)
}

// bridgeGroupRun is bridgeWithin, bash in a group of its own for a pgid of 0, else in pgid's
// (bridgeJoined).
func (c *call) bridgeGroupRun(ctx context.Context, pgid int, stdout io.Writer, name string, args ...string) int {
	if ctx.Err() != nil {
		return bridgeCutExit
	}
	if c.frame.home == "" {
		return c.die(exitUsage, name+": the frame names no plugin root (SWARMDEV_HOME), so there is no swarm.sh to run")
	}
	script := filepath.Join(c.frame.home, "bin", "swarm.sh")
	// No context of exec's: its cancel would kill bash alone, and Wait could then return before
	// the group kill below.
	cmd := exec.Command("bash", append([]string{script, name}, args...)...)
	c.bridgeWire(cmd, stdout)
	cut, err := bridgeGroupCmd(ctx, pgid, bridgeGrace, cmd)
	if cut {
		return bridgeCutExit
	}
	return c.bridgeExit(err, script, name)
}

// bridgeGroupCmd runs cmd in a process group of its own for a pgid of 0, else in pgid's, and gives the error
// its start or its end gave. Once ctx ends it ends the group, or cmd alone in pgid's, as bridgeWithin says,
// with grace for each wait, and gives cut.
func bridgeGroupCmd(ctx context.Context, pgid int, grace time.Duration, cmd *exec.Cmd) (cut bool, err error) {
	cmd.SysProcAttr = signalsGroupAttr()
	if pgid > 0 {
		cmd.SysProcAttr = signalsJoinGroupAttr(pgid)
	}
	if err := cmd.Start(); err != nil {
		return false, err
	}
	// Buffered, so the goroutine ends once Wait does even when nothing waits for it.
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	select {
	case err := <-waited:
		return false, err
	case <-ctx.Done():
	}
	// The group's id is cmd's pid. Wait has not returned, so a child of cmd still holds the group.
	left, stop := context.WithTimeout(context.Background(), grace)
	defer stop()
	if pgid > 0 {
		_ = cmd.Process.Kill()
	} else {
		signalsEndGroup(cmd.Process.Pid, grace, bridgePoll)
	}
	select {
	case err := <-waited:
		// The group was killed at the deadline, so the error says no more than that.
		_ = err
	case <-left.Done():
	}
	return true, nil
}

// bridgeProgramGrace is how long a program bridgeProgram cut has to end what it started in groups of its
// own, each of which can take twice bridgeGrace, before its KILL.
const bridgeProgramGrace = 3 * bridgeGrace

// bridgeProgram runs program, another version's swarm binary, with args and env alone as its environment,
// and waits for it. outside_run.go hands the scheduled check over to the installed version so: Go's exec in
// place (syscall.Exec) is no start the module may make. Once ctx ends its group gets a TERM, which the
// program takes to end its own runs, and a KILL after bridgeProgramGrace. It gives the program's exit code
// with no error when it ended by itself, and 1 with why when it could not start or a signal or ctx ended it.
func (c *call) bridgeProgram(ctx context.Context, program string, env []string, args ...string) (int, error) {
	cmd := exec.Command(program, args...) // no-timeout: bridgeGroupCmd ends its group once ctx ends
	cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = env, c.stdin, c.stdout, c.stderr
	cut, err := bridgeGroupCmd(ctx, 0, bridgeProgramGrace, cmd)
	var exitErr *exec.ExitError
	switch {
	case cut:
		return 1, errors.New("it was cut at its deadline")
	case errors.As(err, &exitErr) && exitErr.ExitCode() >= 0:
		return exitErr.ExitCode(), nil
	case err != nil:
		return 1, err
	}
	return 0, nil
}

// bridgeFloor is the least time bridgeFor gives a run, as within's floor of a second (bin/lib/merge.sh).
const bridgeFloor = time.Second

// bridgeFor runs swarm.sh's command name as bridgeWithin does, bound to left from now, as `within
// <seconds>` bounds a command: once left has passed, bash's whole group is killed, so a step-up that
// wait-pr's red scan starts dies with it. A left of 0 or less starts nothing and gives bridgeCutExit, as
// wait-pr skips its within once no time is left; one under bridgeFloor gets bridgeFloor, as within's
// floor gives. The call's own context (readCtx), once it ends, cuts the run sooner. It catches no
// signal: bash's group is out of reach of a TERM, HUP or INT to this process, so an entry that must
// kill it on them, as within's perl does, sets its own catch (stopContext, signalsReportCatch) as the
// call's ctx, as status does, and a catch here would cut that entry's own short.
func (c *call) bridgeFor(left time.Duration, stdout io.Writer, name string, args ...string) int {
	if left <= 0 {
		return bridgeCutExit
	}
	ctx, cancel := context.WithTimeout(c.readCtx(), max(left, bridgeFloor))
	defer cancel()
	return c.bridgeWithin(ctx, stdout, name, args...)
}

// bridgeWire gives cmd the frame's project as SWARM_PROJECT, then the call's bridgeEnv, less every name
// in the call's bridgeUnset, the call's stdin and stderr, and stdout. With the call's bridgeBashPath,
// bash's argv[0] is the path exec found it at on PATH.
func (c *call) bridgeWire(cmd *exec.Cmd, stdout io.Writer) {
	if c.bridgeBashPath {
		// exec looked bash up when it made cmd; with none found Path stays bash, and Start fails as before.
		cmd.Args[0] = cmd.Path
	}
	// Of two values for one name in Env, exec uses the last, so the frame's project wins over any
	// SWARM_PROJECT the binary was started with.
	env := append(append(os.Environ(), envSwarmProject+"="+c.frame.project), c.bridgeEnv...)
	cmd.Env = slices.DeleteFunc(env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(c.bridgeUnset, name)
	})
	cmd.Stdin, cmd.Stdout, cmd.Stderr = c.stdin, stdout, c.stderr
}

// bridgeVars is what one bridge run adds to the variables the bash it starts gets, and takes from them.
type bridgeVars struct {
	set   []string // NAME=value pairs, after every other variable, as the call's bridgeEnv
	unset []string // names dropped, as the call's bridgeUnset
}

// bridgeWith is c for runs with v's variables too, after the call's own: a copy, so c is unchanged.
func (c *call) bridgeWith(v bridgeVars) *call {
	w := *c
	w.bridgeEnv = append(slices.Clone(c.bridgeEnv), v.set...)
	w.bridgeUnset = append(slices.Clone(c.bridgeUnset), v.unset...)
	return &w
}

// bridgeLast runs run on a copy of c whose stderr also goes to a buffer, and gives run's exit code and
// the last line of that stderr that starts "swarm: ", less the prefix, as tell_queue_send reads its
// child's why (bin/lib/agents.sh); empty with none. run is a bridge form (swarm, bridgeFor) on the
// call it is given, so a bridged rule's die comes back for the caller to keep as its own die line
// (dieQuiet), since the nested swarm.sh keeps none for this run. stderr still passes through.
func (c *call) bridgeLast(run func(*call) int) (int, string) {
	tail := &bridgeTail{}
	w := *c
	w.stderr = io.MultiWriter(c.stderr, tail)
	code := run(&w)
	return code, tail.last()
}

// bridgeTail keeps what a bridged run wrote on stderr, or on both streams for bridgeChild. It is locked, as a run cut at its bound may
// still write through exec's copy after bridgeLast has returned.
type bridgeTail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *bridgeTail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	return len(p), nil
}

// bytes is a copy of what was kept.
func (t *bridgeTail) bytes() []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.buf)
}

// last is the last line kept that starts "swarm: ", less the prefix, or empty.
func (t *bridgeTail) last() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(string(t.buf), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if why, ok := strings.CutPrefix(lines[i], "swarm: "); ok {
			return why
		}
	}
	return ""
}

// bridgeDetach is how bridgeStart starts a run: where its stdout and stderr go, and whether it gets a
// session or a process group of its own.
type bridgeDetach struct {
	out     string // the file both streams go to, as `> out 2>&1`; empty is /dev/null
	replace bool   // out is emptied first, as > does; else it is appended to, as >> does
	session bool   // a session of its own (signals.go's signalsSessionAttr), as setsid starts one, and nohup's signals
	nohup   string // with session, the sh program bash runs through in place of bridgeNohup, as upgradeStartNohup
	dir     string // the folder the run starts in; empty is this process's
	// group is a process group of its own (signals.go's signalsGroupAttr), whose id is the run's pid, in
	// this process's session, as upgradeGuardStart starts upgrade's guard. A session makes one too, so
	// with session it adds nothing.
	group bool
	// exit keeps the run's exit code once it has ended, for bridgeExited, as upgrade's detach reads its
	// worker's (upgrade.go), where bash's wait gave it.
	exit bool
}

// bridgeExits is the exit code of each run bridgeStart started with exit, by pid, once it has ended.
var bridgeExits sync.Map

// bridgeExited gives the exit code of the run pid that bridgeStart started with exit, and whether it has
// ended. A run a signal ended, which has no code, gives 1, die()'s.
func bridgeExited(pid int) (int, bool) {
	v, ok := bridgeExits.Load(pid)
	if !ok {
		return 0, false
	}
	return v.(int), true
}

// bridgeNohup is the sh program a session start runs bash through: it ignores HUP, as nohup does, and INT
// and QUIT, as bash starts every & job, then execs the run in its own process, which keeps sh's pid. So
// the run holds the signals bash's `nohup ... &` gave it, set before bash starts, as only the dispositions
// a process starts with can be: Go cannot set a child's own, and an ignore in this process would undo its
// catch of them.
const bridgeNohup = `trap '' HUP INT QUIT; exec "$@"`

// bridgeStart starts `bash <home>/bin/swarm.sh <command> <args>` detached, as the checks a tell leaves
// start (tell.go's startCheck), and with d's file and session as main_red_fix's and review_restart's `nohup
// python3 ... os.setsid()` starts do (bin/lib/lifecycle.sh). It is wired as bridgeWire wires a run, with
// stdin on /dev/null, and not waited on. command is any swarm.sh command word, such as
// tell or review-agent; a run's own variables come through bridgeWith. The store opens
// d.out (iface.OutputStore) before the start, and the run holds that file itself, so its output still
// lands once this process has exited. It gives the run's pid, which with d.session is its session's
// and group's id too, or an error when the frame names no home, the file cannot be opened or bash
// cannot start, and then nothing runs. With d.group it is its group's id. A goroutine of its own
// waits for it, so it leaves no zombie, and with d.exit keeps its exit code (bridgeExited).
// With d.session the run starts with HUP, INT and QUIT ignored, as bash's `nohup ... &` started it
// (bridgeNohup), or with the signals d.nohup leaves it. Without d.session it holds the signals this process
// has.
// It starts in d.dir, or in this process's folder when d.dir is empty. The call's bridgeBashPath names bash
// by its path on PATH here too, as bridgeWire does.
func (c *call) bridgeStart(d bridgeDetach, command string, args ...string) (int, error) {
	if c.frame.home == "" {
		return 0, errors.New(command + ": the frame names no plugin root (SWARMDEV_HOME), so there is no swarm.sh to run")
	}
	script := filepath.Join(c.frame.home, "bin", "swarm.sh")
	cmd := exec.Command("bash", append([]string{script, command}, args...)...)
	form := ""
	switch {
	case d.session && d.nohup != "":
		form = d.nohup
	case d.session:
		form = bridgeNohup
	}
	if form != "" {
		bash := "bash"
		if p, err := exec.LookPath(bash); c.bridgeBashPath && err == nil {
			bash = p
		}
		cmd = exec.Command("sh", append([]string{"-c", form, "sh", bash, script, command}, args...)...) // no-timeout: a detached run, which nothing waits on
	}
	c.bridgeWire(cmd, nil)
	// nil is /dev/null to exec.
	cmd.Stdin, cmd.Stderr = nil, nil
	cmd.Dir = d.dir
	switch {
	case d.session:
		cmd.SysProcAttr = signalsSessionAttr()
	case d.group:
		cmd.SysProcAttr = signalsGroupAttr()
	}
	if d.out != "" {
		st, ok := c.store.(iface.OutputStore)
		if !ok {
			return 0, errors.New(command + ": the store cannot open " + d.out + " for the run's output (iface.OutputStore)")
		}
		f, err := st.OpenOutput(d.out, d.replace)
		if err != nil {
			return 0, errors.New(command + ": " + err.Error())
		}
		defer func() { _ = f.Close() }() // the run holds its own copy once it has started
		cmd.Stdout, cmd.Stderr = f, f
	}
	if err := cmd.Start(); err != nil {
		return 0, errors.New(command + ": bash " + script + ": " + err.Error())
	}
	go func() {
		_ = cmd.Wait()
		if d.exit {
			rc := cmd.ProcessState.ExitCode()
			if rc < 0 {
				rc = 1
			}
			bridgeExits.Store(cmd.Process.Pid, rc)
		}
	}()
	return cmd.Process.Pid, nil
}

// bridgeOrphanForm is the sh program bridgeOrphan runs bash through: it ignores HUP, INT and QUIT, as
// bridgeNohup does, starts the run in the background with both streams in the file its first argument
// names, prints the run's pid and exits. The run opens the file itself, so one that cannot be opened is
// said on sh's stderr by a run that has a pid and ends there, as bash's `> file 2>&1 &` ended.
const bridgeOrphanForm = `trap '' HUP INT QUIT; log=$1; shift; "$@" > "$log" 2>&1 & echo "$!"`

// bridgeOrphan starts `bash <home>/bin/swarm.sh <command> <args>` detached in folder dir, as
// close_when_idle's `nohup python3 ... os.setsid()` start did (bin/lib/lifecycle.sh): in a session apart
// from this process's, HUP, INT and QUIT ignored, stdin on /dev/null and log emptied and given both its
// streams. It gives the run's pid. The run is no child of this process, where bridgeStart's is: the sh
// that forks it exits at once, as the swarm.sh that ran close_when_idle did. So the TERM frameStop
// (signals.go) sends every process under an interrupted command never reaches it. The session's id is the
// sh's pid, not the run's. An error means nothing runs: the frame names no home, or sh could not start it.
func (c *call) bridgeOrphan(log, dir, command string, args ...string) (int, error) {
	if c.frame.home == "" {
		return 0, errors.New(command + ": the frame names no plugin root (SWARMDEV_HOME), so there is no swarm.sh to run")
	}
	script := filepath.Join(c.frame.home, "bin", "swarm.sh")
	cmd := exec.Command("sh", append([]string{"-c", bridgeOrphanForm, "sh", log, "bash", script, command}, args...)...) // no-timeout: sh forks the run and exits
	var pid bytes.Buffer
	c.bridgeWire(cmd, &pid)
	cmd.Stdin, cmd.Dir, cmd.SysProcAttr = nil, dir, signalsSessionAttr()
	if err := cmd.Run(); err != nil {
		return 0, errors.New(command + ": sh could not start " + script + ": " + err.Error())
	}
	return strconv.Atoi(strings.TrimSpace(pid.String()))
}

// bridgeExit is the exit code for bash's Run error err: 0, the nested call's own code, or for a bash
// that could not start or that a signal ended (it has no exit code), die()'s exit 1.
func (c *call) bridgeExit(err error, script, name string) int {
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exitErr) && exitErr.ExitCode() >= 0:
		return exitErr.ExitCode()
	}
	return c.die(1, name+": bash "+script+": "+err.Error())
}

// bridgeDetached runs this binary with args in a process group of its own (signals.go's
// signalsGroupAttr), so the kill of the caller's group at a report's deadline, within's
// (bin/lib/merge.sh), does not reach it: report_read.go's detached form runs this way. What it prints
// comes through pipes this process reads, never this process's own stdout and stderr: a caller that
// reads them to their end, such as bash's $( ), stops waiting once this process is killed, while the
// copy runs on. A nil stdout or stderr sends that output to /dev/null. It waits for the copy and
// returns its exit code, or bridgeCutExit once ctx ends first, leaving the copy to run on: what it
// prints after that goes to stdout and stderr still, so a caller cut there must not read them. args
// start with the entry's name; none fails with exitUsage. A copy that cannot start, or that a signal
// ends, fails as die() does, with exit 1. It lives here, as this is the one file of cmd/ that may
// start a program.
func (c *call) bridgeDetached(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return c.die(exitUsage, "bridgeDetached: no command to run")
	}
	// The file this binary runs from, never os.Args[0]: bin/swarm.sh's exec starts it with
	// argv[0] swarm.sh, which names no file here.
	self, err := os.Executable()
	if err != nil {
		return c.die(1, "bridgeDetached: the binary's own path: "+err.Error())
	}
	// No context of exec's: its cancel would kill the copy, which must outlive ctx.
	cmd := exec.Command(self, args...) // no-timeout: the binary itself, whose detached form bounds its own gh runs
	cmd.SysProcAttr = signalsGroupAttr()
	// Wrapped, so exec makes a pipe even for an *os.File: the copy must not hold the caller's own.
	if stdout != nil {
		cmd.Stdout = struct{ io.Writer }{stdout}
	}
	if stderr != nil {
		cmd.Stderr = struct{ io.Writer }{stderr}
	}
	if err := cmd.Start(); err != nil {
		return c.die(1, self+" "+args[0]+": "+err.Error())
	}
	// Buffered, so the goroutine ends once Wait does even when nothing waits for it.
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	select {
	case err = <-waited:
	case <-ctx.Done():
		return bridgeCutExit
	}
	var exitErr *exec.ExitError
	if err == nil {
		return 0
	}
	if errors.As(err, &exitErr) && exitErr.ExitCode() >= 0 {
		return exitErr.ExitCode()
	}
	return c.die(1, self+" "+args[0]+": "+err.Error())
}

// bridgeKid is a child run bridgeChild started.
type bridgeKid struct {
	done chan struct{} // closed once the run has ended, been waited for and its file written
	code int           // its exit code, once done is closed
}

// alive reports whether the run still goes, as tell_queue_send's kill -0 polls its child.
func (k *bridgeKid) alive() bool {
	select {
	case <-k.done:
		return false
	default:
		return true
	}
}

// wait waits for the run to end and gives its exit code: its own, or 1 for a run a signal ended (it
// has no exit code).
func (k *bridgeKid) wait() int {
	<-k.done
	return k.code
}

// bridgeChild starts `bash <home>/bin/swarm.sh <command> <args>` as tell_queue_send starts its tell
// (bin/lib/agents.sh): wired as bridgeWire wires a run, with v's variables too and stdin on /dev/null.
// Its stdout and stderr go, in the order it wrote them, to the file out, which the store writes whole
// (as mktemp's, private) once the run has ended and before wait returns: wiring opens no file of its
// own. A program the run left behind holding its output is given bridgeGrace past the run's end, as
// bash's wait waits for the child alone. The caller polls the run (alive) and waits on it (wait). It
// fails when the frame names no home or bash cannot start.
func (c *call) bridgeChild(v bridgeVars, out, command string, args ...string) (*bridgeKid, error) {
	if c.frame.home == "" {
		return nil, errors.New(command + ": the frame names no plugin root (SWARMDEV_HOME), so there is no swarm.sh to run")
	}
	script := filepath.Join(c.frame.home, "bin", "swarm.sh")
	cmd := exec.Command("bash", append([]string{script, command}, args...)...)
	both := &bridgeTail{}
	c.bridgeWith(v).bridgeWire(cmd, both)
	// One writer for both, so exec copies them through one pipe, in order.
	cmd.Stdin, cmd.Stderr, cmd.WaitDelay = nil, both, bridgeGrace
	if err := cmd.Start(); err != nil {
		return nil, errors.New(command + ": bash " + script + ": " + err.Error())
	}
	k := &bridgeKid{done: make(chan struct{})}
	go func() {
		defer close(k.done)
		// Wait's error is not the run's exit: past bridgeGrace it is ErrWaitDelay, even for a run that
		// exited 0. The run's own state is, once the process was waited for.
		_ = cmd.Wait()
		k.code = 1
		if ps := cmd.ProcessState; ps != nil && ps.ExitCode() >= 0 {
			k.code = ps.ExitCode()
		}
		// As tell_queue_send reads its child's file with 2>/dev/null, a file the store cannot write
		// loses the output, not the run.
		_ = c.store.WritePrivate(out, both.bytes())
	}()
	return k, nil
}
