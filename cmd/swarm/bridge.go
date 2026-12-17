package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// The bridge hands a form of a ported command that is still bash back to bin/swarm.sh. When a
// command's first port leaves one of its forms in bash, that form moves to a dispatch arm named
// _<name>, and the Go runs it as
//
//	bash <SWARMDEV_HOME>/bin/swarm.sh _<name> <args>
//
// with SWARM_PROJECT set to the frame's project, so the nested swarm.sh resolves this project from any
// cwd. Every other variable passes as the binary got it. SWARM_GH_VIA is among them: bin/swarm.sh
// exports it before it runs the binary, so the nested call logs its gh calls under the same via and
// knows it is nested. stdin, stdout and stderr are the call's own, and the exit code is the nested
// call's.
//
// A Go entry that drives a public command still in bash, as optimise --file drives board-pr, runs it
// the same way through swarm, with that command's own name and its stdout where the entry asks.
//
// This is the one file of cmd/ that may import os/exec (internal/layers' bridgeFile). It goes when
// the last bash form does.

// envSwarmProject names the project for the nested swarm.sh, as bin/swarm.sh's find_project reads it.
const envSwarmProject = "SWARM_PROJECT"

// bridge runs the bash form _<name> with args and returns its exit code. A frame with no home fails
// with exitUsage, since the script would be a path relative to the cwd. A bash that cannot start, or a
// run a signal ends (it has no exit code), fails as die() does, with exit 1.
func (c *call) bridge(name string, args ...string) int {
	return c.swarm(c.stdout, "_"+name, args...)
}

// swarm runs bin/swarm.sh's command name with args, its stdout to stdout, and returns its exit code, as
// bridge does for a _ form. A call with a context of its own (status's signal catch) runs it through
// bridgeWithin under that context, so the context's end kills bash and all it started.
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
// its output open.
const bridgeGrace = time.Second

// bridgePoll is how often bridgeWithin, once it has sent the group TERM, looks whether it has emptied.
const bridgePoll = 10 * time.Millisecond

// bridgeWithin runs swarm.sh's command name as swarm does, for an entry that must not wait past a
// deadline, as _lead-stop's Stop hook must not. It is bound by ctx as within bounds a command
// (bin/lib/merge.sh): bash starts in a process group of its own (signals.go's signalsGroupAttr), and
// once ctx ends the whole group gets SIGTERM (signalsTermGroup), then, once it is empty or bridgeGrace
// has passed, SIGKILL (signalsKillGroup), so nothing bash started runs on past the deadline, even when
// bash itself has exited and a child of its still holds its output. The TERM comes first for within:
// its perl traps it and kills the read it started in a group of its own, which a SIGKILL of bash's
// group would leave running. Until then it waits as swarm does. A ctx already done starts nothing. A
// run ctx cut, or never started, gives bridgeCutExit and prints nothing; one that ended first gives what
// swarm would. Any other program that leaves the group (setsid) is out of its reach, as it is out of
// within's.
func (c *call) bridgeWithin(ctx context.Context, stdout io.Writer, name string, args ...string) int {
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
	cmd.SysProcAttr = signalsGroupAttr()
	if err := cmd.Start(); err != nil {
		return c.bridgeExit(err, script, name)
	}
	// Buffered, so the goroutine ends once Wait does even when nothing waits for it.
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	select {
	case err := <-waited:
		return c.bridgeExit(err, script, name)
	case <-ctx.Done():
	}
	// The group's id is bash's pid. Wait has not returned, so a child of bash still holds the group.
	pgid := cmd.Process.Pid
	grace, stop := context.WithTimeout(context.Background(), bridgeGrace)
	defer stop()
	_ = signalsTermGroup(pgid)
	for !signalsGroupGone(pgid) && grace.Err() == nil {
		clock.Sleep(bridgePoll)
	}
	_ = signalsKillGroup(pgid)
	select {
	case err := <-waited:
		// The group was killed at the deadline, so the error says no more than that.
		_ = err
	case <-grace.Done():
	}
	return bridgeCutExit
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

// bridgeWire gives cmd the frame's project as SWARM_PROJECT, then the call's bridgeEnv, the call's
// stdin and stderr, and stdout.
func (c *call) bridgeWire(cmd *exec.Cmd, stdout io.Writer) {
	// Of two values for one name in Env, exec uses the last, so the frame's project wins over any
	// SWARM_PROJECT the binary was started with.
	cmd.Env = append(append(os.Environ(), envSwarmProject+"="+c.frame.project), c.bridgeEnv...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = c.stdin, stdout, c.stderr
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
// start a program; when the last bash form goes, it needs a file with that leave.
func (c *call) bridgeDetached(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return c.die(exitUsage, "bridgeDetached: no command to run")
	}
	// The file this binary runs from, never os.Args[0]: binary_exec (bin/lib/binary.sh) starts it with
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
