// Package upgradeclosed is swarm.sh upgrade's closed check, moved to Go from bash's
// upgrade_skip_closed and upgrade_missing (bin/lib/lifecycle.sh). It finds the agents the run skips as
// closed in one pass over the files the check reads: the run's list, herdr's agent list and Claude
// Code's list of its sessions as bash read them once, agents.tsv, the resume commands and the tab
// records. bash read each agent's session and record with several processes; this reads each file
// once. The binary's _upgrade-closed entry (cmd/swarm/upgrade_closed.go) runs it. The port-upgrade
// epic moves the rest of upgrade around it.
package upgradeclosed

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// ErrNoList is Check's error when Claude Code's listing was read but is no JSON list: no session
// reads gone then, and the agents missing from herdr are still given.
var ErrNoList = errors.New("Claude Code's list of its sessions is no JSON list")

// The fields of agents.tsv's 7-field lines that the check reads, counted from 0.
const (
	agentsFields = 7
	roleField    = 1
	nameField    = 2
	kindField    = 3
)

// claudeKind is agents.tsv's kind for a Claude agent.
const claudeKind = "claude"

// conductorRecord is the name a conductor's tab record holds (start_conductor's pane name).
const conductorRecord = "conductor"

// backlogEpic is the word conductor_name takes for the backlog's conductor.
const backlogEpic = "backlog"

// conductorPrefix starts a conductor's name, before its epic.
const conductorPrefix = "conduct-"

// The resume command's lines, as resume_file writes them: python3 -I <dir>/<session>.py, then
// claude --resume <session>, one word a line, and the place of each word restart_session reads.
const (
	resumeLines   = 6
	resumePython  = "python3 -I"
	resumeClaude  = "claude --resume"
	resumeArgv    = ".argv"
	resumeScript  = ".py"
	resumeProgram = 0 // python3, then -I
	resumeFile    = 2 // <dir>/<session>.py
	resumeCommand = 3 // claude, then --resume
	resumeSession = 5
)

// Input names what the check reads. Paths are files bash wrote or keeps; Claude is "" when bash's
// read of `claude agents --json` failed or ran past its deadline, so no session reads gone.
type Input struct {
	AgentsLog string // agents.tsv
	ResumeDir string // the folder of the resume commands (RESUME_DIR)
	StateDir  string // the tab records (STATE_DIR)
	List      string // the run's list: name, pane, role and old or new, tab-separated
	Herdr     string // herdr's agent list, as the round read it
	Claude    string // Claude Code's list of its sessions, or ""
	Want      string // upgrade_want's names, space-padded; "" for every agent
	LeadPane  string // the lead's own pane (HERDR_PANE_ID), never one of the missing
	Backlog   string // the backlog conductor's name (conductor_name backlog)
}

// Closed is one agent the run skips as closed: its name, its role, the pane the check saw it in, and
// the session its marker records (upgrade_ident's), "" when none is known.
type Closed struct {
	Name, Role, Pane, Session string
}

// check holds what Check read once.
type check struct {
	st     iface.Store
	in     Input
	herdr  map[string]string // each pane's session, as herdr lists it
	agents [][]string        // agents.tsv's 7-field lines, in file order
}

// Check is upgrade_skip_closed's two passes. First, each agent in the run's list whose Claude session
// reads gone in Claude Code's listing; with no listing (Input.Claude ""), none. Then each Claude agent
// in Input.Want that a tab record puts in a pane while the run's list does not hold it
// (upgrade_missing). It gives them in that order, each once. The error is ErrNoList, with the missing
// ones still given, or a file it had to read and could not.
func Check(st iface.Store, in Input) ([]Closed, error) {
	c := check{st: st, in: in}
	if err := c.readHerdr(); err != nil {
		return nil, err
	}
	agents, err := st.ReadFile(in.AgentsLog)
	if err == nil { // a missing agents.tsv holds no line, as awk's failed read gave none
		c.agents = tsvLines(string(agents), agentsFields)
	}
	listData, err := st.ReadFile(in.List)
	if err != nil {
		return nil, err
	}
	list := tsvLines(string(listData), 0)
	var out []Closed
	var listErr error
	if in.Claude != "" {
		var gone []Closed
		gone, listErr = c.gone(list)
		out = append(out, gone...)
	}
	missing, err := c.missing(list)
	if err != nil {
		return nil, err
	}
	return append(out, missing...), listErr
}

// readHerdr keeps each pane's session from herdr's list: the first agent in that pane's
// agent_session value, as upgrade_sid's next(...) read it. A value that is no string reads as none.
func (c *check) readHerdr() error {
	data, err := c.st.ReadFile(c.in.Herdr)
	if err != nil {
		return err
	}
	c.herdr = map[string]string{}
	v, err := pyjson.Decode(data)
	if err != nil {
		return nil // bash read no session from a list it could not parse
	}
	for _, a := range list(field(field(v, "result"), "agents")) {
		pane, ok := field(a, "pane_id").(string)
		if !ok {
			continue
		}
		if _, seen := c.herdr[pane]; seen {
			continue
		}
		sid, _ := field(field(a, "agent_session"), "value").(string)
		c.herdr[pane] = sid
	}
	return nil
}

// gone is the first pass: each agent in list whose session Claude Code's listing does not hold. With
// herdr's session for its pane, or the one a /clear moved agents.tsv's to, that session must be in the
// listing; with neither, agents.tsv's own must be there with a status (session_state's gone). An agent
// with no session recorded anywhere is herdr's to answer for, never gone.
func (c *check) gone(list [][]string) ([]Closed, error) {
	data, err := c.st.ReadFile(c.in.Claude)
	if err != nil {
		return nil, err
	}
	v, err := pyjson.Decode(data)
	entries, isList := v.([]any)
	if err != nil || !isList {
		return nil, ErrNoList
	}
	status := map[string]bool{} // each listed session, and whether its first entry has a status
	for _, e := range entries {
		o, ok := e.(pyjson.Object)
		if !ok {
			continue
		}
		sid, ok := field(o, "sessionId").(string)
		if _, seen := status[sid]; !ok || seen {
			continue
		}
		st, has := o.Get("status")
		status[sid] = has && st != nil
	}
	var out []Closed
	for _, l := range list {
		if len(l) < 3 || l[0] == "" {
			continue
		}
		name, pane := l[0], l[1]
		sid, rec := c.sid(name, pane)
		if sid != "" {
			if _, listed := status[sid]; listed {
				continue
			}
		} else if rec == "" || status[rec] {
			continue
		}
		out = append(out, Closed{Name: name, Role: l[2], Pane: pane, Session: ident(sid, rec)})
	}
	return out, nil
}

// ident is the session a closed agent's marker records: sid, else agents.tsv's rec.
func ident(sid, rec string) string {
	if sid != "" {
		return sid
	}
	return rec
}

// sid is upgrade_sid for name in pane, and agents.tsv's session for name: herdr's session in pane;
// with none, the session a /clear moved agents.tsv's to (its resume command), when that differs from
// agents.tsv's; else "".
func (c *check) sid(name, pane string) (sid, rec string) {
	rec = sessions.Sessions{Store: c.st}.SessionID(c.in.AgentsLog, name)
	if s := c.herdr[pane]; s != "" {
		return s, rec
	}
	if rec == "" {
		return "", rec
	}
	if cur, ok := c.resumed(rec); ok && cur != rec {
		return cur, rec
	}
	return "", rec
}

// resumed is restart_session: the session rec's resume command (<ResumeDir>/<rec>.argv) resumes, when
// its lines are resume_file's shape. Lines are read as bash's read loop reads them: a last one with
// no newline is not read. The script's path is compared as bash spells it, ResumeDir and a slash
// joined as text, never cleaned: a ResumeDir that ends in a slash gives a // that resume_file writes too.
func (c *check) resumed(rec string) (string, bool) {
	base := c.in.ResumeDir + "/" + rec
	data, err := c.st.ReadFile(base + resumeArgv)
	if err != nil {
		return "", false
	}
	a := strings.Split(strings.ReplaceAll(string(data), "\x00", ""), "\n")
	a = a[:len(a)-1]
	if len(a) < resumeLines || a[resumeProgram]+" "+a[resumeProgram+1] != resumePython ||
		a[resumeFile] != base+resumeScript || a[resumeCommand]+" "+a[resumeCommand+1] != resumeClaude || // outcome-scan: ok it reads a resume command's <session>.argv, not events.tsv
		!sessionWord(a[resumeSession]) {
		return "", false
	}
	return a[resumeSession], true
}

// sessionWord reports whether s matches ^[A-Za-z0-9-]+$.
func sessionWord(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !alnum(s[i]) && s[i] != '-' {
			return false
		}
	}
	return true
}

// alnum reports whether b is an ASCII letter or digit.
func alnum(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' }

// missing is upgrade_missing: for each tab record "<pane> <name>" under StateDir, in file and line
// order, its agents.tsv name (recordName), once; kept when it is in Want, its pane is not the lead's,
// its newest agents.tsv line is a Claude one, and the run's list does not hold it. Each is given with
// that line's role and the record's pane. A record file's lines are read as bash's read loop reads
// them: split at spaces and tabs, a last line with no newline not read.
func (c *check) missing(list [][]string) ([]Closed, error) {
	held := map[string]bool{}
	for _, l := range list {
		held[l[0]] = true
	}
	files, err := c.st.Glob(c.in.StateDir, "*")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Closed
	for _, f := range files {
		if !c.st.IsFile(f) {
			continue
		}
		data, err := c.st.ReadFile(f)
		if err != nil {
			continue // bash's cat of a file it cannot read gave no line
		}
		lines := strings.Split(strings.ReplaceAll(string(data), "\x00", ""), "\n")
		for _, line := range lines[:len(lines)-1] {
			w := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
			if len(w) != 2 || !paneID(w[0]) {
				continue
			}
			name := c.recordName(filepath.Base(f), w[1])
			if seen[name] {
				continue
			}
			seen[name] = true
			if c.in.Want != "" && !strings.Contains(c.in.Want, " "+name+" ") || w[0] == c.in.LeadPane {
				continue
			}
			kind, role := c.newest(name)
			if kind != claudeKind || held[name] {
				continue
			}
			sid, rec := c.sid(name, w[0])
			out = append(out, Closed{Name: name, Role: role, Pane: w[0], Session: ident(sid, rec)})
		}
	}
	return out, nil
}

// paneID reports whether s is a herdr pane id: ^[A-Za-z0-9]+:[A-Za-z0-9]+$.
func paneID(s string) bool {
	ws, tab, ok := strings.Cut(s, ":")
	return ok && word(ws) && word(tab)
}

// word reports whether s is one or more ASCII letters and digits.
func word(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !alnum(s[i]) {
			return false
		}
	}
	return true
}

// recordName is upgrade_record_name: the agents.tsv name of a record's name in the tab file label. A
// conductor's record names the conductor of the epic label names (labelConductor); when label ends
// -<digits>, a full tab's next, and agents.tsv has no line for that name, the conductor of label less
// its last -<part>. Any other record's name is cut as agent_name cuts it.
func (c *check) recordName(label, name string) string {
	if name != conductorRecord {
		return agentnames.Cut(name, report.AgentNameMax)
	}
	n := c.labelConductor(label)
	if i := strings.LastIndexByte(label, '-'); i >= 0 && digits(label[i+1:]) && !c.recorded(n) {
		n = c.labelConductor(label[:i])
	}
	return n
}

// digits reports whether s is one or more ASCII digits.
func digits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// labelConductor is upgrade_label_conductor: the backlog conductor's tab takes its name; any other
// tab is its epic's, whose conductor conductor_name names.
func (c *check) labelConductor(label string) string {
	if label == c.in.Backlog || label == backlogEpic {
		return c.in.Backlog
	}
	return agentnames.Cut(conductorPrefix+label, report.AgentNameMax)
}

// recorded reports whether agents.tsv has a 7-field line for name.
func (c *check) recorded(name string) bool {
	for _, f := range c.agents {
		if f[nameField] == name {
			return true
		}
	}
	return false
}

// newest is the kind and role of name's last 7-field agents.tsv line, "" for none.
func (c *check) newest(name string) (kind, role string) {
	for _, f := range c.agents {
		if f[nameField] == name {
			kind, role = f[kindField], f[roleField]
		}
	}
	return kind, role
}

// tsvLines is text's lines split at tabs, as awk -F'\t' reads them: a last line with no newline is
// read too, and an empty one is not. With n above 0, only the lines of n fields.
func tsvLines(text string, n int) [][]string {
	var out [][]string
	for _, l := range strings.Split(text, "\n") {
		if l == "" {
			continue
		}
		f := strings.Split(l, "\t")
		if n > 0 && len(f) != n {
			continue
		}
		out = append(out, f)
	}
	return out
}

// field is v's value under key when v is a JSON object, else nil.
func field(v any, key string) any {
	o, ok := v.(pyjson.Object)
	if !ok {
		return nil
	}
	x, _ := o.Get(key)
	return x
}

// list is v as a JSON list, nil when it is none.
func list(v any) []any {
	l, _ := v.([]any)
	return l
}
