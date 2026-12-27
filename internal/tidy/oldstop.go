package tidy

// oldstop.go is `tidy --stop-old-lead`: it sends TERM to each process oldlead.go's rule calls a target,
// once one more ps read, right before the signal, still shows the process that was listed as one.

import (
	"errors"
	"slices"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// oldstopWait is how long after the last TERM the final ps read waits. It is no deadline: a process may
// finish what it is doing first, so one the read still shows is named as still running.
const oldstopWait = 2 * time.Second

// What became of a target.
const (
	oldstopSent      = "sent TERM"
	oldstopRuns      = "sent TERM, still running"
	oldstopSentBlind = "sent TERM, could not re-read"
	oldstopBlind     = "left: could not re-read"
	oldstopGone      = "left: gone before the signal"
	oldstopUnknown   = "left: the start of a process over it is unknown"
	oldstopChanged   = "left: changed since the list"
	oldstopRefused   = "left: the signal could not be sent"
)

// The run's own lines.
const (
	oldstopHead   = "superseded leads' processes (each target gets TERM only while it is still the process listed):\n"
	oldstopNobody = "superseded leads: none is recorded, so nothing was stopped\n"
	oldstopNoFile = "tidy: the lead file could not be read, so nothing was stopped"
	oldstopNoPs   = "tidy: ps could not be read, so nothing was stopped"
)

// oldstopRun is one run: what it reads and prints through, what it signals through, and the table its
// targets were listed from.
type oldstopRun struct {
	Deps
	procs  iface.Procs
	listed oldleadTable
}

// StopOldLeads sends TERM, and no other signal, to the targets of oldlead.go's rule, children first, and
// prints to d.Out each superseded session's lines as OldLeads does, each target's with what became of
// it. One ps read picks the targets, and no later read adds one. Each then gets a read of its own right
// before its signal (send), and one last read, oldstopWait after the last TERM, says which still run. It
// prints pids and fixed words, never a command line. Of d it uses Store, Project, Out and ProcessesWide.
// The error, for a lead file or a first ps read that failed, means nothing was signalled or printed.
func StopOldLeads(d Deps, procs iface.Procs, sleep func(time.Duration)) error {
	r := oldstopRun{Deps: d, procs: procs}
	rows, err := r.rows()
	if err != nil {
		return errors.New(oldstopNoFile)
	}
	if len(oldleadRoots(rows)) == 0 {
		tidySay(d.Out, oldstopNobody)
		return nil
	}
	list, ok := r.ps()
	if !ok {
		return errors.New(oldstopNoPs)
	}
	r.listed = oldleadTabled(list)
	sessions := oldleadSessions(rows, list)
	var sent []*oldleadListed
	for _, s := range sessions {
		for i := range s.procs {
			p := &s.procs[i]
			if !p.target {
				continue
			}
			p.why = r.send(s, p.pid)
			if p.why == oldstopSent {
				sent = append(sent, p)
			}
		}
	}
	if len(sent) > 0 {
		sleep(oldstopWait)
		r.after(sent)
	}
	tidySay(d.Out, oldstopHead+oldleadText(sessions))
	return nil
}

// send reads the lead file and ps again and sends TERM to pid, a target of session s, when it is still the
// process listed and the rule still calls it one: a merge may run there by now, its root may have become
// shared, or s may have taken the lead back. It gives what became of pid.
func (r oldstopRun) send(s oldleadSession, pid int) string {
	rows, err := r.rows()
	list, ok := r.ps()
	now := oldleadTabled(list)
	_, shown := now.procs[pid]
	switch {
	case err != nil || !ok:
		return oldstopBlind
	case !shown:
		return oldstopGone
	case slices.ContainsFunc(oldstopChain(r.listed, pid, s.root), func(p oldleadProc) bool { return p.start.IsZero() }):
		return oldstopUnknown // two unknown starts would compare as one
	case !oldstopSame(r.listed, now, pid, s.root) || !oldstopTarget(oldleadSessions(rows, list), s.id, pid):
		return oldstopChanged
	case r.procs.Signal(pid, iface.ProcTerm) != nil:
		return oldstopRefused
	}
	return oldstopSent
}

// after puts the last read's word on each target that got a TERM: a pid with another start is another
// process, so its target has ended.
func (r oldstopRun) after(sent []*oldleadListed) {
	list, ok := r.ps()
	now := oldleadTabled(list)
	for _, p := range sent {
		switch {
		case !ok:
			p.why = oldstopSentBlind
		case now.runs(p.pid, p.start):
			p.why = oldstopRuns
		}
	}
}

// rows is the lead file's rows.
func (r oldstopRun) rows() ([]leadfile.Row, error) {
	return leadfile.File{Store: r.Store, Path: leadfile.Path(r.Project)}.Read()
}

// ps is one bounded ps read, and whether it can be trusted: a read that failed, was cut short or printed
// no process says nothing of what runs.
func (r oldstopRun) ps() ([]oldleadProc, bool) {
	ps, err := r.ProcessesWide(oldleadPsColumns, oldleadPsBound)
	list := oldleadParse(ps)
	return list, err == nil && len(list) > 0
}

// oldstopTarget reports whether pid is a target of session id in sessions.
func oldstopTarget(sessions []oldleadSession, id string, pid int) bool {
	return slices.ContainsFunc(sessions, func(s oldleadSession) bool {
		return s.id == id && slices.ContainsFunc(s.procs, func(p oldleadListed) bool { return p.pid == pid && p.target })
	})
}

// oldstopSame reports whether pid is in now the process it was in listed: it and every process over it up
// to root have the pids and starts they had.
func oldstopSame(listed, now oldleadTable, pid, root int) bool {
	was, is := oldstopChain(listed, pid, root), oldstopChain(now, pid, root)
	return len(is) > 0 && slices.EqualFunc(was, is, func(a, b oldleadProc) bool { return a.pid == b.pid && a.start.Equal(b.start) })
}

// oldstopChain is pid's line in t and that of each process over it, up to root's, or nil when root is not
// over pid. It takes no more steps than t has lines, so a cycle ends it.
func oldstopChain(t oldleadTable, pid, root int) []oldleadProc {
	var out []oldleadProc
	for range t.procs {
		p := t.procs[pid]
		out = append(out, p)
		if pid == root {
			return out
		}
		pid = p.ppid
	}
	return nil
}
