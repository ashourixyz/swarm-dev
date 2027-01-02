// Package leadfile holds the rules for a project's lead file, <project>/.swarm/lead/leads.tsv: the
// record of which Claude session leads the board, and which sessions it superseded.
//
// The file is an append-only log, one row per change and one tab between fields. Each row is:
//
//	kind     claim, when a session's /swarm-dev:swarm takes the lead, or take-back, when the user
//	         types the command that takes it back
//	session  the Claude session id, CLAUDE_CODE_SESSION_ID: letters, digits and dashes, 1 to 64
//	pid      the session's process id, CLAUDE_PID; 0 when it was not recorded
//	start    that pid's start as ps's lstart prints it, such as "Sat Dec 13 10:00:00 2026", so a
//	         reader can tell the process from a later one given the same pid; - when not recorded
//	time     when the row was written, in UTC, as %Y-%m-%dT%H:%M:%SZ, as events.tsv writes it
//
// A row is only ever added, in one O_APPEND write through the store's AppendLine. Two sessions that
// take over at once both land, and neither overwrites the other, so no superseded session is lost.
// The state is the replay of every row in file order (Replay):
//   - a row by the lead gives its process now, as after claude --resume, and changes nothing else;
//   - a claim by a session already superseded changes nothing;
//   - any other claim makes its session the lead, and marks the lead before it superseded at the
//     row's time, by that session;
//   - a take-back by any session but the lead does the same, and clears its own superseded mark.
//
// So a superseded session's later claims (its /loop ticks) never take the lead back: only a
// take-back does. The file takes no lock, and a reader never waits.
//
// The package reads no clock: every time comes from the caller.
package leadfile

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The environment variables a swarm.sh call learns its session from.
const (
	// EnvSession names the Claude session's id.
	EnvSession = "CLAUDE_CODE_SESSION_ID"
	// EnvPid names the Claude session's process id.
	EnvPid = "CLAUDE_PID"
)

// PsColumns are the ps -o columns StartOf reads: the pid, then its start as lstart prints it.
const PsColumns = "pid=,lstart="

// PsKindColumns are the ps -o columns Background reads: the pid, its parent, then its command line.
const PsKindColumns = "pid=,ppid=,command="

// backgroundCommands is how the command line of a background session's process, or of its parent,
// starts: ps on Claude Code 2.1.358 shows claude bg-spare --bg-spare <socket> under
// claude bg-pty-host --bg-pty-host <socket>. The session's process has CLAUDE_CODE_SESSION_KIND=bg in its
// environment too, but a command the session runs does not get it, so no swarm.sh call can read it.
var backgroundCommands = []string{"claude bg-spare --bg-spare ", "claude bg-pty-host --bg-pty-host "}

// TimeLayout is the time field's form, events.tsv's %Y-%m-%dT%H:%M:%SZ, always in UTC.
const TimeLayout = "2006-01-02T15:04:05Z"

// The kinds of row.
const (
	KindClaim    = "claim"
	KindTakeBack = "take-back"
)

// NoStart is the start field of a row whose start was not recorded.
const NoStart = "-"

// maxIDLen is the longest session id ValidID passes.
const maxIDLen = 64

// fieldCount is the number of tab-separated fields in a row.
const fieldCount = 5

// fileSuffix is what Path adds to the project.
const fileSuffix = "/.swarm/lead/leads.tsv"

// supersededFormat is SupersededLine's text, with the time to fill in.
const supersededFormat = "superseded: another lead took over at %s, exit: end this session"

// backgroundFormat is BackgroundLine's text, with the lead's id to fill in.
const backgroundFormat = "superseded: a background session takes no lead from session %s, " +
	"exit: end this session, or the user types swarm.sh lead --take-back in it if it should lead"

// Path gives a project's lead file: the project as it is given, then /.swarm/lead/leads.tsv, with no
// . or .. taken out, as leadstop.StepPath gives the stop-step file.
func Path(project string) string {
	return project + fileSuffix
}

// ValidID reports whether id is a session id the file can hold: 1 to 64 of A-Z, a-z, 0-9 and -.
// So an id never holds a tab or a newline, which would break the row.
func ValidID(id string) bool {
	if id == "" || len(id) > maxIDLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		ok := c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// SupersededLine is the one line swarm.sh lead and next both print in a superseded session, at the
// time the row that superseded it was written.
func SupersededLine(at time.Time) string {
	return fmt.Sprintf(supersededFormat, at.UTC().Format(TimeLayout))
}

// BackgroundLine is the one line swarm.sh lead prints in a background session whose claim would take
// the lead from the session lead.
func BackgroundLine(lead string) string {
	return fmt.Sprintf(backgroundFormat, lead)
}

// Row is one row of the lead file.
type Row struct {
	Kind    string    // KindClaim or KindTakeBack
	Session string    // the session id
	Pid     int       // the session's pid, 0 when not recorded
	Start   string    // the pid's start as ps's lstart prints it, NoStart when not recorded
	At      time.Time // when the row was written
}

// Line gives the row as the file holds it, with no newline: its fields joined by tabs, its time in
// UTC as TimeLayout.
func (r Row) Line() string {
	return strings.Join([]string{r.Kind, r.Session, strconv.Itoa(r.Pid), r.Start,
		r.At.UTC().Format(TimeLayout)}, "\t")
}

// check gives why the row cannot be written so that Read reads it back, or nil.
func (r Row) check() error {
	switch {
	case r.Kind != KindClaim && r.Kind != KindTakeBack:
		return fmt.Errorf("unknown kind %q", r.Kind)
	case !ValidID(r.Session):
		return fmt.Errorf("session %q is not a session id", r.Session)
	case r.Pid < 0:
		return fmt.Errorf("pid %d is below 0", r.Pid)
	case r.Start == "" || strings.ContainsAny(r.Start, "\t\n"):
		return fmt.Errorf("start %q is empty or holds a tab or a newline", r.Start)
	}
	return nil
}

// parseRow reads one line of the file, with no newline, or gives why it is not a row.
func parseRow(line string) (Row, error) {
	fields := strings.Split(line, "\t")
	if len(fields) != fieldCount {
		return Row{}, fmt.Errorf("%d fields, not %d", len(fields), fieldCount)
	}
	pid, err := strconv.Atoi(fields[2])
	if err != nil || pid < 0 || strconv.Itoa(pid) != fields[2] {
		return Row{}, fmt.Errorf("pid %q is not a number", fields[2])
	}
	at, err := time.Parse(TimeLayout, fields[4]) // outcome-scan: ok leads.tsv's time column, not events.tsv's outcome
	if err != nil {
		return Row{}, fmt.Errorf("time %q is not %s", fields[4], TimeLayout) // outcome-scan: ok leads.tsv's time column
	}
	row := Row{Kind: fields[0], Session: fields[1], Pid: pid, Start: fields[3], At: at}
	if err := row.check(); err != nil {
		return Row{}, err
	}
	return row, nil
}

// File is one project's lead file.
type File struct {
	Store iface.Store
	// Path is the file, Path of the project.
	Path string
	// Forbidden says the project is the checkout the tests run from, or a worktree of it. Append
	// then writes nothing, as leadstop.Cache's Keep writes nothing.
	Forbidden bool
}

// Read gives every row of the file, in file order. A missing file is an empty log and no error. A
// line that is not a row is an error naming the file and its line, counted from 1, and so is a last
// line with no newline, which the next append would join to its own row. A read that fails for any
// other reason gives its error.
func (f File) Read() ([]Row, error) {
	data, err := f.Store.ReadFile(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	var rows []Row
	for i, line := range lines {
		row, err := parseRow(line)
		if err != nil {
			return nil, fmt.Errorf("%s: line %d: %w", f.Path, i+1, err)
		}
		rows = append(rows, row)
	}
	// AppendLine adds a row after the last byte, so a row with no newline would be joined to it.
	if data[len(data)-1] != '\n' {
		return nil, fmt.Errorf("%s: line %d: no newline at its end", f.Path, len(lines))
	}
	return rows, nil
}

// Append adds row to the file in one AppendLine call, which makes the file's folder first. It
// refuses a row Read would not read back, and writes nothing and returns nil for the forbidden
// checkout. Otherwise its error is AppendLine's.
func (f File) Append(row Row) error {
	if err := row.check(); err != nil {
		return fmt.Errorf("lead file row not written: %w", err)
	}
	if f.Forbidden {
		return nil
	}
	return f.Store.AppendLine(f.Path, row.Line())
}

// Superseding says when, and by whom, a session was superseded.
type Superseding struct {
	At time.Time // the time of the row that superseded it
	By string    // the session that row made the lead
}

// State is what the replay of the file's rows says.
type State struct {
	// Lead is the session that leads, "" when no row made one.
	Lead string
	// LeadRow is the row that made Lead the lead, with the pid and start of Lead's last row that
	// recorded both: a resumed lead has a new process.
	LeadRow Row
	// from is the LeadRow of the lead before Lead, kept when Lead's row superseded it.
	from *Row
	// superseded maps each superseded session to when and by whom.
	superseded map[string]Superseding
	// terms is each time a session led, in order, for Led.
	terms []Term
}

// Term is one time a session led.
type Term struct {
	Session string
	From    time.Time
	To      time.Time // when another session took the lead; zero while it leads
}

// Led is each time a session led after since, in order, by the replay of rows. One that began before since
// counts from since. A session that took the lead back has one for each time.
func Led(rows []Row, since time.Time) []Term {
	var led []Term
	for _, t := range Replay(rows).terms {
		if !t.To.IsZero() && !t.To.After(since) {
			continue
		}
		if t.From.Before(since) {
			t.From = since
		}
		led = append(led, t)
	}
	return led
}

// Replay gives the state the rows make, applied in order: a row by the lead that recorded a pid and a
// start gives LeadRow those two and changes nothing else; a claim by a superseded session changes
// nothing; any other claim, and a take-back by any session but the lead, makes its
// session the lead and supersedes the one before it, and a take-back clears its own mark.
func Replay(rows []Row) State {
	s := State{superseded: map[string]Superseding{}}
	for _, row := range rows {
		if row.Session == s.Lead {
			if row.Pid > 0 && row.Start != NoStart {
				s.LeadRow.Pid, s.LeadRow.Start = row.Pid, row.Start
			}
			continue
		}
		if _, gone := s.superseded[row.Session]; gone && row.Kind == KindClaim {
			continue
		}
		delete(s.superseded, row.Session)
		s.from = nil
		if s.Lead != "" {
			s.superseded[s.Lead] = Superseding{At: row.At, By: row.Session}
			prev := s.LeadRow
			s.from = &prev
			s.terms[len(s.terms)-1].To = row.At
		}
		s.terms = append(s.terms, Term{Session: row.Session, From: row.At})
		s.Lead = row.Session
		s.LeadRow = row
	}
	return s
}

// Superseded gives when and by whom session id was superseded, and true, when it is; the id is
// matched whole.
func (s State) Superseded(id string) (Superseding, bool) {
	sup, ok := s.superseded[id]
	return sup, ok
}

// TookFrom gives, when id is the lead and became it by superseding another session, that session's
// LeadRow (its id and its last recorded pid and start), the time id took over, and true. It gives false
// for a session that is not the lead, and for a lead that took the lead from nobody. The id is matched
// whole.
func (s State) TookFrom(id string) (Row, time.Time, bool) {
	if id == "" || id != s.Lead || s.from == nil {
		return Row{}, time.Time{}, false
	}
	return *s.from, s.LeadRow.At, true
}

// Result is what a Claim or a TakeBack does.
type Result int

// The results.
const (
	// Took: no session led, and this one takes the lead.
	Took Result = iota + 1
	// TookOver: another session led, and this one supersedes it.
	TookOver
	// TookBack: a take-back supersedes the lead, and clears this session's own mark.
	TookBack
	// Already: this session leads already, so the lead does not move.
	Already
	// Refused: a claim by a session already superseded, so nothing changes.
	Refused
)

// Outcome is what a Claim or a TakeBack gives.
type Outcome struct {
	Result Result
	// From is, for TookOver and TookBack, the LeadRow of the session it supersedes.
	From Row
	// At is, for Refused, when this session was superseded.
	At time.Time
	// Row is the row that moves the lead, to append; nil for Already and Refused, which do not move it.
	Row *Row
}

// Claim gives what a claim by id, with its pid, start and the time at, does to the state: Took on a
// state with no lead, TookOver from another lead, Already when id leads, and Refused, with the time
// id was superseded, when it was. The id is matched whole.
func (s State) Claim(id string, pid int, start string, at time.Time) Outcome {
	if id == s.Lead && id != "" {
		return Outcome{Result: Already}
	}
	if sup, ok := s.superseded[id]; ok {
		return Outcome{Result: Refused, At: sup.At}
	}
	return s.take(Row{Kind: KindClaim, Session: id, Pid: pid, Start: start, At: at}, TookOver)
}

// TakeBack gives what a take-back by id does to the state: Took on a state with no lead, TookBack
// from another lead, and Already when id leads. Unlike Claim, a superseded id takes the lead back.
func (s State) TakeBack(id string, pid int, start string, at time.Time) Outcome {
	if id == s.Lead && id != "" {
		return Outcome{Result: Already}
	}
	return s.take(Row{Kind: KindTakeBack, Session: id, Pid: pid, Start: start, At: at}, TookBack)
}

// take gives the outcome of row taking the lead: Took with no lead, else over, from the lead's row.
func (s State) take(row Row, over Result) Outcome {
	if s.Lead == "" {
		return Outcome{Result: Took, Row: &row}
	}
	return Outcome{Result: over, From: s.LeadRow, Row: &row}
}

// StartOf gives the start ps printed for exactly pid, from the output of ps -A -o PsColumns, and
// true. Each line is a pid, spaces, then the start as lstart prints it; the start is kept as it is
// but for the spaces around it. It gives false for a pid of 0 or less, a pid no line names whole, or
// an empty start.
func StartOf(psOutput string, pid int) (string, bool) {
	if pid <= 0 {
		return "", false
	}
	want := strconv.Itoa(pid)
	for _, line := range strings.Split(psOutput, "\n") {
		line = strings.TrimLeft(line, " \t")
		cut := strings.IndexAny(line, " \t")
		if cut < 0 || line[:cut] != want {
			continue
		}
		if start := strings.TrimSpace(line[cut:]); start != "" {
			return start, true
		}
		return "", false
	}
	return "", false
}

// Background reports whether pid is a background session's process, from the output of
// ps -A -ww -o PsKindColumns: its command line, or its parent's, starts as one of backgroundCommands.
// It gives false for a pid no line names whole.
func Background(psOutput string, pid int) bool {
	ppid, command, ok := psProcess(psOutput, pid)
	if !ok {
		return false
	}
	_, parent, _ := psProcess(psOutput, ppid)
	for _, start := range backgroundCommands {
		if strings.HasPrefix(command, start) || strings.HasPrefix(parent, start) {
			return true
		}
	}
	return false
}

// psProcess gives the parent and the command line ps printed for exactly pid, its words joined by one
// space, and true; false when no line of PsKindColumns names pid whole with a parent.
func psProcess(psOutput string, pid int) (int, string, bool) {
	want := strconv.Itoa(pid)
	for _, line := range strings.Split(psOutput, "\n") {
		words := strings.Fields(line)
		if len(words) < 2 || words[0] != want {
			continue
		}
		ppid, err := strconv.Atoi(words[1])
		return ppid, strings.Join(words[2:], " "), err == nil
	}
	return 0, "", false
}
