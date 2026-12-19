// Package panes is the Go port of bin/lib/panes.py's pane records and agent state: pane_records,
// herdr_labels, pane_ids, pane_where and agent_state. It reads the tab records swarm-dev keeps for
// the panes it opened, herdr's workspace and tab labels, where a pane sits, and what state its agent
// is in. The binary's _agent-where entry, which swarm.sh where runs, is its first caller.
// tidy's pick of the panes to close (cmd/swarm/tidy_panes.go), which tidy runs in process and the
// _tidy-panes entry runs alone, reads the records and agent state through it too.
//
// It reads herdr's lists as internal/pyjson decodes them, which is how json.loads reads them, and a
// record file's bad UTF-8 as internal/pytext decodes it, which is how errors="replace" reads it. Both
// import only the standard library. panes imports no other rules package, so the packages that read
// sessions and screens can import it with no cycle.
//
// An id or a label counts only as a string, which is what herdr writes. Where panes.py would key on,
// or print, a number or another value that is no string, the Go reads no id and no label.
package panes

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// The states AgentState gives, as panes.py names them.
const (
	Empty   = "EMPTY"   // the pane has no agent: a start that failed
	Working = "working" // in a turn
	Waiting = "WAITING" // waiting for the user, on a prompt or a question
	Idle    = "idle"    // its turn ended, by its session or by herdr
	Retired = "retired" // retire_agent renamed it <name>-done, and herdr has it neither in a turn nor on a prompt
	Unknown = "unknown" // herdr gave no status, or a falsy one such as null or ""
)

// notString is the state of a herdr status that is a JSON value but no string, such as a number. It
// equals no state above. panes.py gives the value itself, which no caller matches either.
const notString = ""

// The session's words that AgentState renames, and herdr's word for an agent on a prompt.
const (
	sessionBusy    = "busy"
	sessionWaiting = "waiting"
	herdrBlocked   = "blocked"
)

// doneSuffix is what retire_agent adds to a retired agent's name, before an optional count.
const doneSuffix = "-done"

// tmpSuffix ends a temp file not yet renamed over its record. PaneRecords skips it.
const tmpSuffix = ".tmp"

// noName is a record's name when its line gives the pane alone.
const noName = "-"

// noLabel is PaneWhere's workspace when herdr gives no label for it.
const noLabel = "-"

// The keys of the ids in herdr's pane, agent, workspace and tab entries.
const (
	workspaceID = "workspace_id"
	tabID       = "tab_id"
	labelKey    = "label"
)

// Record is one pane's tab record.
type Record struct {
	Tab  string // the record file's name: the name swarm-dev gave the pane's tab
	Pane string // herdr's pane id
	Name string // the agent name recorded for the pane, "-" when the line has none
}

// PaneRecords is pane_records: the record of each pane in keep, from the tab record files in the
// folder state, in name order. It skips a dot file, a name that ends .tmp and anything that is not a
// regular file (a symlink to one is read). It keeps a pane's first record. A line's first word is the
// pane and its second the name. The words are what str.split gives after Python's text read: bad
// UTF-8 is U+FFFD (errors="replace"), and \r\n or a lone \r ends a line. state is a folder, never a
// pattern, where panes.py's glob takes a *, ? or [ in it as one. STATE_DIR is <project>/.swarm/state,
// so the two differ only for a project path with one of those in it. The error is a record file that
// could not be read, where panes.py raises.
func PaneRecords(st iface.Store, state string, keep map[string]bool) ([]Record, error) {
	var out []Record
	err := eachRecord(st, state, keep, func(r Record) bool {
		out = append(out, r)
		return true
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// FirstRecord is next(pane_records(state, {pane}), None): the first record of pane, as PaneRecords
// reads it, and whether there is one. Like the Python's generator, it reads no record file after the
// one that holds it, so a later file it cannot read, or one removed meanwhile, is no error.
func FirstRecord(st iface.Store, state, pane string) (rec Record, found bool, err error) {
	err = eachRecord(st, state, map[string]bool{pane: true}, func(r Record) bool {
		rec, found = r, true
		return false
	})
	if err != nil {
		return Record{}, false, err
	}
	return rec, found, nil
}

// eachRecord is pane_records' walk: it calls yield with each record PaneRecords gives, in its order,
// and stops, reading no further file, when yield returns false.
func eachRecord(st iface.Store, state string, keep map[string]bool, yield func(Record) bool) error {
	paths, err := st.Glob(state, "*")
	if err != nil {
		return fmt.Errorf("panes: list %s: %w", state, err)
	}
	seen := map[string]bool{}
	for _, path := range paths {
		if strings.HasSuffix(path, tmpSuffix) || !st.IsFile(path) {
			continue
		}
		data, err := st.ReadFile(path)
		if err != nil {
			return fmt.Errorf("panes: read %s: %w", path, err)
		}
		for _, line := range strings.Split(universal(pytext.DecodeReplace(data)), "\n") {
			f := Fields(line)
			if len(f) == 0 || !keep[f[0]] || seen[f[0]] {
				continue
			}
			seen[f[0]] = true
			name := noName
			if len(f) > 1 {
				name = f[1]
			}
			if !yield(Record{Tab: filepath.Base(path), Pane: f[0], Name: name}) {
				return nil
			}
		}
	}
	return nil
}

// Fields is Python's str.split() with no argument: s cut at each run of what str.isspace takes as
// whitespace. That is Go's unicode.IsSpace and the four separators U+001C to U+001F.
func Fields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f })
}

// universal is text mode's newline translation, which open() adds: \r\n and a lone \r become \n.
func universal(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// HerdrLabels is herdr_labels: each entry's label by its id, from herdr's workspace or tab list as
// read (raw). key names the list under result, and idKey the entry's id. An entry that is no object is
// skipped, and so is one whose id is falsy, or else its label would answer for every pane with no id.
// A label that is missing or no string is "". The map is empty for a list herdr did not give: text
// that is not JSON, or no list under result's key. It is empty too when an entry's id is a list or an
// object that is not empty, where panes.py's dict raises.
func HerdrLabels(raw, key, idKey string) map[string]string {
	labels := map[string]string{}
	v, err := pyjson.Decode([]byte(raw))
	if err != nil {
		return labels
	}
	for _, k := range []string{"result", key} {
		o, ok := v.(pyjson.Object)
		if !ok {
			return labels
		}
		if v, ok = o.Get(k); !ok {
			return labels
		}
	}
	entries, _ := v.([]any) // Python iterates an object's keys or a string's characters, which are no entries
	for _, e := range entries {
		x, ok := e.(pyjson.Object)
		if !ok {
			continue
		}
		id, _ := x.Get(idKey)
		if !truthy(id) {
			continue
		}
		switch id := id.(type) {
		case []any, pyjson.Object:
			return map[string]string{}
		case string:
			label, _ := x.Get(labelKey)
			s, _ := label.(string)
			labels[id] = s
		}
	}
	return labels
}

// PaneIDs is pane_ids: pane's workspace id and tab id. Each comes from the first of entries (its
// entry in herdr's pane list, then its agent list's) that is an object with that id truthy. With none,
// the workspace is the pane id's part before its first colon, and the tab is "". An id that is no
// string is "", where panes.py gives the value itself.
func PaneIDs(pane string, entries []any) (ws, tab string) {
	ws, found := firstID(entries, workspaceID)
	if !found {
		ws, _, _ = strings.Cut(pane, ":")
	}
	tab, _ = firstID(entries, tabID)
	return ws, tab
}

// firstID is key's value in the first of entries that is an object with key truthy, "" when that
// value is no string, and whether any entry had it.
func firstID(entries []any, key string) (string, bool) {
	for _, e := range entries {
		o, ok := e.(pyjson.Object)
		if !ok {
			continue
		}
		if v, _ := o.Get(key); truthy(v) {
			s, _ := v.(string)
			return s, true
		}
	}
	return "", false
}

// Labels is herdr's workspace and tab labels by id, each as HerdrLabels reads its list.
type Labels struct {
	Workspaces, Tabs map[string]string
}

// PaneWhere is pane_where: pane's workspace label and tab label, by PaneIDs over entries. A workspace
// herdr gives no label for is "-". A tab herdr gives no label for, or has no tab list for, is record:
// the name swarm-dev gave the tab, its tab record's. When herdr gave the tab's id, the id follows in
// brackets, `t1 (w1:t3)`, so every view tells swarm-dev's name from herdr's label.
func (l Labels) PaneWhere(pane string, entries []any, record string) (ws, tab string) {
	wsID, tID := PaneIDs(pane, entries)
	ws, tab = l.Workspaces[wsID], l.Tabs[tID]
	if ws == "" {
		ws = noLabel
	}
	if tab == "" {
		tab = record
		if tID != "" {
			tab = record + " (" + tID + ")"
		}
	}
	return ws, tab
}

// Session is what session_state gave for an agent's session: its word, which is busy, waiting, idle,
// unknown or gone.
type Session struct {
	Word string
}

// AgentState is agent_state: the state of the agent a, herdr's entry for it in its agent list, and
// whether the state needs a look. a is nil for a pane with no agent (pyjson decodes herdr's {} as an
// Object that is not nil). s is what its session says, nil for an agent with no session: codex, none
// recorded, or a retired <name>-done.
//
// With no agent the state is Empty. With a session it is the session's word, busy as Working and
// waiting as Waiting. Otherwise herdr's word decides: blocked is Waiting, then working is Working.
// Only after those two does a name that ends -done read Retired, so a retired agent that herdr has on
// a prompt or in a turn is never read as retired. Else it is herdr's word: Unknown when herdr gave
// none, and "" for a status that is no string, such as a number. Empty needs a look, and so do
// herdr's blocked and every session word but busy and idle. No other state from herdr needs one.
func AgentState(a pyjson.Object, name string, s *Session) (state string, look bool) {
	if a == nil {
		return Empty, true
	}
	if s != nil {
		state = s.Word
		switch state {
		case sessionBusy:
			state = Working
		case sessionWaiting:
			state = Waiting
		}
		return state, state != Working && state != Idle
	}
	v, _ := herdrState(a)
	state, isString := v.(string)
	switch {
	case !truthy(v):
		state = Unknown
	case !isString:
		state = notString
	}
	switch {
	case state == herdrBlocked:
		return Waiting, true
	case state == Working:
		return Working, false
	case retiredName(name):
		return Retired, false
	}
	return state, false
}

// herdrState is herdr's agent_status for the agent a, as herdr gave it, and whether a has one. It is
// the one place internal/panes reads it, so a Claude agent's state comes from its session. It folds
// nothing: AgentState folds a falsy status into Unknown, and Listed skips only a missing, null or
// "unknown" one.
func herdrState(a pyjson.Object) (any, bool) {
	return a.Get("agent_status")
}

// retiredName is re.search(r"-done\d*$", name): name ends -done and any digits, at its end or before
// a last newline, where $ matches too. Python's \d is any Unicode decimal digit, as unicode.IsDigit is.
func retiredName(name string) bool {
	if doneEnd(name) {
		return true
	}
	cut, ok := strings.CutSuffix(name, "\n")
	return ok && doneEnd(cut)
}

// doneEnd reports whether s ends -done and any digits.
func doneEnd(s string) bool {
	return strings.HasSuffix(strings.TrimRightFunc(s, unicode.IsDigit), doneSuffix)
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
		return x != 0
	case []any:
		return len(x) > 0
	case pyjson.Object:
		return len(x) > 0
	}
	return true // a BigInt, which is never 0
}
