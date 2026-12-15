package main

// next_took_over.go prints next's took-over: line, after the front lines and before the step, in the
// session that took the lead from a session whose process still runs. It takes the lead file's rows and
// the ps read nextCmd shares with the superseded check (next_lead.go), and the store's Alive. nextCmd
// alone prints it: nextFront, next.Front and the drive's reads never do.

import (
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// nextTookOverFormat is the line, with the time this session took over and the old session's pid.
const nextTookOverFormat = "took-over: this session took the lead at %s from the session with pid %d, which is still open; it ends itself at its next /swarm-dev:swarm"

// nextTookOverWarn starts the one stderr line a ps read that failed gives.
const nextTookOverWarn = "warning: next's took-over line could not be worked out: "

// nextTookOverDeps are the line's reads: the lead file's rows, the store's Alive, the caller's
// environment and ps -A -o leadfile.PsColumns.
type nextTookOverDeps struct {
	rows   []leadfile.Row
	alive  func(pid int) bool
	getenv func(string) string
	ps     func() (string, error)
}

// tookOver prints the took-over: line over the rows and ps read nextCmd shares, the real store's
// Alive and the caller's environment. A lead file that could not be read prints nothing more:
// nextLeadReadFile has warned.
func (w *nextWire) tookOver(lead nextLeadRead, ps func() (string, error)) {
	if lead.err != nil {
		return
	}
	nextTookOverPrint(w.c.stdout, w.c.stderr, nextTookOverDeps{
		rows: lead.rows, alive: w.base.Alive, getenv: os.Getenv, ps: ps})
}

// nextTookOverPrint prints the line on stdout, or, when the ps read failed, one warning on stderr and
// no line. A stream that fails to take either cannot change next's other lines.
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
// same process under a new id after /clear) give no line. A dead pid runs no ps. With no rows it
// reads nothing.
func nextTookOverLine(d nextTookOverDeps) (string, error) {
	if len(d.rows) == 0 {
		return "", nil
	}
	state := leadfile.Replay(d.rows)
	pid, _ := strconv.Atoi(d.getenv(leadfile.EnvPid)) // a CLAUDE_PID that is no number is 0, which never matches
	lead, err := nextTookOverIsLead(state, d.getenv(leadfile.EnvSession), pid, d.ps)
	if err != nil || !lead {
		return "", err
	}
	from, at, ok := state.TookFrom(state.Lead)
	if !ok || from.Pid <= 0 || from.Start == leadfile.NoStart || from.Pid == pid || !d.alive(from.Pid) {
		return "", nil
	}
	start, err := nextTookOverStartOf(d.ps, from.Pid)
	if err != nil || start != from.Start {
		return "", err
	}
	return fmt.Sprintf(nextTookOverFormat, at.UTC().Format(leadfile.TimeLayout), from.Pid), nil
}

// nextTookOverIsLead says whether the caller is the lead: its session id is the lead's, or its
// CLAUDE_PID is the lead row's pid and ps gives that pid the row's recorded start. A pid of 0 or a
// start of - never matches.
func nextTookOverIsLead(s leadfile.State, id string, pid int, ps func() (string, error)) (bool, error) {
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
	start, err := nextTookOverStartOf(ps, pid)
	return err == nil && start == row.Start, err
}

// nextTookOverStartOf gives the start ps printed for pid, "" for a pid it does not list, or the read's
// error.
func nextTookOverStartOf(ps func() (string, error), pid int) (string, error) {
	out, err := ps()
	if err != nil {
		return "", fmt.Errorf("ps -A -o %s: %w", leadfile.PsColumns, err)
	}
	start, _ := leadfile.StartOf(out, pid)
	return start, nil
}
