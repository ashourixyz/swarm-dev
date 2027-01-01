// Package statusagents draws the Agents section of `swarm.sh status`: one row for each of this
// project's panes that herdr still lists, saying what its agent is doing and where it is, with the
// counts line above the rows. It is bin/lib/status_report.py with panes.py's shown_state, pane_text
// and read_skipped, moved to Go.
package statusagents

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/screen"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// ReadSeconds is how long one pane read may take, as panes.py's READ_SECONDS was.
const ReadSeconds = 10.0

// minRead is the least time a read must have left to start, in seconds: one with less left never
// starts and is recorded as skipped.
const minRead = 0.001

// SkipName is how a pane read names itself in the skip file, as status's herdr wrapper names the same
// read, so report_skipped's last line counts both alike.
const SkipName = "herdr agent read"

// AllFlag is the argument that lists every row, the quiet ones too.
const AllFlag = "--all"

// The lines the section prints in place of rows.
const (
	NoList   = "Agents\n  (herdr gave no agent list)\n"
	NoneOpen = "Agents: none open\n"
	AllHint  = "  (swarm.sh status --all lists them all)\n"
)

// The states shown_state adds to panes.AgentState's.
const (
	stateAuth  = "auth"        // an idle Claude agent whose login expired
	stateUsage = "usage-limit" // a pane on Claude Code's usage-limit screen
	stateDone  = "done"        // herdr's own word for an agent that finished
	// stateBetween is a busy Claude session between turns: herdr reads it done or idle, and its log's
	// turn ended with only swarm.sh waits live (bgtasks.Between).
	stateBetween = "between"
)

// The row texts, by state. A state with none is shown as it is, such as working or usage-limit.
const (
	whatEmpty      = "EMPTY: no agent started in this pane; close it"
	whatAuth       = "auth: its login expired; run /login, then /swarm-dev:swarm tells it to resume"
	whatRetired    = "done (retired)"
	whatUnknown    = "unknown"
	whatNoSession  = "unknown: no session state"
	whatGone       = "gone: session ended"
	whatIdle       = "idle: finished, or waiting for its next step"
	whatBetween    = "idle: between turns, only its own swarm.sh wait or watch runs"
	whatWaitingFor = "a question" // what a waiting agent waits on when its session does not say
)

// quietPrefixes are the starts of a quiet row's text: hidden without AllFlag, and counted apart.
var quietPrefixes = []string{"idle", "done"}

// The keys status reads in herdr's lists.
const (
	keyResult = "result"
	keyAgents = "agents"
	keyPanes  = "panes"
	keyPane   = "pane_id"
	keyName   = "name"
)

// Input is what Report reads, as bash's status_report hands it over.
type Input struct {
	State      string          // STATE_DIR, the tab records' folder
	Agents     string          // the text of `herdr agent list`
	Panes      string          // the text of `herdr pane list`
	All        bool            // AllFlag was given
	Log        string          // AGENTS_LOG, agents.tsv
	Projects   string          // CLAUDE_PROJECTS, where the session logs are
	Own        map[string]bool // own_panes' ids; nil when they were not handed over
	Sessions   string          // the text of `claude agents --json`
	HasList    bool            // Sessions was handed over at all
	Workspaces string          // the text of `herdr workspace list`, "" when it failed
	Tabs       string          // the text of `herdr tab list`, "" when it failed
	End        string          // the report's deadline, epoch seconds; "" for none
	SkipFile   string          // where a read cut by the deadline is recorded; "" for nowhere
}

// Deps is what Report runs through: the store for the records, logs and skip file, herdr for the pane
// reads, and the clock the deadline is kept by.
type Deps struct {
	Store  iface.Store
	Runner iface.AgentRunner
	Now    func() time.Time
}

// ErrNoOwn is lists that read with no pane ids handed over, where status_report.py's lookup of
// own_panes' ids raised KeyError.
var ErrNoOwn = errors.New("this project's panes were not handed over")

// ErrNoSessions is a row to draw with no session list handed over, where status_report.py's lookup
// of the session list raised KeyError.
var ErrNoSessions = errors.New("the session list was not handed over")

// ErrNoList is an agent or pane list that is not JSON, or holds no list.
var ErrNoList = errors.New("herdr gave no agent or pane list")

// row is one agent's line: its name, what it is doing and where its pane is.
type row struct {
	name, what, where string
}

// Report is the Agents section, every line ending in a newline. Each of this project's panes that
// herdr's pane list holds gets a row, in panes.PaneRecords' order. A row's state is
// panes.AgentState's, from its Claude session where agents.tsv records one, else from herdr. An idle
// session whose login expired is auth. A working, idle, done or waiting agent's pane is read once:
// on Claude Code's usage-limit dialog it is usage-limit, and so is a working or waiting one whose
// pane waits after that dialog. Without in.All the idle and done rows are only counted. The name
// column is as wide as the longest name shown.
//
// An agent or pane list that is not JSON, or has no result.agents or result.panes, or a pane with no
// pane_id, gives NoList, as status_report.py caught a ValueError or KeyError there. The error is
// where status_report.py raised something else, so status prints no rows: a list whose result, or a
// list under it, has the wrong type; an agent that is no object; a pane that is no object; a pane_id
// that is a list or an object; a tab record that cannot be read; an agent whose name is truthy but no
// string; no pane ids handed over; an agent with no session whose herdr status is no string and whose name is not retired; a
// session log nested too deep, or with a message that is no object; and no session list when there
// is a row. Only on such odd input does the Go differ from the Python: it fails at the row, before
// that row's pane read, where the Python could have read the pane first.
func Report(d Deps, in Input) (string, error) {
	l, err := readLists(d, in)
	if errors.Is(err, ErrNoList) {
		return NoList, nil
	}
	if err != nil {
		return l.shown, err
	}
	labels := panes.Labels{
		Workspaces: panes.HerdrLabels(in.Workspaces, "workspaces", "workspace_id"),
		Tabs:       panes.HerdrLabels(in.Tabs, "tabs", "tab_id"),
	}
	r := newReporter(d, in)
	rows := make([]row, 0, len(l.records))
	for _, rec := range l.records {
		x, err := r.row(rec, l.agents[rec.Pane], l.live[rec.Pane], labels)
		if err != nil {
			return "", err
		}
		rows = append(rows, x)
	}
	return draw(rows, in.All), nil
}

// lists is herdr's agents and panes by pane id, and the records of this project's panes among them.
// shown is what Report prints beside an error.
type lists struct {
	agents, live map[string]pyjson.Object
	records      []panes.Record
	shown        string
}

// readLists reads in's lists and this project's tab records. Its error is ErrNoList for a list that
// Report prints NoList for with no error, else Report's own.
func readLists(d Deps, in Input) (lists, error) {
	l := lists{shown: NoList}
	var ok bool
	var err error
	if l.agents, ok, err = agentMap(in.Agents); err == nil && ok {
		l.live, ok, err = liveMap(in.Panes)
	}
	if err != nil {
		return l, err
	}
	if !ok {
		return l, ErrNoList
	}
	l.shown = ""
	if in.Own == nil {
		return l, ErrNoOwn
	}
	keep := map[string]bool{}
	for p := range in.Own {
		if _, ok := l.live[p]; ok {
			keep[p] = true
		}
	}
	l.records, err = panes.PaneRecords(d.Store, in.State, keep)
	return l, err
}

// reporter draws the rows of one report.
type reporter struct {
	d    Deps
	in   Input
	sess sessions.Sessions
}

// newReporter is the reporter of in over d.
func newReporter(d Deps, in Input) reporter {
	return reporter{d: d, in: in, sess: sessions.Sessions{Store: d.Store, Projects: in.Projects}}
}

// row is the row of the pane rec names, whose agent is a (nil for none) and whose pane-list entry is
// pane.
func (r reporter) row(rec panes.Record, a, pane pyjson.Object, labels panes.Labels) (row, error) {
	name, err := agentName(a, rec)
	if err != nil {
		return row{}, err
	}
	if !r.in.HasList {
		return row{}, ErrNoSessions
	}
	sid := r.sess.SessionID(r.in.Log, name)
	s, hasSession := sessions.SessionState(sid, r.in.Sessions)
	state, err := r.shownState(a, rec.Pane, name, sid, s, hasSession)
	if err != nil {
		return row{}, err
	}
	ws, tab := labels.PaneWhere(rec.Pane, []any{pane, a}, rec.Tab)
	return row{name: name, what: what(state, s, hasSession, name), where: "pane " + rec.Pane + ", workspace " + ws + ", tab " + tab}, nil
}

// agentName is `a.get("name") or recorded`: herdr's name for the agent, or the record's when a is nil
// or herdr's name is missing or falsy in Python. A truthy name that is no string is an error, as
// status_report.py raised on every such row it drew.
func agentName(a pyjson.Object, rec panes.Record) (string, error) {
	if a == nil {
		return rec.Name, nil
	}
	v, _ := a.Get(keyName)
	if s, ok := v.(string); ok || !truthy(v) {
		if s == "" {
			return rec.Name, nil
		}
		return s, nil
	}
	return "", fmt.Errorf("herdr's agent in pane %s has a name that is no string", rec.Pane)
}

// shownState is shown_state: loginState (logins.go), except that a pane on the usage-limit screen is
// usage-limit as Report says.
// A busy session between turns (between) is stateBetween, and its pane is not read.
func (r reporter) shownState(a pyjson.Object, pane, name, sid string, s sessions.State, hasSession bool) (string, error) {
	state, _, err := r.loginState(a, pane, name, sid, s, hasSession)
	if err != nil {
		return "", err
	}
	if state == panes.Working && hasSession && r.between(a, sid) {
		return stateBetween, nil
	}
	switch state {
	case panes.Working, panes.Idle, stateDone, panes.Waiting:
	default:
		return state, nil
	}
	if len(a) == 0 { // a falsy agent, {} included, has its pane never read
		return state, nil
	}
	kind, _ := screen.UsageLimit(r.paneText(pane))
	if kind == screen.UsageDialog || kind != "" && (state == panes.Working || state == panes.Waiting) {
		return stateUsage, nil
	}
	return state, nil
}

// BetweenSkipName is how a between-turns read past the report's deadline names itself in the skip file.
const BetweenSkipName = "between-turns read"

// The keys between reads in herdr's entry for an agent: its status, and the session it names.
const (
	keyStatus  = "agent_status"
	keySession = "agent_session"
	keyValue   = "value"
)

// between reports whether a session Claude Code reads busy is between turns, by bgtasks.Between over
// herdr's status in a and the session's log: the session herdr names for the pane (a /clear moves it),
// else sid, agents.tsv's. One past the report's deadline is not read, and is recorded in the skip file
// as BetweenSkipName. A log that cannot be read, or one Scan raises on, is not between turns.
func (r reporter) between(a pyjson.Object, sid string) bool {
	status, _ := entryText(a, keyStatus)
	if status == "" {
		return false
	}
	if end, ok := deadline(r.in.End); ok && seconds(r.d.Now()) >= end {
		if r.in.SkipFile != "" {
			_ = r.d.Store.AppendLines(r.in.SkipFile, []string{BetweenSkipName})
		}
		return false
	}
	if s, ok := entryText(a, keySession); ok && s != "" {
		sid = s
	}
	lines, ok := r.sess.Log(sid)
	if !ok {
		return false
	}
	yes, err := bgtasks.Between(lines, status, r.d.Runner)
	return err == nil && yes
}

// entryText is a string in herdr's agent entry: its key's value, or for keySession the value under it.
func entryText(a pyjson.Object, key string) (string, bool) {
	v, _ := a.Get(key)
	if key == keySession {
		o, ok := v.(pyjson.Object)
		if !ok {
			return "", false
		}
		v, _ = o.Get(keyValue)
	}
	s, ok := v.(string)
	return s, ok
}

// paneText is pane_text: herdr's read of pane, "" when it fails to start or is cut. Under a deadline
// (in.End) the read takes at most the time left, and one with under minRead left never starts; a read
// cut either way is recorded as SkipName in the skip file. With no deadline, or one that is not a
// number, it takes ReadSeconds and records nothing.
func (r reporter) paneText(pane string) string {
	timeout := ReadSeconds
	end, hasEnd := deadline(r.in.End)
	if hasEnd {
		left := end - seconds(r.d.Now())
		if left < timeout { // a NaN left keeps ReadSeconds, as Python's min(READ_SECONDS, nan) does
			timeout = left
		}
		if timeout < minRead {
			r.skipped()
			return ""
		}
	}
	text, cut, _ := r.d.Runner.ReadPane(pane, time.Duration(timeout*float64(time.Second)))
	if cut {
		if hasEnd {
			r.skipped()
		}
		return ""
	}
	return text // a failed read gives what herdr printed, as subprocess.run's stdout does
}

// skipped is read_skipped: it appends SkipName to the skip file, if there is one. A skip file that
// cannot be written loses the line, as the Python's did.
func (r reporter) skipped() {
	if r.in.SkipFile != "" {
		_ = r.d.Store.AppendLines(r.in.SkipFile, []string{SkipName})
	}
}

// deadline is end as epoch seconds, and whether it is one: Python's float() of it, which takes
// surrounding whitespace, inf and nan.
func deadline(end string) (float64, bool) {
	if end == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(end), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// seconds is t as epoch seconds, as Python's time.time() gives it.
func seconds(t time.Time) float64 {
	return float64(t.UnixNano()) / float64(time.Second)
}

// what is a row's text for state, with what a waiting session waits on, the session's state and
// whether there is one, and the agent's name for the read a waiting row names.
func what(state string, s sessions.State, hasSession bool, name string) string {
	switch state {
	case panes.Empty:
		return whatEmpty
	case stateAuth:
		return whatAuth
	case panes.Waiting:
		why := whatWaitingFor
		if hasSession && s.Why != "" {
			why = s.Why
		}
		return "WAITING on " + why + ": herdr agent read " + name
	case panes.Retired:
		return whatRetired
	case panes.Unknown:
		if hasSession {
			return whatNoSession
		}
		return whatUnknown
	case sessions.StateGone:
		return whatGone
	case panes.Idle, stateDone:
		return whatIdle
	case stateBetween:
		return whatBetween
	}
	return state
}

// draw is the section: the counts line, then each row shown, its name padded to the widest shown,
// then a hint when quiet rows were left out.
func draw(rows []row, all bool) string {
	if len(rows) == 0 {
		return NoneOpen
	}
	var shown []row
	quiet := 0
	for _, x := range rows {
		if isQuiet(x.what) {
			quiet++
			if !all {
				continue
			}
		}
		shown = append(shown, x)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Agents: %d need a look or are working, %d idle or done\n", len(rows)-quiet, quiet)
	width := 0
	for _, x := range shown {
		width = max(width, utf8.RuneCountInString(x.name))
	}
	for _, x := range shown {
		pad := strings.Repeat(" ", width-utf8.RuneCountInString(x.name))
		b.WriteString("  " + x.name + pad + "  " + x.what + "  [" + x.where + "]\n")
	}
	if quiet > 0 && !all {
		b.WriteString(AllHint)
	}
	return b.String()
}

// isQuiet reports whether a row's text is an idle or done one's.
func isQuiet(what string) bool {
	for _, p := range quietPrefixes {
		if strings.HasPrefix(what, p) {
			return true
		}
	}
	return false
}

// agentMap is herdr's agent list keyed by each agent's pane_id, a later agent winning, as
// status_report.py's dict was. An agent whose pane_id is missing or no string keys no pane, since a
// tab record's pane is a string. ok is false where the Python caught the error and printed NoList.
func agentMap(raw string) (map[string]pyjson.Object, bool, error) {
	entries, ok, err := list(raw, "agent", keyAgents)
	if err != nil || !ok {
		return nil, ok, err
	}
	agents := map[string]pyjson.Object{}
	for _, e := range entries {
		a, isObject := e.(pyjson.Object)
		if !isObject {
			return nil, false, errors.New("herdr's agent list holds an agent that is no object")
		}
		id, _ := a.Get(keyPane)
		switch id := id.(type) {
		case string:
			agents[id] = a
		case []any, pyjson.Object:
			return nil, false, errors.New("herdr's agent list holds a " + keyPane + " that is a list or an object")
		}
	}
	return agents, true, nil
}

// liveMap is herdr's pane list keyed by each pane's pane_id, a later pane winning. A pane with no
// pane_id gives ok false, as the Python caught its KeyError and printed NoList.
func liveMap(raw string) (map[string]pyjson.Object, bool, error) {
	entries, ok, err := list(raw, "pane", keyPanes)
	if err != nil || !ok {
		return nil, ok, err
	}
	live := map[string]pyjson.Object{}
	for _, e := range entries {
		p, isObject := e.(pyjson.Object)
		if !isObject {
			return nil, false, errors.New("herdr's pane list holds a pane that is no object")
		}
		id, has := p.Get(keyPane)
		if !has {
			return nil, false, nil
		}
		switch id := id.(type) {
		case string:
			live[id] = p
		case []any, pyjson.Object:
			return nil, false, errors.New("herdr's pane list holds a " + keyPane + " that is a list or an object")
		}
	}
	return live, true, nil
}

// list is the entries under result.<key> in raw, one of herdr's lists, named for errors by what. ok
// is false for text that is not JSON or an object with no such key, which the Python caught. A value
// that is no object where a key is looked up is an error, as Python's TypeError was. The Python
// iterated what it found under the key: a list gives its entries, and an empty object or string
// none. A non-empty object or string gave keys or characters, no entries, and any other value could
// not be iterated, so each of those is an error.
func list(raw, what, key string) ([]any, bool, error) {
	v, err := pyjson.Decode([]byte(raw))
	if errors.Is(err, pyjson.ErrTooDeep) {
		return nil, false, fmt.Errorf("herdr's %s list: %w", what, err)
	}
	if err != nil {
		return nil, false, nil
	}
	for _, k := range []string{keyResult, key} {
		o, isObject := v.(pyjson.Object)
		if !isObject {
			return nil, false, fmt.Errorf("herdr's %s list has no object to hold %s", what, k)
		}
		var has bool
		if v, has = o.Get(k); !has {
			return nil, false, nil
		}
	}
	switch x := v.(type) {
	case []any:
		return x, true, nil
	case pyjson.Object:
		if len(x) == 0 {
			return nil, true, nil
		}
	case string:
		if x == "" {
			return nil, true, nil
		}
	}
	return nil, false, fmt.Errorf("herdr's %s list has no list under %s.%s", what, keyResult, key)
}

// truthy is a decoded JSON value's truth in Python.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int64:
		return x != 0
	case float64:
		return x != 0 // NaN is truthy too
	case []any:
		return len(x) > 0
	case pyjson.Object:
		return len(x) > 0
	}
	return true // a big integer is never 0
}
