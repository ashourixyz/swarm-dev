package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
)

// This file catches TERM, HUP and INT while ci_gate's queued waits, and ignores them while its stop
// runs, as the Python ci_gate's on_signal and stop_pr do. _board-lock's take and release run under
// the same ignore (board_lock.go), so a signal never leaves a lock half taken. It is the one file outside the four adapters
// that may import os/signal and syscall (internal/layers' signalsFile), so internal/merge takes both
// helpers as functions in its Deps. SIGQUIT is left as Go has it: it ends the run with a goroutine dump.
//
// It also holds the two halves of the bridge's bounded form (bridge.go's bridgeWithin): the attribute
// that starts bash in a process group of its own, and the kill of that whole group. bridge.go assigns
// the one and calls the other, so it imports no syscall.
//
// And it holds signalsIgnorePipe, which next runs before it prints, as next_report's trap '' PIPE
// did: a reader that stops after the step's first line leaves next exiting 0.
//
// And signalsStopNumbers, the numbers of the signals _kill-check (kill_check.go) refuses a kill to send.

// stopSignal is one of the Python ci_gate's SIGNALS, with the name its Stopped carries: Python's
// signal.Signals(sig).name. Go's own String for a signal says what it does ("terminated").
type stopSignal struct {
	sig  syscall.Signal
	name string
}

// stops are the Python ci_gate's SIGNALS.
var stops = []stopSignal{{syscall.SIGTERM, "SIGTERM"}, {syscall.SIGHUP, "SIGHUP"}, {syscall.SIGINT, "SIGINT"}}

// stopSignals is stops' signals, as signal.Notify and signal.Ignore take them.
func stopSignals() []os.Signal {
	sigs := make([]os.Signal, 0, len(stops))
	for _, s := range stops {
		sigs = append(sigs, s.sig)
	}
	return sigs
}

// stopName is the name of s, one of stops, or Go's String for it when it is not one.
func stopName(s os.Signal) string {
	for _, st := range stops {
		if st.sig == s {
			return st.name
		}
	}
	return s.String()
}

// stopContext returns a context that the first TERM, HUP or INT cancels, with an error whose text is
// the signal's name as its cause, and a release that stops catching them. From that first signal on,
// the three are ignored until the process exits, release or not, as on_signal ignores them before it
// raises Stopped: the stop it starts runs once, and to the end. A release before any signal stops
// catching them, so a signal after it does what it did before: at Go's default, it ends the process.
func stopContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, stopSignals()...)
	go func() {
		select {
		case s := <-caught:
			// Before the cancel, as on_signal does: the stop the cancel starts never runs with them caught.
			signal.Ignore(stopSignals()...)
			cancel(errors.New(stopName(s)))
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		cancel(nil)
		signal.Stop(caught)
	}
}

// ignoreStops runs f with TERM, HUP and INT ignored. They stay ignored after f returns, until the
// process exits, as stop_pr never undoes its SIG_IGN, so a late signal cannot end the run before it
// prints what the stop did. A program f starts inherits the ignore, as a gh call under stop_pr does.
func ignoreStops(f func()) {
	signal.Ignore(stopSignals()...)
	f()
}

// holdStops runs f with TERM, HUP and INT held, and gives the first that came while it ran, or nil:
// each is caught, not acted on, so unblock's state write is never cut half way, and once f returns
// they are handled as before, at Go's default. The caller then stops on the one it was given, as
// bash's walk ran its TERM trap once _state-set returned. A signal the process started with ignored
// is left ignored, and never held.
func holdStops(f func()) os.Signal {
	var sigs []os.Signal
	for _, s := range stopSignals() {
		if !signal.Ignored(s) {
			sigs = append(sigs, s)
		}
	}
	caught := make(chan os.Signal, len(sigs))
	if len(sigs) > 0 { // Notify with no signals would catch every one
		signal.Notify(caught, sigs...)
	}
	f()
	signal.Stop(caught)
	select {
	case s := <-caught:
		return s
	default:
		return nil
	}
}

// signalsGroupAttr is the start attribute that puts a program in a new process group, whose id is
// the program's pid, as within's setpgrp does (bin/lib/merge.sh).
func signalsGroupAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

// signalsKillGroup sends SIGKILL to every process in the group pgid leads, as within's kill -KILL
// of the negative pid does. A group with no process left gives ESRCH, which it returns as
// os.ErrProcessDone, as exec's Cancel takes a kill of a program that has already exited.
func signalsKillGroup(pgid int) error {
	err := syscall.Kill(-pgid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

// signalsIgnorePipe ignores SIGPIPE for the rest of the run, so a write to a stdout whose reader has
// gone fails with an error the writer drops, where Go would end the program with the signal.
func signalsIgnorePipe() {
	signal.Ignore(syscall.SIGPIPE)
}

// signalsStopNumbers are the numbers of the signals whose default action stops a process (STOP, TSTP,
// TTIN and TTOU) on the system the binary is built for. They differ by system, 17 being STOP on macOS
// and CHLD on Linux, so they come from syscall and not from a table.
var signalsStopNumbers = []int{int(syscall.SIGSTOP), int(syscall.SIGTSTP), int(syscall.SIGTTIN), int(syscall.SIGTTOU)}
