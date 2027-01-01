package leadprompt

// prompt.go is wait --lead's prompt: lines, from prompt_lines (with prompt_seen, manual_mark and
// STUCK_RECHECK) in bin/lib/lifecycle.sh: an agent this project opened that sits on a permission
// prompt, a login, an API error, the machine's sleep, an outage or manual mode, each with its exit.

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// promptRecheck is STUCK_RECHECK: how long a pane last found clear goes unread while its key stays
// the same. Manual mode turned on, or a dialog opened at an idle box, needs no turn and no status
// change, so a clear pane is read again once this has passed.
const promptRecheck = 300 * time.Second

// The kinds a read or a record holds.
const (
	promptKindUnread = "unread" // not read this poll: its record keeps its last kind and key
	promptKindClear  = "-"      // a read that found no stop; also a record field's "none"
	promptKindPrompt = "prompt"
	promptKindLogin  = "login"
	promptKindAPI    = "api-error"
	promptKindSleep  = "sleep"
	promptKindOutage = "outage"
	promptKindManual = "manual"
	promptManualPfx  = "manual"        // manual and manual-prompt
	promptKindMPrmpt = "manual-prompt" // a prompt over the manual-mode footer
	promptFootMark   = ":m"            // the classifier's mark: the manual-mode footer shows
	promptCarry      = "carry"         // a row's key for an agent whose record is carried unread
	promptNone       = "-"
)

// The words of the files and the line.
const (
	promptSeenPfx  = "prompt: "
	promptSentSfx  = ".sent" // resend_pass sent Enter in the pane this poll
	promptFailSfx  = ".fail" // resend_pass's read of the pane failed this poll
	promptReadPfx  = "@"     // a read this poll made, numbered from 1, for the classifier
	promptTmpSfx   = ".tmp"
	promptDropSfx  = ".drop"
	promptFooter   = ", and turns manual mode off there"
	promptPaneThen = "herdr pane close "
)

// SleepStop is what lead_sleep_exit (internal/leadstart's SleepExit) takes for a sleep or outage stop.
type SleepStop struct {
	Name     string // the agent
	Stop     string // the time of its newest own work: its key past the status
	ReadFile string // the pane read the stop was found in
	Pane     string
	New      bool   // the stop is new to the lead's queue
	LastKind string // the kind its last record had, - for none
	Kind     string // sleep or outage
}

// Deps is what Lines reads.
type Deps struct {
	Store     iface.Store
	LeadStuck string // LEAD_STUCK: `<agent> <pane> <key> <kind> <read at>[ <prompt since>]` per candidate
	LeadSeen  string // LEAD_SEEN: the queue wait --lead's last poll read
	Manual    string // LEAD_MANUAL: one file per marked builder, holding its session
	ReadsDir  string // LEAD_READS, else LEAD_DIR/reads: resend_pass's reads this poll, and this poll's own
	AgentsOK  bool   // LEAD_AGENTS_OK: the poll read herdr's agent list
	Upgrading bool   // an upgrade holds UPGRADE_PID: its restarts would read as stops
	Token     string // the provider whose token the agents run on, Bedrock or Foundry; "" for a login /login renews
	Backlog   string // conductor_name backlog
	Now       int64  // the poll's time, epoch seconds
	// QuestionMinutes is question_minutes: a prompt waiting this long names its wait, in whole periods.
	QuestionMinutes int64
	// Rows is the candidates, `<agent> TAB <pane> TAB <key>`, oldest read first (internal/stuckrows); an error means the rows could not be read.
	Rows func() ([]string, error)
	// PollPS is poll_ps: it reads the process list, false when it could not.
	PollPS func() bool
	// Busy is resend_busy <name> [backlog]: a swarm.sh command that may deliver name a prompt runs.
	Busy func(name string, backlog bool) bool
	// Waiting is resend_busy <name> "" wait: a swarm.sh wait naming name runs.
	Waiting func(name string) bool
	// ReadPane is `herdr agent read <pane> --source recent-unwrapped`, within RESEND_HERDR_WAIT.
	ReadPane func(pane string) (string, error)
	// PastDeadline is true once LEAD_READ_DEADLINE has passed; nil when none is set.
	PastDeadline func() bool
	// Classify is the classifier of a stop's kind over the read files, one kind a file, in order; a kind
	// it does not give reads as unread.
	Classify func(files []string) []string
	// ManualSlug is manual_slug and is_builder together: the story of a ready story's builder (none
	// for any other agent), and whether name is a builder.
	ManualSlug func(name string) (slug string, builder bool)
	// SessionID is the session agents.tsv's newest line for name records, "" for none.
	SessionID func(name string) string
	// NoAgentExit is no_agent_exit <slug>: the exit that starts the story's builder again.
	NoAgentExit func(slug string) string
	// SleepExit is lead_sleep_exit: whether the stop is new, and the line's exit.
	SleepExit func(SleepStop) (isNew bool, exit string)
}

// promptState is one candidate after the reads: its row, what it was read as and when, and its last
// record's fields, each - when it had none.
type promptState struct {
	name, pane, key, kind, at string
	lkey, lkind, lsince       string
}

// promptRun is one poll's state.
type promptRun struct {
	d     Deps
	files []string
	kinds []string
	stuck strings.Builder
	out   []string
}

// Lines gives the poll's prompt: lines, one for each candidate on a stop:
//
//	prompt: <agent> (<kind>)[ waiting <N> min], exit: <exit>
//
// and rewrites LEAD_STUCK with what each read found. When it cannot check (no agent list, an upgrade
// running, rows, ps or the reads dir that failed) it gives LEAD_SEEN's prompt: lines, so a stop seen
// stays seen. An agent left unread keeps its LEAD_SEEN line.
func Lines(d Deps) []string {
	if !d.AgentsOK || d.Upgrading {
		return promptSeen(d)
	}
	rows, err := d.Rows()
	if err != nil {
		return promptSeen(d)
	}
	if len(rows) == 0 {
		_ = d.Store.Remove(d.LeadStuck)
		return nil
	}
	// With no process list, a delivery or a wait under way cannot be ruled out.
	if !d.PollPS() {
		return promptSeen(d)
	}
	if d.Store.MkdirAll(d.ReadsDir) != nil {
		return promptSeen(d)
	}
	r := &promptRun{d: d}
	states := r.read(rows)
	if len(r.files) > 0 {
		r.kinds = d.Classify(r.files)
	}
	for _, s := range states {
		r.judge(s)
	}
	tmp := d.LeadStuck + promptTmpSfx
	if d.Store.WriteFile(tmp, []byte(r.stuck.String())) == nil {
		_ = d.Store.Rename(tmp, d.LeadStuck)
	}
	return r.out
}

// read decides each candidate's read: none for a carried record or an agent a delivery is under way
// to, none for a pane resend_pass sent Enter in this poll, resend_pass's read or its failure, the
// clear kind kept for a pane found clear under promptRecheck ago with the same key, else a read of
// its own. The poll's first read of its own always goes, past the deadline too: with the oldest read
// first, a poll whose budget went before it read anything (a loaded machine) still moves on by one.
func (r *promptRun) read(rows []string) []promptState {
	d := r.d
	records, _ := d.Store.ReadFile(d.LeadStuck)
	now := strconv.FormatInt(d.Now, 10)
	tried := false
	var states []promptState
	for _, row := range rows {
		name, pane, key := promptRowFields(row)
		lkey, lkind, lat, lsince := promptRecord(records, name, pane)
		s := promptState{name: name, pane: pane, key: key, kind: promptKindUnread, at: lat}
		if s.at == "" {
			s.at = "0"
		}
		text := ""
		base := filepath.Join(d.ReadsDir, pane)
		switch {
		case key == promptCarry || d.Busy(name, name == d.Backlog):
		case promptExists(d.Store, base+promptSentSfx):
		case d.Store.IsFile(base):
			b, _ := d.Store.ReadFile(base)
			text, s.at = strings.TrimRight(string(b), "\n"), now
		case promptExists(d.Store, base+promptFailSfx):
			s.at = now
		case lkey == key && lkind == promptKindClear && d.Now-promptInt(lat) < int64(promptRecheck/time.Second):
			s.kind = promptKindClear
		case !tried || d.PastDeadline == nil || !d.PastDeadline():
			tried, s.at = true, now
			if t, err := d.ReadPane(pane); err == nil {
				text = strings.TrimRight(t, "\n")
			}
		}
		if text != "" {
			f := filepath.Join(d.ReadsDir, promptReadPfx+strconv.Itoa(len(r.files)+1))
			_ = d.Store.WriteFile(f, []byte(text))
			r.files = append(r.files, f)
			s.kind = promptReadPfx + strconv.Itoa(len(r.files))
		}
		s.lkey, s.lkind, s.lsince = promptDash(lkey), promptDash(lkind), promptDash(lsince)
		states = append(states, s)
	}
	return states
}

// judge turns one candidate's read into its record line and, for a stop, its prompt: line.
func (r *promptRun) judge(s promptState) {
	d := r.d
	readf, read, foot := "", false, false
	if n, ok := strings.CutPrefix(s.kind, promptReadPfx); ok {
		readf = filepath.Join(d.ReadsDir, s.kind)
		i, _ := strconv.Atoi(n)
		s.kind = promptKindUnread
		if i >= 1 && i <= len(r.kinds) && r.kinds[i-1] != "" {
			s.kind = r.kinds[i-1]
		}
		read = true
	}
	if k, ok := strings.CutSuffix(s.kind, promptFootMark); ok {
		s.kind, foot = k, true
	}
	// A prompt over the manual-mode footer: manual for a ready story's builder, whose restart clears
	// both; for any other agent a prompt the user answers, turning manual mode off too. A login by
	// token needs the slug too: its exit restarts a ready story's builder.
	slug, builder, footer := "", false, false
	if strings.HasPrefix(s.kind, promptManualPfx) || (s.kind == promptKindLogin && d.Token != "") {
		slug, builder = d.ManualSlug(s.name)
	}
	if s.kind == promptKindMPrmpt {
		if slug != "" {
			s.kind = promptKindManual
		} else {
			s.kind, footer = promptKindPrompt, true
		}
	}
	r.mark(s, slug, read, foot)
	// An api-error, sleep or outage stop a running wait naming the agent hides: that wait is still
	// resuming it. Its record keeps the old key, so the stop it hides is judged against the one before.
	hid := (s.kind == promptKindAPI || s.kind == promptKindSleep || s.kind == promptKindOutage) && d.Waiting(s.name)
	isNew := promptIsNew(s)
	since := promptNone
	if s.kind == promptKindPrompt {
		since = strconv.FormatInt(d.Now, 10)
		if !isNew && s.lkind == promptKindPrompt && promptDigits(s.lsince) {
			since = s.lsince
		}
	}
	r.record(s, hid, since)
	if hid {
		s.kind = promptKindUnread
	}
	if s.kind == promptKindUnread {
		if l, ok := promptSeenFor(d, s.name); ok {
			r.out = append(r.out, l)
		}
		return
	}
	out, ok := r.exit(s, slug, builder, footer, readf, &isNew)
	if !ok {
		return
	}
	if isNew {
		promptDropSeen(d, s.name)
	}
	r.out = append(r.out, promptSeenPfx+s.name+" ("+s.kind+")"+promptWaited(d, since)+", exit: "+out)
}

// mark writes a ready story's builder's manual mark when it is in manual mode, and drops an agent's
// mark when a read this poll found its pane out of manual mode. One not read keeps it.
func (r *promptRun) mark(s promptState, slug string, read, foot bool) {
	d := r.d
	path := filepath.Join(d.Manual, s.name)
	if s.kind == promptKindManual && slug != "" {
		sid := d.SessionID(s.name)
		if sid == "" {
			sid = promptNone
		}
		if d.Store.MkdirAll(d.Manual) == nil {
			_ = d.Store.WriteLine(path, sid)
		}
		return
	}
	if read && !foot && s.kind != promptKindUnread && promptExists(d.Store, path) {
		_ = d.Store.Remove(path)
	}
}

// promptIsNew is true for a new stop: no record for this pane, or a stuck pane read again after a
// turn. A status change alone (done, then idle) is the same stop, and manual mode is no stop.
func promptIsNew(s promptState) bool {
	if s.kind == promptKindManual {
		return false
	}
	if s.lkey == promptNone {
		return true
	}
	switch s.lkind {
	case promptKindPrompt, promptKindLogin, promptKindAPI, promptKindSleep, promptKindOutage, promptKindManual:
		return promptWork(s.key) != promptNone && promptWork(s.lkey) != promptWork(s.key)
	}
	return false
}

// record adds the candidate's LEAD_STUCK line. An agent left unread keeps its last key, kind and
// prompt time, with its read time moved on only when a read was tried; one never read and never
// recorded gets no line. A hidden stop keeps its last key. Only a prompt has the sixth field.
func (r *promptRun) record(s promptState, hid bool, since string) {
	key, kind, sixth := s.key, s.kind, since
	if s.kind == promptKindUnread {
		if s.at == "0" && s.lkey == promptNone {
			return
		}
		key, sixth = s.lkey, s.lsince
		kind = s.lkind
		if rest, ok := strings.CutPrefix(kind, promptNone); ok {
			kind = promptKindUnread + rest
		}
	} else if hid && s.lkey != promptNone {
		key = s.lkey
	}
	r.stuck.WriteString(s.name + "\t" + s.pane + "\t" + key + "\t" + kind + "\t" + s.at)
	if sixth != promptNone {
		r.stuck.WriteString("\t" + sixth)
	}
	r.stuck.WriteString("\n")
}

// exit is the line's exit for a stop of s.kind, false for a kind that gets no line. A sleep or
// outage stop's exit also says whether it is new, which it sets in isNew.
func (r *promptRun) exit(s promptState, slug string, builder, footer bool, readf string, isNew *bool) (string, bool) {
	d := r.d
	switch s.kind {
	case promptKindPrompt:
		if footer {
			return "the user answers it in pane " + s.pane + promptFooter, true
		}
		return "the user answers it in pane " + s.pane, true
	case promptKindLogin:
		return LoginExit(LoginStop{Name: s.name, Pane: s.pane, Token: d.Token, Slug: slug, Builder: builder}, d.NoAgentExit), true
	case promptKindAPI:
		return "herdr agent read " + s.name + ", then tell the user what it shows", true
	case promptKindSleep, promptKindOutage:
		n, out := d.SleepExit(SleepStop{Name: s.name, Stop: promptWork(s.key), ReadFile: readf, Pane: s.pane,
			New: *isNew, LastKind: s.lkind, Kind: s.kind})
		*isNew = n
		return out, true
	case promptKindManual:
		if slug != "" {
			return promptPaneThen + s.pane + " then " + d.NoAgentExit(slug), true
		}
		return "the user turns manual mode off in pane " + s.pane, true
	}
	return "", false
}

// LoginStop is an agent stopped on an expired login: its name and pane, the provider whose token it runs
// on (Deps.Token), and, when there is one, what Deps.ManualSlug says of its name.
type LoginStop struct {
	Name, Pane, Token, Slug string
	Builder                 bool
}

// LoginExit is who clears s and how: a prompt: <agent> (login) line's exit, and status's login: row's.
// /login renews the login of an agent on no token. It renews no token, and a resumed session keeps the
// dead one, so an agent on one gets a fresh session: a ready story's builder by noAgentExit, and any
// other agent by the restart rule. No command starts one for a builder whose story is not ready.
func LoginExit(s LoginStop, noAgentExit func(slug string) string) string {
	switch {
	case s.Token == "":
		return "the user runs /login, then swarm.sh tell " + s.Name + " resume <file>"
	case s.Slug != "":
		return promptPaneThen + s.Pane + " then " + noAgentExit(s.Slug)
	case s.Builder:
		return "tell the user: no login command renews a " + s.Token + " token, and no command starts a fresh session for a builder whose story is not ready"
	}
	return "start " + s.Name + " again by the restart rule in commands/swarm.md, which closes its pane first"
}

// promptWaited is ` waiting <N> min` for a prompt first found question_minutes or more ago, N its
// wait in whole periods of question_minutes, so the line changes, and wakes the lead, once a period.
func promptWaited(d Deps, since string) string {
	if !promptDigits(since) || d.QuestionMinutes <= 0 {
		return ""
	}
	period := d.QuestionMinutes * 60
	waited := d.Now - promptInt(since)
	if waited < period {
		return ""
	}
	return " waiting " + strconv.FormatInt(waited/period*d.QuestionMinutes, 10) + " min"
}

// promptSeen is prompt_seen: LEAD_SEEN's prompt: lines.
func promptSeen(d Deps) []string {
	var out []string
	for _, l := range promptSeenLines(d) {
		if strings.HasPrefix(l, promptSeenPfx) {
			out = append(out, l)
		}
	}
	return out
}

// promptSeenLines is LEAD_SEEN's lines, as awk reads them; none when it cannot be read.
func promptSeenLines(d Deps) []string {
	b, err := d.Store.ReadFile(d.LeadSeen)
	if err != nil || len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// promptSeenFor is LEAD_SEEN's first prompt: line for name.
func promptSeenFor(d Deps, name string) (string, bool) {
	p := promptSeenPfx + name + " ("
	for _, l := range promptSeenLines(d) {
		if strings.HasPrefix(l, p) {
			return l, true
		}
	}
	return "", false
}

// promptDropSeen drops LEAD_SEEN's prompt: line for name, so a new stop wakes the lead even when its
// line reads as the last one did.
func promptDropSeen(d Deps, name string) {
	b, err := d.Store.ReadFile(d.LeadSeen)
	if err != nil {
		return
	}
	p := promptSeenPfx + name + " ("
	var kept strings.Builder
	if len(b) > 0 {
		for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
			if !strings.HasPrefix(l, p) {
				kept.WriteString(l + "\n")
			}
		}
	}
	drop := d.LeadSeen + promptDropSfx
	if d.Store.WriteFile(drop, []byte(kept.String())) == nil {
		_ = d.Store.Rename(drop, d.LeadSeen)
	}
	_ = d.Store.Remove(drop)
}

// promptRowFields splits a candidate row as `IFS=$'\t' read -r name pane key` does: runs of tabs are
// one break, and the key takes the rest.
func promptRowFields(row string) (name, pane, key string) {
	f := promptTabFields(row, 3)
	return f[0], f[1], f[2]
}

// promptRecord is the first LEAD_STUCK line for name in pane, fields 3 to 6 (key, kind, read at,
// prompt since), each "" when missing, read back as bash's tab-split read of them joined does.
func promptRecord(records []byte, name, pane string) (key, kind, at, since string) {
	for _, l := range strings.Split(string(records), "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 2 || f[0] != name || f[1] != pane {
			continue
		}
		for len(f) < 6 {
			f = append(f, "")
		}
		v := promptTabFields(strings.Join(f[2:6], "\t"), 4)
		return v[0], v[1], v[2], v[3]
	}
	return "", "", "", ""
}

// promptTabFields splits s into n fields on tabs as bash's read does with IFS a tab: leading and
// trailing tabs go, a run of tabs is one break, and the last field takes the rest.
func promptTabFields(s string, n int) []string {
	out := make([]string, n)
	s = strings.Trim(s, "\t")
	for i := 0; i < n && s != ""; i++ {
		if i == n-1 {
			out[i] = s
			break
		}
		v, rest, _ := strings.Cut(s, "\t")
		out[i], s = v, strings.TrimLeft(rest, "\t")
	}
	return out
}

// promptWork is a key past its status, `${key#*:}`: the time of the agent's newest own work.
func promptWork(key string) string {
	if _, w, ok := strings.Cut(key, ":"); ok {
		return w
	}
	return key
}

// promptDash is v, or - when v is empty.
func promptDash(v string) string {
	if v == "" {
		return promptNone
	}
	return v
}

// promptDigits is true for a non-empty run of ASCII digits.
func promptDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// promptInt reads a record's time, 0 when it is no number.
func promptInt(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// promptExists is true when path is there, its symlinks followed, as test -e is.
func promptExists(st iface.Store, path string) bool {
	_, err := st.Stat(path)
	return err == nil
}
