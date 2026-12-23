package resend

import (
	"bytes"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// HerdrWait is RESEND_HERDR_WAIT: how long each pane read or key press of the pass may take.
const HerdrWait = 10 * time.Second

// The pass's files and folders, under the project folder.
const (
	passEvents = ".swarm/events.tsv"  // EVENTS_LOG
	passAgents = ".swarm/agents.tsv"  // AGENTS_LOG, whose lines give each agent's session
	passLead   = ".swarm/lead"        // LEAD_DIR
	passResent = ".swarm/lead/resend" // LEAD_RESENT, the delivery lines the pass is done with
	passBriefs = ".swarm/briefs"      // where the .unsent markers sit
)

// passPending ends the resent line written before an Enter, which is not done; keyResent and
// keyRechecked end the lines after it.
const passPending = "\tpending"

// The suffixes of a pane's files in the reads folder: its read failed, or Enter may have gone since.
const (
	passFailed = ".fail"
	passSent   = ".sent"
)

// passEvent is the events.tsv command of a resend, and passEnterFailed the outcome of one whose Enter
// herdr did not send.
const (
	passEvent       = "resend"
	passEnterFailed = "herdr could not send Enter to "
)

// passIdle is the word that must be in herdr's list for an idle agent to be in it.
const passIdle = "idle"

// passCols is how many tab-separated columns a row of Rows has.
const passCols = 9

// PassDeps is what the pass reads and runs, filled by wait --lead's wiring.
type PassDeps struct {
	Store   iface.Store
	Events  *events.Appender // the project's events.tsv, for the resend lines
	Project string           // PROJECT_DIR
	// Agents is the poll's herdr agent list, AgentsOK true when it was read (LEAD_AGENTS_OK).
	Agents   []byte
	AgentsOK bool
	Own      string // own_panes' output
	Backlog  string // the backlog conductor's agent name
	NameMax  int    // AGENT_NAME_MAX
	Projects string // CLAUDE_PROJECTS, where the session logs are
	Slack    string // RESEND_SLACK
	// Reads is the poll's reads folder (LEAD_READS), "" for none; no pane read starts at or past
	// Deadline.
	Reads    string
	Deadline time.Time
	Pid      int // the wait --lead an .unsent marker names
	Now      func() time.Time
	// Upgrade is upgrade_holder: "" unless an upgrade runs.
	Upgrade func() string
	// PS is poll_ps: the poll's process list, read again when fresh; false when the read failed.
	PS func(fresh bool) (string, bool)
	// Busy is resend_busy over a process list: a swarm.sh command may be delivering name a prompt.
	// backlog is set for the backlog conductor.
	Busy func(ps, name string, backlog bool) bool
	// ReadPane is herdr agent read <pane> --source recent-unwrapped, and Enter herdr pane send-keys
	// <pane> Enter, each cut at wait.
	ReadPane func(pane string, wait time.Duration) (string, error)
	Enter    func(pane string, wait time.Duration) error
}

// passRow is one of Rows' rows: an idle agent's pane, its newest delivery, its mode and its marker.
type passRow struct {
	pane, name, at, cmd, k, stem, role, mode, marked string
}

// Pass is resend_pass: for each row Rows picks, it reads the agent's pane, checks its box with Box,
// and sends Enter to a brief left unsent (new mode) or marks it .unsent when the read after its Enter
// still finds it (after mode). Nothing is read without the poll's list, while an upgrade runs or with
// no process list, and nothing at all with no idle agent or events.tsv and no .unsent marker. A busy
// agent is skipped; before an Enter the process list is read again and events.tsv must be the size
// Rows read. Each line it is done with goes in the resent file, pending before an Enter; with no pending
// line written there is no Enter. It prints nothing, and what fails is tried again next poll.
func (d PassDeps) Pass() {
	if !d.AgentsOK {
		return
	}
	if (!bytes.Contains(d.Agents, []byte(passIdle)) || d.eventsSize() == 0) && !d.marked() {
		return
	}
	size := d.eventsSize()
	rows, ok := d.rows()
	if !ok || len(rows) == 0 || d.Upgrade() != "" {
		return
	}
	ps, ok := d.PS(false)
	if !ok || d.Store.MkdirAll(d.path(passLead)) != nil {
		return
	}
	for _, r := range rows {
		if !d.Now().Before(d.Deadline) {
			return
		}
		if d.Busy(ps, r.name, r.name == d.Backlog) {
			continue
		}
		ps, size = d.row(r, ps, size)
	}
}

// row is one row's read, check and Enter. It gives the process list and events.tsv's size the next
// row goes on from.
func (d PassDeps) row(r passRow, ps string, size int64) (string, int64) {
	text, ok := d.read(r.pane)
	if !ok {
		return ps, size
	}
	since := r.at
	if !strings.HasPrefix(r.cmd, tellPrefix) {
		since = AnyTurn
	}
	q := BoxQuery{Log: d.path(passAgents), Name: r.name, Projects: d.Projects, Since: since, Slack: d.Slack}
	v, err := Box(d.Store, q, text)
	checked := err == nil
	if checked && (v == BoxClear || v == BoxTurned) && r.marked != noValue {
		_ = d.Store.Remove(d.marker(r.marked))
	}
	line := strings.Join([]string{r.name, r.at, r.cmd, r.k}, "\t")
	unsent := checked && v == BoxUnsent
	if unsent && r.mode != noValue {
		// A delivery that began after the first read of the processes would take this Enter, or be
		// read as the brief left unsent; one that began and ended while the pane was read left a line
		// Rows has not seen.
		fresh, ok := d.PS(true)
		if !ok {
			return ps, size
		}
		ps = fresh
		if d.Busy(ps, r.name, r.name == d.Backlog) || d.eventsSize() != size {
			return ps, size
		}
	}
	switch {
	case r.mode == modeAfter:
		d.after(r, line, checked, v)
		return ps, size
	case r.mode != modeNew || !checked || v == BoxUnknown:
		return ps, size
	case unsent:
		return ps, d.enter(r, line, size)
	}
	d.done(line)
	return ps, size
}

// read is the pane's text as $(herdr agent read ...) gives it, its trailing newlines cut, kept in the
// reads folder; a failed or empty read leaves <pane>.fail there and is false.
func (d PassDeps) read(pane string) (string, bool) {
	text, err := d.ReadPane(pane, HerdrWait)
	text = strings.TrimRight(text, "\n")
	if err != nil || text == "" {
		d.readsFile(pane+passFailed, "")
		return "", false
	}
	d.readsFile(pane, text)
	return text, true
}

// after is the read after an Enter: a paste still there with no turn since is a brief the Enter did
// not send, whose marker goes in before the rechecked line. A check that could not say writes nothing.
func (d PassDeps) after(r passRow, line string, checked bool, v Verdict) {
	if !checked || v == BoxUnknown {
		return
	}
	if v == BoxUnsent && r.stem != noValue && d.unsentMarker(r) != nil {
		return
	}
	_ = d.appendResent(line + keyRechecked)
}

// enter writes the pending line, sends Enter and logs the resend, then the resent and done lines. A
// pending line it cannot write gets no Enter, and a failed Enter is logged as the resend's outcome and
// left pending. It gives events.tsv's size past the pass's own line.
func (d PassDeps) enter(r passRow, line string, size int64) int64 {
	if d.appendResent(line+passPending) != nil {
		return size
	}
	// The text read is no longer the pane's once Enter may have gone: the prompt lines leave it.
	d.readsFile(r.pane+passSent, "")
	if d.Enter(r.pane, HerdrWait) != nil {
		_ = d.Events.Append(d.Now(), passEvent, r.name, passEnterFailed+r.pane)
		return d.eventsSize()
	}
	_ = d.Events.Append(d.Now(), passEvent, r.name, "")
	size = d.eventsSize()
	_ = d.appendResent(line + keyResent)
	d.done(line)
	return size
}

// done writes the delivery's own line, which says the pass needs nothing more of it.
func (d PassDeps) done(line string) { _ = d.appendResent(line) }

// unsentMarker is unsent_marker: .swarm/briefs/<stem>.unsent holding `<agent> <pane> <role>`, then
// `pid <n>`, written through a temp file and a rename.
func (d PassDeps) unsentMarker(r passRow) error {
	if err := d.Store.MkdirAll(d.path(passBriefs)); err != nil {
		return err
	}
	body := r.name + " " + r.pane + " " + r.role + "\npid " + strconv.Itoa(d.Pid) + "\n"
	f := d.marker(r.stem)
	if err := d.Store.WriteFile(f+passTmp, []byte(body)); err != nil {
		return err
	}
	return d.Store.Rename(f+passTmp, f)
}

// rows runs Rows over the poll's list and the files it reads, removing the markers it names; false
// when the markers cannot be listed or Rows fails, where the pass does nothing this poll.
func (d PassDeps) rows() ([]passRow, bool) {
	in := Input{
		Agents: d.Agents, Own: d.Own, Backlog: d.Backlog, NameMax: d.NameMax,
		Events: d.file(d.path(passEvents)), Resent: d.file(d.path(passResent)),
	}
	paths, err := d.Store.Glob(d.path(passBriefs), markerSuffixGlob)
	if err != nil {
		return nil, false
	}
	for _, p := range paths {
		in.Markers = append(in.Markers, d.file(p))
	}
	lines, remove, err := Rows(in)
	for _, p := range remove {
		_ = d.Store.Remove(p)
	}
	if err != nil {
		return nil, false
	}
	var rows []passRow
	for _, l := range lines {
		f := strings.SplitN(l, "\t", passCols)
		if len(f) < passCols || f[0] == "" {
			continue
		}
		rows = append(rows, passRow{f[0], f[1], f[2], f[3], f[4], f[5], f[6], f[7], f[8]}) // outcome-scan: ok f[4] is the count column of a row Rows gives; this line reads no events.tsv line
	}
	return rows, true
}

// markerSuffixGlob matches every .unsent marker in the briefs folder.
const markerSuffixGlob = "*" + markerSuffix

// marked is true when an .unsent marker sits in the briefs folder.
func (d PassDeps) marked() bool {
	paths, err := d.Store.Glob(d.path(passBriefs), markerSuffixGlob)
	return err == nil && len(paths) > 0
}

// eventsSize is events.tsv's size as wc -c gives it, 0 when it cannot be read.
func (d PassDeps) eventsSize() int64 {
	fi, err := d.Store.Stat(d.path(passEvents))
	if err != nil || !fi.Mode().IsRegular() {
		return 0
	}
	return fi.Size()
}

// appendResent adds line to the resent file.
func (d PassDeps) appendResent(line string) error {
	return d.Store.AppendLine(d.path(passResent), line)
}

// readsFile writes name in the reads folder, when there is one, ignoring a failed write.
func (d PassDeps) readsFile(name, text string) {
	if d.Reads != "" {
		_ = d.Store.WriteFile(d.Reads+"/"+name, []byte(text))
	}
}

// file reads path through the store, keeping the read's error for Rows.
func (d PassDeps) file(path string) File {
	data, err := d.Store.ReadFile(path)
	return File{Path: path, Data: data, Err: err}
}

// passTmp ends the temp file a marker is written through, as unsent_marker's <marker>.tmp.
const passTmp = ".tmp"

// marker is the path of stem's .unsent marker.
func (d PassDeps) marker(stem string) string { return d.path(passBriefs) + "/" + stem + markerSuffix }

// path is rel under the project folder.
func (d PassDeps) path(rel string) string { return d.Project + "/" + rel }
