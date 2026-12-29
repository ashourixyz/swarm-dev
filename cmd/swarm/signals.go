package main

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/codexreview"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadwait"
)

// This file catches TERM, HUP and INT while ci_gate's queued waits, and ignores them while its stop
// runs, as the Python ci_gate's on_signal and stop_pr do. _board-lock's take and release run under
// the same ignore (board_lock.go), so a signal never leaves a lock half taken. It is the one file outside the four adapters
// that may import os/signal and syscall (internal/layers' signalsFile), so internal/merge takes both
// helpers as functions in its Deps. SIGQUIT is left as Go has it: it ends the run with a goroutine dump.
//
// It also holds the parts of the bridge's bounded form (bridge.go's bridgeWithin): the attribute that
// starts bash in a process group of its own, the TERM and the kill of that whole group, and the check
// that it has emptied. bridge.go assigns the one and calls the others, so it imports no syscall.
//
// And upgrade's group end and guard: signalsEndGroup, the TERM, the read and the KILL bridgeWithin
// and upgrade's rounds end a group with; signalsJoinGroupAttr, which puts a call in the group the
// guard leads; and signalsTermExit, the guard's TERM (upgrade_guard.go).
//
// And it holds signalsIgnorePipe, which next runs before it prints, as next_report's trap '' PIPE
// did: a reader that stops after the step's first line leaves next exiting 0. status runs it too, so
// its report still removes its files. The pull of the main checkout (pull_board.go) runs it too, so it
// puts every file back though the bash that reads its stderr has gone.
//
// And signalsJobQuit, which _clean-env (clean_env.go) runs, so the herdr it starts in a background job
// holds SIGINT and SIGQUIT ignored, as an `&` job of bash's does.
// _next-pane (next_pane.go) runs it too, for the herdr next_pane starts, and the lead's workspace label
// (lead_rename.go) for its own.
//
// And signalsStopNumbers, the numbers of the signals _kill-check (kill_check.go) refuses a kill to send.
//
// And signalsReportCatch, a report entry's catch of TERM, HUP and INT, which ends the report as bash's
// report_cleanup EXIT trap ended status on them. The status entry (status_cmd.go) runs it.
//
// And signalsWaitCatch, the same catch for the wait entry (wait.go), which leaves a signal the process
// started with ignored ignored: a TERM, HUP or INT kills the herdr wait in flight, as wait_stoppable's
// traps killed it, drops the wait --stall's claim and exits 128+N. The lead's workspace label
// (lead_rename.go) runs it too, for the herdr calls bash's within killed, and so do next's live
// reads (next_board.go).
//
// And signalsKeptStopContext, under which reconcile (reconcile.go) holds its lock, so a signal kills its read
// in flight and the lock is freed, and codex-review (codex_review.go) stops codex or its fallback.
//
// And signalsAlarmExit, which the watch entry (watch.go) runs, so a SIGALRM ends it as it ended bash.
//
// And signalsMergeCatch, merge's catch (merge.go), which frees its lock on TERM, HUP and INT, as
// merge's EXIT traps freed it, and lets the merge queue's wait stop the PR first.
//
// And leadSignals, wait --lead's catch of USR1, TERM, INT and HUP for its loop (internal/leadwait), and
// leadQuiet, which ignores all four once the run has said why it ends. And signalsSessionAttr, the
// attribute bridge.go's detached starts (bridgeStart, bridgeOrphan) assign to start a run in a session
// apart from this process's.
//
// And upgradeSignals, upgrade's catch of TERM, INT and HUP, which sends every one on a channel, and
// workerStartSignals, under which upgrade_start.go starts the detached worker with INT at its default.
//
// And frameStop, the stop of every logged command, under which main.go's mainLogged runs its entry: it
// ends the run and what it started, or leaves the run to the entry's own stop.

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
	return signalsStopOn(parent, stopSignals())
}

// signalsKeptStopContext is stopContext, but a signal the process started with ignored, as bash starts
// each `&` job with INT, is left ignored and never caught, so a program the entry starts inherits the
// ignore, as under bash. reconcile (reconcile.go) holds its lock under it, and codex-review (codex_review.go)
// runs under it, so a stop stops codex's tree or the fallback before it exits.
func signalsKeptStopContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signalsStopOn(parent, signalsNotIgnored())
}

// signalsNotIgnored is stops' signals less those the process has ignored.
func signalsNotIgnored() []os.Signal {
	return slices.DeleteFunc(stopSignals(), signal.Ignored)
}

// signalsStopOn is stopContext for sigs; with none, only the release ends its context.
func signalsStopOn(parent context.Context, sigs []os.Signal) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	caught := make(chan os.Signal, 1)
	if len(sigs) > 0 { // Notify with no signals would catch every one
		frameStopCatch(caught, sigs, ctx.Done())
	}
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
		frameStopUncatch(caught)
	}
}

// ignoreStops runs f with TERM, HUP and INT ignored. They stay ignored after f returns, until the
// process exits, as stop_pr never undoes its SIG_IGN, so a late signal cannot end the run before it
// prints what the stop did. A program f starts inherits the ignore, as a gh call under stop_pr does.
// Under a frameStop that has handed on no signal yet they stay caught: an ignore would drop one that comes
// while reset waits for a story's lock, say, and log the run as ok. frameStop acts on it once f returns, and
// a program f starts in this process's group still gets a terminal's Ctrl-C itself.
func ignoreStops(f func()) {
	frameStopHolds.RLock()
	defer frameStopHolds.RUnlock()
	if !frameStopFirst() {
		signal.Ignore(stopSignals()...)
	}
	f()
}

// holdStops runs f with TERM, HUP and INT held, and gives the first that came while it ran, or nil:
// each is caught, not acted on, so unblock's state write is never cut half way, and once f returns
// they are handled as before, at Go's default. The caller then stops on the one it was given, as
// bash's walk ran its TERM trap once _state-set returned. A signal the process started with ignored
// is left ignored, and never held. Under frameStop, which catches them too, it acts on one only once f returns.
func holdStops(f func()) os.Signal {
	frameStopHolds.RLock()
	defer frameStopHolds.RUnlock()
	sigs := signalsNotIgnored()
	caught := make(chan os.Signal, len(sigs))
	if len(sigs) > 0 { // Notify with no signals would catch every one
		signal.Notify(caught, sigs...)
	}
	f()
	signal.Stop(caught)
	select {
	case s := <-caught:
		frameStopSaid() // the caller may exit on it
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

// signalsTermGroup sends SIGTERM to every process in the group pgid leads, so a process that traps it,
// as within's perl does, ends what it started before it exits. A group with no process left gives
// ESRCH, which it returns as os.ErrProcessDone.
func signalsTermGroup(pgid int) error {
	err := syscall.Kill(-pgid, syscall.SIGTERM)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

// signalsGroupGone reports whether no process is left in the group pgid leads: a signal 0 to it finds
// none (ESRCH). Any other answer, such as a member another user owns, counts as not gone.
func signalsGroupGone(pgid int) bool {
	return errors.Is(syscall.Kill(-pgid, 0), syscall.ESRCH)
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

// signalsJoinGroupAttr is the start attribute that puts a program in the process group pgid, as
// upgrade_guard's setpgrp joined the group of upgrade's rounds (bin/lib/lifecycle.sh): each call of the
// rounds joins the group its guard leads (upgrade_guard.go), so the guard's KILL of that group ends it.
// The start fails when no process of this session is left in the group.
func signalsJoinGroupAttr(pgid int) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pgid: pgid}
}

// signalsEndGroup ends the process group pgid leads, as upgrade_end_group does (bin/lib/lifecycle.sh):
// it sends the group SIGTERM (signalsTermGroup) and reads every poll until it is empty
// (signalsGroupGone) or grace has passed, then sends SIGKILL (signalsKillGroup) to what is left, a call
// that does not end on a TERM, and reads again for up to grace. A member this process started stays in
// the group until it is waited for, so the caller waits for its own child alongside. bridgeWithin ends
// bash's group with it; upgrade's rounds are to end theirs with it, grace UPGRADE_KILL_SECONDS.
func signalsEndGroup(pgid int, grace, poll time.Duration) {
	_ = signalsTermGroup(pgid)
	signalsGroupWait(pgid, grace, poll)
	_ = signalsKillGroup(pgid)
	signalsGroupWait(pgid, grace, poll)
}

// signalsGroupWait reads every poll whether the group pgid leads is empty, and returns once it is or
// grace has passed.
func signalsGroupWait(pgid int, grace, poll time.Duration) {
	until, stop := context.WithTimeout(context.Background(), grace)
	defer stop()
	for !signalsGroupGone(pgid) && until.Err() == nil {
		clock.Sleep(poll)
	}
}

// signalsTermExit has a TERM end the process at once with exit 0, as upgrade_guard's perl ended on
// `$SIG{TERM} = sub { exit 0 }`: upgrade's stop TERMs its guard (upgrade_guard.go), which then kills
// nothing.
func signalsTermExit(exit func(int)) {
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, syscall.SIGTERM)
	go func() {
		<-caught
		exit(0)
	}()
}

// signalsSessionAttr is the start attribute that puts a program in a new session, and so a new process
// group, both with the program's pid as their id, as main_red_fix's and review_restart's os.setsid()
// start did (bin/lib/lifecycle.sh): a run started so outlives the pane and the group of the wait --lead
// that started it. bridgeOrphan starts the sh that forks the close waiter so, as close_when_idle did.
func signalsSessionAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

// leadCaught is the four signals wait --lead traps (lead_signal, bin/lib/lifecycle.sh), each as
// internal/leadwait names it.
var leadCaught = map[os.Signal]leadwait.Signal{
	syscall.SIGUSR1: leadwait.SigUSR1, syscall.SIGTERM: leadwait.SigTERM,
	syscall.SIGINT: leadwait.SigINT, syscall.SIGHUP: leadwait.SigHUP,
}

// leadSignals catches USR1, TERM, INT and HUP for wait --lead, which calls it before any argument
// check, as wait_lead sets its traps, and sends each, as internal/leadwait names it, on the channel it
// returns, which the loop reads. It prints nothing and picks no exit: the loop maps each signal to its
// line and code. An INT or HUP the process started with ignored is left ignored and never sent, as
// bash cannot trap a signal ignored at its start, so a run under nohup lives through a HUP. Go reads
// that only for INT and HUP: a USR1 or TERM ignored at the start is caught still. Each signal the loop
// has not read yet waits on the channel, two of one kind too; the loop keeps the first.
func leadSignals() <-chan leadwait.Signal {
	sigs := slices.DeleteFunc(slices.Collect(maps.Keys(leadCaught)), signal.Ignored)
	out := make(chan leadwait.Signal, len(leadCaught))
	if len(sigs) == 0 { // Notify with no signals would catch every one
		return out
	}
	caught := make(chan os.Signal, len(leadCaught))
	signal.Notify(caught, sigs...)
	go func() {
		for s := range caught {
			out <- leadCaught[s]
		}
	}()
	return out
}

// leadQuiet ignores USR1, TERM, INT and HUP until the process exits, as lead_exit's empty trap does,
// for a run that has said why it ends and for its exit path: a signal then would add a second line. A
// program the run starts after it inherits the ignore. One already on leadSignals' channel stays there.
func leadQuiet() {
	signal.Ignore(slices.Collect(maps.Keys(leadCaught))...)
}

// upgradeSignalsQueue is how many stops wait on upgradeSignals' channel for a reader that has not read
// them: the run acts on two at most, as the first stops it and a second cuts its unwind short. Notify
// drops one that finds the channel full.
const upgradeSignalsQueue = 2

// upgradeSignals catches TERM, INT and HUP for upgrade's run and sends every one on the channel it
// returns, a second as the first, as bash's TERM INT trap ran on each (bin/lib/lifecycle.sh's
// upgrade_agents, whose upgrade_stopped takes a second as the end of its unwind's wait). It never
// ignores one, as stopContext does after the first. One the process started with ignored (INT or HUP,
// as Go reads it for those alone) is left ignored and never sent, as bash cannot trap a signal ignored
// at its start: a worker started under nohup lives through a HUP. The stop it returns ends the catch,
// and those not ignored are then at Go's default again.
func upgradeSignals() (<-chan os.Signal, func()) {
	sigs := signalsNotIgnored()
	caught := make(chan os.Signal, upgradeSignalsQueue)
	if len(sigs) == 0 { // Notify with no signals would catch every one
		return caught, func() {}
	}
	frameStopOwnTree()
	frameStopCatch(caught, sigs, nil)
	return caught, func() { signal.Stop(caught) }
}

// workerStartSignals runs f, which starts upgrade's detached worker (upgrade_start.go), so the worker
// starts with INT at its default, as upgrade_detach's python3 start put it back (bin/lib/lifecycle.sh):
// a background job ignores INT, and an exec keeps an ignore, while it resets a signal this process
// catches. So when INT is ignored here, it is caught while f runs, and one that comes then is dropped,
// as the ignore would; then it is ignored again. When it is not ignored, it is at Go's default or a
// caller catches it, and f runs as it is. HUP and QUIT are the start's sh form's to ignore
// (upgradeStartNohup): an ignore here would undo a caller's catch of HUP, which Go has no way to put back.
func workerStartSignals(f func()) {
	if !signal.Ignored(syscall.SIGINT) {
		f()
		return
	}
	// Ignored means no channel catches INT, as any Notify of it ends the ignore: the Ignore below puts
	// back all there was, and ends this catch.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGINT)
	defer signal.Ignore(syscall.SIGINT)
	f()
}

// signalsIgnorePipe ignores SIGPIPE for the rest of the run, so a write to a stdout whose reader has
// gone fails with an error the writer drops, where Go would end the program with the signal.
func signalsIgnorePipe() {
	signal.Ignore(syscall.SIGPIPE)
}

// signalsJobQuit ignores SIGQUIT for the rest of the run when the run started with SIGINT ignored, as
// bash and sh start each `&` job with both ignored. Go keeps an inherited ignore of SIGINT, but puts
// its own SIGQUIT handler in place whatever it inherited, so a program the run starts would get
// SIGQUIT back at its default: herdr, started by _clean-env inside a background job, then holds both
// ignored, as it did when bash's clean_env started it. ponytail: SIGINT stands in for SIGQUIT, which
// Go gives no way to read once its handler is in; a caller whose trap ignores SIGINT alone gets
// SIGQUIT ignored too, and none of clean_env's callers does.
// _next-pane runs it too, so its herdr holds both as bash's next_pane left them; none of next_pane's
// callers ignores SIGINT alone either.
// _read-state, _free-agent-name and _retire-agent run it too (free_name.go), for the same reason.
// The lead's workspace label runs it too (lead_rename.go), for the same reason, before the command's entry.
// _require-herdr-version runs it too (startcheck.go), for the same reason.
// agent and _start-agent run it too (agent.go, as start.Deps' Quiet), for the same reason: codex-review's fallback
// starts its agent with SIGINT ignored, as codex_fallback's background job did. They run it once the start's Claude Code check has run, as
// _require-claude ran none.
// review-agent runs it at its start (review_agent.go), for the same reason: wait --lead restarts a
// review agent's start from a background job, and every program bash's review-agent ran held both.
func signalsJobQuit() {
	if signal.Ignored(syscall.SIGINT) {
		signal.Ignore(syscall.SIGQUIT)
	}
}

// signalsStopNumbers are the numbers of the signals whose default action stops a process (STOP, TSTP,
// TTIN and TTOU) on the system the binary is built for. They differ by system, 17 being STOP on macOS
// and CHLD on Linux, so they come from syscall and not from a table.
var signalsStopNumbers = []int{int(syscall.SIGSTOP), int(syscall.SIGTSTP), int(syscall.SIGTTIN), int(syscall.SIGTTOU)}

// signalsExitBase is what a shell adds to a signal's number for the exit code of a process the signal
// ended, as bash's report exits on TERM (143), HUP (129) and INT (130).
const signalsExitBase = 128

// signalsReportUnwind bounds how long the report's catch waits for the entry to return once it has
// cancelled the reads. A read the cancel kills ends in milliseconds, so this is ample on a loaded
// machine, and it still ends the run soon after the signal when a read ignores the cancel.
const signalsReportUnwind = 3 * time.Second

// signalsReportCatch catches TERM, HUP and INT for a report entry, which calls it at its start and
// runs its reads under the context it returns. The first of the three cancels that context, with the
// signal's name as its cause, so exec.CommandContext kills each read in flight. The catch then waits
// until the entry returns (its stop) or signalsReportUnwind passes, runs cleanup once, and calls exit
// with 128+N. It waits because exec kills a read from a goroutine of its own, so an exit at the
// cancel would often leave the read running. Until then the entry's flow goes on, and each read it
// starts fails at once. Signals after the first are caught and dropped, so none cuts the cleanup short.
//
// The stop it returns, which the entry defers, ends the catch. With no signal caught, a signal after
// the stop is not caught: at Go's default it ends the process, and it runs no cleanup. A signal that
// came just before the stop is still handled while it is caught, and one that came as the stop
// stopped catching is sent again, so none is lost. After a signal, the stop returns only once exit
// has returned, which only a test's exit does. With no signal, the entry runs its own cleanup on its
// way out: the catch runs cleanup only on a signal.
func signalsReportCatch(parent context.Context, cleanup func(), exit func(int)) (context.Context, func()) {
	return signalsCatchOn(parent, stopSignals(), cleanup, exit)
}

// signalsWaitCatch is signalsReportCatch for the wait entry (wait.go), over the three signals the
// process did not start with ignored: one a background job started with ignored stays ignored, as
// bash's wait could not trap it, and every program the wait starts inherits that. The lead's
// workspace label (lead_rename.go), before every command that logs no line but status, and next's stop
// read (next.go) run it too.
func signalsWaitCatch(parent context.Context, cleanup func(), exit func(int)) (context.Context, func()) {
	return signalsCatchOn(parent, signalsNotIgnored(), cleanup, exit)
}

// signalsCatchOn is signalsReportCatch's catch of sigs; with none, only its stop ends its context.
func signalsCatchOn(parent context.Context, sigs []os.Signal, cleanup func(), exit func(int)) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(parent)
	if len(sigs) == 0 { // Notify with no signals would catch every one
		return ctx, func() { cancel(nil) }
	}
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, sigs...)
	returned := make(chan struct{}) // closed by the stop: the entry has returned
	ended := make(chan struct{})    // closed once the catch is over, with or without a signal
	go func() {
		defer close(ended)
		var s os.Signal
		select {
		case s = <-caught:
		case <-returned:
			// A signal that came before the stop is still the report's, handled while it is caught.
			select {
			case s = <-caught:
			default:
				signal.Stop(caught)
				// One that came while Stop ran is sent again, to do what a signal after the stop does.
				select {
				case late := <-caught:
					_ = syscall.Kill(os.Getpid(), late.(syscall.Signal))
				default:
				}
				return
			}
		}
		cancel(errors.New(stopName(s)))
		unwind, done := context.WithTimeout(context.Background(), signalsReportUnwind)
		defer done()
		select {
		case <-returned:
		case <-unwind.Done():
		}
		cleanup()
		exit(signalsExitBase + int(s.(syscall.Signal)))
	}()
	return ctx, func() {
		close(returned)
		<-ended
		cancel(nil)
	}
}

// signalsKeepBackground ignores SIGQUIT again when the process started with SIGINT ignored, as bash and
// sh start each `&` job with both ignored and Go takes SIGQUIT back for its goroutine dump. A program
// the entry then starts begins with both ignored, as it did when the bash the entry replaces started
// it from a background job (a resume tell, say), so tests/diff_run.sh still places its calls in that
// job's step. The prompt entries (prompt_reads.go) run it before they start herdr, and tell, _tell,
// _tell-queue-check, _note-wake, _conductor-note and _story-note (tell.go, tell_check.go, note_wake.go,
// conductor_note.go, story_note.go) as they start, so the queue check and later wake a tell starts
// detached begin with both ignored, as bash's & started them.
func signalsKeepBackground() {
	if signal.Ignored(syscall.SIGINT) {
		signal.Ignore(syscall.SIGQUIT)
	}
}

// signalsAlarmExit has a SIGALRM end the process at once with exit, 128+14, as the system's default
// action ended bash's watch: Go's runtime catches a SIGALRM and does nothing, so a caller that bounds
// a watch with an alarm (perl's alarm, then exec, as the tests do) would wait on it for ever.
func signalsAlarmExit(exit func(int)) {
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, syscall.SIGALRM)
	go func() {
		<-caught
		exit(signalsExitBase + int(syscall.SIGALRM))
	}()
}

// signalsMerge is merge's catch, as signalsMergeCatch returns it: Hold marks the merge queue's enqueue
// and wait, and Quiet says a signal came outside them.
type signalsMerge struct {
	mu          sync.Mutex
	held, quiet bool
}

// Hold marks (on) or ends (off) the part of merge a signal does not end at once: the merge queue's
// enqueue and wait, which stop the PR on the signal, as queue_merge's traps did.
func (m *signalsMerge) Hold(on bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.held = on
}

// Quiet says a signal came outside a hold: the run then records and prints nothing more, as bash
// died saying nothing.
func (m *signalsMerge) Quiet() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.quiet
}

// signalsMergeCatch catches TERM, HUP and INT for merge, which calls it at its start and runs every
// step under the context it returns. The first of the three cancels that context, with the signal's
// name as its cause, so each read in flight is killed. Inside a hold, the merge queue stops the PR as
// the cancel asks, and merge records the refusal, frees its lock and returns on its own path, as bash's
// traps let queue_merge do. Outside one, merge goes quiet (Quiet), and the catch waits until the entry
// returns or signalsReportUnwind passes, runs cleanup once (the lock freed, as merge's EXIT trap freed
// it) and calls exit with 128+N. Signals after the first are caught and dropped. The stop it returns,
// which the entry defers, ends the catch; with no signal, the entry frees the lock on its own way out.
func signalsMergeCatch(parent context.Context, cleanup func(), exit func(int)) (context.Context, *signalsMerge, func()) {
	ctx, cancel := context.WithCancelCause(parent)
	m := &signalsMerge{}
	caught := make(chan os.Signal, 1)
	frameStopCatch(caught, stopSignals(), ctx.Done())
	returned := make(chan struct{}) // closed by the stop: the entry has returned
	ended := make(chan struct{})    // closed once the catch is over
	go func() {
		defer close(ended)
		var s os.Signal
		select {
		case s = <-caught:
		case <-returned:
			signal.Stop(caught)
			return
		}
		m.mu.Lock()
		held := m.held
		m.quiet = !held
		m.mu.Unlock()
		cancel(errors.New(stopName(s)))
		if held {
			<-returned
			return
		}
		unwind, done := context.WithTimeout(context.Background(), signalsReportUnwind)
		defer done()
		select {
		case <-returned:
		case <-unwind.Done():
		}
		cleanup()
		exit(signalsExitBase + int(s.(syscall.Signal)))
	}()
	return ctx, m, func() {
		close(returned)
		<-ended
		cancel(nil)
	}
}

// frameStopPsBound is how long frameStop's read of the process table may take before ps is killed. A
// read cut short names no process, so the run ends alone.
const frameStopPsBound = 5 * time.Second

// frameStopPoll is how often frameStop looks whether the last hold has ended.
const frameStopPoll = 10 * time.Millisecond

// frameStopRaise is how long frameStop gives the signal it sends itself to end the process before it
// exits with 128+N.
const frameStopRaise = time.Second

// frameStopColumns is the table read's columns, as codexreview.Tree reads them.
const frameStopColumns = "pid=,ppid="

// frameStopOwn is where frameStop sends each signal it catches: on is set while it runs, and to is
// each stop the entry has armed (frameStopCatch) and not let go of (frameStopUncatch). merge's
// and upgrade's stay to the end, as those entries end with them. tree is set once frameStop has no
// processes to end: the entry's stop ends them (frameStopOwnTree), or they have had their TERM. handed is
// set once it has handed a signal on.
var frameStopOwn struct {
	sync.Mutex
	on, tree, handed bool
	to               []frameStopArmed
}

// frameStopArmed is a stop the entry has armed: c takes its signals, and stopped is closed once the run is
// stopped, as the context the run goes by is done. It is nil for a stop with no such context, upgrade's,
// which ends the run's processes itself (frameStopOwnTree).
type frameStopArmed struct {
	c       chan<- os.Signal
	stopped <-chan struct{}
}

// frameStopOwnTree says the entry's own stop ends the processes it started, in an order of its own, so
// frameStop sends them nothing. codex-review, upgrade and conduct say so before they arm that stop.
// codex-review's reads codex's processes off the tree, which a TERM breaks up. An upgrade's start cut
// before its stop leaves that builder as failed, not stopped. conduct's exits at once (frameStopExit).
func frameStopOwnTree() {
	frameStopOwn.Lock()
	defer frameStopOwn.Unlock()
	frameStopOwn.tree = true
}

// frameStopHand marks a signal as handed on, and says whether the processes under the run are frameStop's
// to end: once, for an entry that never called frameStopOwnTree.
func frameStopHand() bool {
	frameStopOwn.Lock()
	defer frameStopOwn.Unlock()
	mine := !frameStopOwn.tree
	frameStopOwn.tree, frameStopOwn.handed = true, true
	return mine
}

// frameStopFirst says whether a signal now would be the first that frameStop acts on: it runs, and has
// handed none to a stop of the entry's own.
func frameStopFirst() bool {
	frameStopOwn.Lock()
	defer frameStopOwn.Unlock()
	return frameStopOwn.on && !frameStopOwn.handed
}

// frameStopHolds is read-locked by each hold (ignoreStops, holdStops) and by each arming and release of an
// own stop. frameStop takes it to act on a signal, so it cuts no hold, and keeps it once it ends the run, so
// none starts after.
var frameStopHolds sync.RWMutex

// frameStopRest returns at once, or never once frameStop is ending the run. Its TERMs come just before the
// run's end, so a call one of them ended comes back while the run still goes on, and reads as a failure. A
// step that would write or start something on that calls this first.
func frameStopRest() {
	frameStopHolds.RLock()
	defer frameStopHolds.RUnlock()
}

// frameStopSaid says frameStop's line, once whoever calls it, and returns once it is said. holdStops
// calls it too, as its caller may exit on the signal it is given. It does nothing outside frameStop.
var frameStopSaid = func() {}

// frameStopCatch is signal.Notify for a catch that stops its entry's run itself: stopContext's kinds,
// merge's and upgrade's. Under frameStop, c gets its signals from frameStop alone, once its line is said:
// so none reaches the one and not the other, and an exit the catch ends in never beats the line. One the
// process started with ignored then stays ignored, whatever sigs holds. Once frameStop is ending the run,
// it blocks. The catches of read-only commands (signalsCatchOn, leadSignals, signalsTermExit) do not
// come here, as main logs none of those commands, and so none is to run under frameStop. stopped is
// frameStopArmed's.
func frameStopCatch(c chan<- os.Signal, sigs []os.Signal, stopped <-chan struct{}) {
	frameStopHolds.RLock()
	defer frameStopHolds.RUnlock()
	frameStopOwn.Lock()
	defer frameStopOwn.Unlock()
	if !frameStopOwn.on {
		signal.Notify(c, sigs...)
		return
	}
	frameStopOwn.to = append(frameStopOwn.to, frameStopArmed{c, stopped})
}

// frameStopUncatch is signal.Stop for a catch frameStopCatch made, for an entry that may go on after it, as
// _ready-tell does after its reconcile: a signal then ends the run, as it does one that armed no stop. Once
// a signal is handed on, c stays, as the run is ending on that one and a second must not cut it.
func frameStopUncatch(c chan<- os.Signal) {
	signal.Stop(c)
	frameStopHolds.RLock()
	defer frameStopHolds.RUnlock()
	frameStopOwn.Lock()
	defer frameStopOwn.Unlock()
	if !frameStopOwn.handed {
		frameStopOwn.to = slices.DeleteFunc(frameStopOwn.to, func(to frameStopArmed) bool { return to.c == c })
	}
}

// frameStop runs run, a logged command's entry, and gives its code, or stops it on the first TERM, HUP
// or INT, as bash's main_signal did. One the process started with ignored stays ignored, as
// bash cannot trap it: a Notify would undo the ignore, for the programs run starts too. On the first,
// it calls line once, which logs the run as interrupted. Then one of two:
//
//   - An entry that has armed a stop of its own (frameStopCatch: codex-review, merge, upgrade, conduct,
//     reconcile, restart, step-up) keeps it until its release (frameStopUncatch). frameStop hands it every
//     signal, waits for run and gives its code, and never ignores or resets a signal. Once the first has
//     stopped the run, it TERMs every process that was under this one, as not each of them runs under the
//     stop's context, unless the stop ends them itself (frameStopOwnTree).
//   - For any other, frameStopEnd ends the run and every process under it, and the exit is 128+N. An
//     entry that has not armed its stop yet has nothing to undo, and ends so too.
//
// Which one is read off the catch, not off a list of names: such a list would hold a signal that comes
// before merge's catch for a merge that never gets it, and would go stale with the next entry to catch.
//
// It also catches SIGPIPE and drops it, so a write to a stdout or stderr whose reader has gone fails, and
// run goes on to its end and its line. Go would end the process there, with no bash left to log it. A
// catch and not signalsIgnorePipe's ignore, which the programs run starts would inherit.
func frameStop(run func() int, line func()) int {
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	frameStopSaid = sync.OnceFunc(line)
	frameStopSet(true)
	defer frameStopSet(false)
	caught := make(chan os.Signal, upgradeSignalsQueue)
	signal.Notify(caught, signalsNotIgnored()...) // never none: Go reads an inherited ignore of HUP and INT alone
	done := make(chan int, 1)
	go func() { done <- run() }()
	for {
		select {
		case s := <-caught:
			frameStopTake(s)
		case code := <-done:
			signal.Stop(caught)
			select {
			case s := <-caught: // it came as run returned: it stops such a one too
				frameStopTake(s)
			default:
			}
			return code
		}
	}
}

// frameStopSet says whether frameStop runs.
func frameStopSet(on bool) {
	frameStopOwn.Lock()
	defer frameStopOwn.Unlock()
	frameStopOwn.on = on
}

// frameStopTake says frameStop's line and waits until no hold is in flight, so that a call one makes, such
// as the tell of step-up's failure note, is not cut. It then hands s to each stop the entry has armed,
// dropping it where one has not read those before, as Notify does. On the first, it then TERMs the processes
// under the run (frameStopHand): once each stop's context is done, as the stop may read its signal later than
// a killed call returns, so that a run whose call dies finds itself stopped and starts no other. And only those
// there before, so that a call the stop makes, such as the one that takes a PR out of the merge queue, runs on.
// With none armed, one armed during the wait too, it ends the run.
func frameStopTake(s os.Signal) {
	frameStopSaid()
	for !frameStopHolds.TryLock() { // not Lock, whose wait would block a hold inside a hold
		clock.Sleep(frameStopPoll)
	}
	defer frameStopHolds.Unlock()
	if len(frameStopTo()) == 0 { // and none can arm now
		frameStopEnd(s.(syscall.Signal))
	}
	var under []int
	if frameStopHand() {
		under = frameStopTree()
	}
	armed := frameStopTo()
	for _, a := range armed {
		select {
		case a.c <- s:
		default:
		}
	}
	for _, a := range armed {
		if a.stopped != nil {
			<-a.stopped
		}
	}
	frameStopTerm(under)
}

// frameStopTo is each stop the entry has armed so far.
func frameStopTo() []frameStopArmed {
	frameStopOwn.Lock()
	defer frameStopOwn.Unlock()
	return slices.Clone(frameStopOwn.to)
}

// frameStopEnd ends the process on s, as main_signal ended swarm.sh, and never returns. Its caller has
// frameStopHolds. It TERMs every process under this one. The TERMs come after
// frameStop's line, right before the end, as run goes on until then and would act on a child's death: a
// hold waits then, and so does frameStopRest.
// Then s goes back to its default and is sent again. Until then a later signal is caught and dropped,
// not ignored: a program run starts would inherit an ignore, and live through the TERM.
func frameStopEnd(s syscall.Signal) {
	frameStopTerm(frameStopTree())
	signal.Reset(s)
	_ = syscall.Kill(os.Getpid(), s)
	clock.Sleep(frameStopRaise)
	os.Exit(signalsExitBase + int(s))
}

// frameStopExit is os.Exit for a stop that exits while its run is still going, as conduct's does: every
// process under this one gets a TERM first, right before the end, as in frameStopEnd.
func frameStopExit(code int) {
	frameStopTerm(frameStopTree())
	os.Exit(code)
}

// frameStopTree is every process under this one, children first, as bash's kill_tree went.
func frameStopTree() []int {
	self := os.Getpid()
	ps, _ := herdr.Runner{}.Processes(frameStopColumns, frameStopPsBound)
	return slices.DeleteFunc(codexreview.Tree(ps, self), func(pid int) bool { return pid == self })
}

// frameStopTerm TERMs pids, all read by frameStopTree before the first TERM, since a child whose parent
// dies leaves the tree.
func frameStopTerm(pids []int) {
	for _, pid := range pids {
		_ = herdr.Runner{}.Signal(pid, iface.ProcTerm) // one that has gone since the read
	}
}
