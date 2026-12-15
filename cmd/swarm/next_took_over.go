package main

// next_took_over.go prints next's took-over: line, after the front lines and before the step, in the
// session that took the lead from a session whose process still runs. It reads the project's lead file
// through internal/leadfile, the store's Alive and at most one bounded ps read. nextCmd alone prints
// it: nextFront, next.Front and the drive's reads never do.

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// nextTookOverFormat is the line, with the time this session took over and the old session's pid.
const nextTookOverFormat = "took-over: this session took the lead at %s from the session with pid %d, which is still open; it ends itself at its next /swarm-dev:swarm"

// nextTookOverWarn starts the one stderr line a lead file or ps read that failed gives.
const nextTookOverWarn = "warning: next's took-over line could not be worked out: "

// nextTookOverPsBound is how long the one ps read may take before it is killed and read as failed.
const nextTookOverPsBound = 5 * time.Second

// nextTookOverDeps are the line's reads: the store (the lead file and Alive), the project, the
// caller's environment and ps -A -o.
type nextTookOverDeps struct {
	store   iface.Store
	project string
	getenv  func(string) string
	ps      func(columns string, bound time.Duration) (string, error)
}

// tookOver prints the took-over: line over the real store, the caller's environment and herdr's ps.
func (w *nextWire) tookOver() {
	runner := herdr.Runner{Ctx: w.c.ctx}
	nextTookOverPrint(w.c.stdout, w.c.stderr, nextTookOverDeps{
		store: w.base, project: w.c.frame.project, getenv: os.Getenv, ps: runner.Processes})
}

// nextTookOverPrint prints the line on stdout, or, when a read failed, one warning on stderr and no
// line. A stream that fails to take either cannot change next's other lines.
func nextTookOverPrint(stdout, stderr io.Writer, d nextTookOverDeps) {
	line, err := nextTookOverLine(d)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, nextTookOverWarn+err.Error())
		return
	}
	if line != "" {
		_, _ = fmt.Fprintln(stdout, line)
	}
}

// nextTookOverLine gives the line when the caller leads and took the lead from a session whose
// recorded process still runs, and "" otherwise. A pid alone is no identity: the old pid must be alive
// and ps must give it the recorded start. A pid of 0, a start of -, and the caller's own pid (the
// same process under a new id after /clear) give no line. A dead pid runs no ps. With no lead file it
// reads nothing more.
func nextTookOverLine(d nextTookOverDeps) (string, error) {
	rows, err := leadfile.File{Store: d.store, Path: leadfile.Path(d.project)}.Read()
	if err != nil || len(rows) == 0 {
		return "", err
	}
	state := leadfile.Replay(rows)
	pid, _ := strconv.Atoi(d.getenv(leadfile.EnvPid)) // a CLAUDE_PID that is no number is 0, which never matches
	ps := &nextTookOverPs{read: d.ps}
	lead, err := nextTookOverIsLead(state, d.getenv(leadfile.EnvSession), pid, ps)
	if err != nil || !lead {
		return "", err
	}
	from, at, ok := state.TookFrom(state.Lead)
	if !ok || from.Pid <= 0 || from.Start == leadfile.NoStart || from.Pid == pid || !d.store.Alive(from.Pid) {
		return "", nil
	}
	start, err := ps.startOf(from.Pid)
	if err != nil || start != from.Start {
		return "", err
	}
	return fmt.Sprintf(nextTookOverFormat, at.UTC().Format(leadfile.TimeLayout), from.Pid), nil
}

// nextTookOverIsLead says whether the caller is the lead: its session id is the lead's, or its
// CLAUDE_PID is the lead row's pid and ps gives that pid the row's recorded start. A pid of 0 or a
// start of - never matches.
func nextTookOverIsLead(s leadfile.State, id string, pid int, ps *nextTookOverPs) (bool, error) {
	if s.Lead == "" {
		return false, nil
	}
	if id == s.Lead {
		return true, nil
	}
	row := s.LeadRow
	if pid <= 0 || pid != row.Pid || row.Start == leadfile.NoStart {
		return false, nil
	}
	start, err := ps.startOf(pid)
	return err == nil && start == row.Start, err
}

// nextTookOverPs is ps -A -o leadfile.PsColumns, read once a run however many pids it is asked for.
type nextTookOverPs struct {
	read func(columns string, bound time.Duration) (string, error)
	out  string
	done bool
}

// startOf gives the start ps printed for pid, "" for a pid it does not list, or the read's error.
func (p *nextTookOverPs) startOf(pid int) (string, error) {
	if !p.done {
		out, err := p.read(leadfile.PsColumns, nextTookOverPsBound)
		if err != nil {
			return "", fmt.Errorf("ps -A -o %s: %w", leadfile.PsColumns, err)
		}
		p.out, p.done = out, true
	}
	start, _ := leadfile.StartOf(p.out, pid)
	return start, nil
}
