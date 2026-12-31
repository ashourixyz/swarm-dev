package main

// next_took_over.go prints next's took-over: line, after the front lines and before the step, in the
// session that took the lead from a session whose process still runs. It reads the project's lead file
// through internal/leadfile, the store's Alive and at most one bounded ps read. It prints the line once
// for each takeover, and keeps the last line it printed in nextTookOverSeenFile. nextCmd alone prints
// it: nextFront, next.Front and the drive's reads never do.

import (
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// nextTookOverFormat is the line, with the time this session took over and the old session's pid.
const nextTookOverFormat = "took-over: this session took the lead at %s from the session with pid %d, which is still open; it no longer leads, and closing it is yours when you like"

// nextTookOverSeenFile, under the project, holds the last line next printed. The line names the
// takeover's time and the old pid, so a new takeover never matches it.
const nextTookOverSeenFile = "/.swarm/lead/took-over-seen"

// nextTookOverWarn starts the one stderr line a lead file or ps read that failed gives.
const nextTookOverWarn = "warning: next's took-over line could not be worked out: "

// nextTookOverDeps are the line's reads: the lead file's rows or why they cannot be read, the store's
// Alive, the caller's environment and ps -A -o leadfile.PsColumns; and the store and path that keep the
// last line printed.
type nextTookOverDeps struct {
	rows    []leadfile.Row
	readErr error
	alive   func(pid int) bool
	getenv  func(string) string
	ps      func() (string, error)
	store   iface.Store
	seen    string
}

// tookOver prints the took-over: line over the real store, the caller's environment and ps.
func (w *nextWire) tookOver() {
	rows, err := leadfile.File{Store: w.base, Path: leadfile.Path(w.c.frame.project)}.Read()
	nextTookOverPrint(w.c.stdout, w.c.stderr, nextTookOverDeps{rows: rows, readErr: err,
		alive: w.base.Alive, getenv: os.Getenv, ps: nextTookOverOnce(nextLeadPs(w.c)),
		store: w.base, seen: w.c.frame.project + nextTookOverSeenFile})
}

// nextTookOverPrint prints the line on stdout once for each takeover, or, when a read failed, one
// warning on stderr and no line. It records the line only once stdout took it. A record that cannot be
// read prints the line, and one that cannot be written lets the next run print it again; neither warns.
// A lead file that cannot be read warns here only for a session id leadfile.ValidID refuses: for any
// other, nextLeadSuperseded read the same file first and gave the run's one warning. A stream that
// fails to take a line cannot change next's other lines.
func nextTookOverPrint(stdout, stderr io.Writer, d nextTookOverDeps) {
	if d.readErr != nil {
		if !leadfile.ValidID(d.getenv(leadfile.EnvSession)) {
			_, _ = fmt.Fprintln(stderr, nextTookOverWarn+d.readErr.Error())
		}
		return
	}
	line, err := nextTookOverLine(d)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, nextTookOverWarn+err.Error())
		return
	}
	if line == "" {
		return
	}
	if last, err := d.store.ReadFile(d.seen); err == nil && string(last) == line+"\n" {
		return
	}
	if _, err := fmt.Fprintln(stdout, line); err == nil {
		_ = d.store.WriteAtomic(d.seen, []byte(line+"\n")) // a failed write prints the line again next time
	}
}

// nextTookOverLine gives the line when the caller leads and took the lead from a session whose
// recorded process still runs, and "" otherwise. A pid alone is no identity: the old pid must be alive
// and ps must give it the recorded start. A pid of 0, a start of -, and the caller's own pid (the
// same process under a new id after /clear) give no line. Each of those, and a dead pid, is ruled out
// before ps is read, so they run no ps. With no rows it reads nothing.
func nextTookOverLine(d nextTookOverDeps) (string, error) {
	if len(d.rows) == 0 {
		return "", nil
	}
	state := leadfile.Replay(d.rows)
	pid, _ := strconv.Atoi(d.getenv(leadfile.EnvPid)) // a CLAUDE_PID that is no number is 0, which never matches
	from, at, ok := state.TookFrom(state.Lead)
	if !ok || from.Pid <= 0 || from.Start == leadfile.NoStart || from.Pid == pid || !d.alive(from.Pid) {
		return "", nil
	}
	lead, err := nextTookOverIsLead(state, d.getenv(leadfile.EnvSession), pid, d.ps)
	if err != nil || !lead {
		return "", err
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

// nextTookOverOnce is read run at most once, its answer kept for every later call, so the line's two
// asks (the caller's start and the old lead's) share one ps.
func nextTookOverOnce(read func() (string, error)) func() (string, error) {
	var out string
	var err error
	done := false
	return func() (string, error) {
		if !done {
			out, err = read()
			done = true
		}
		return out, err
	}
}
