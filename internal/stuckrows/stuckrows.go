// Package stuckrows holds the row program of prompt_lines (bin/lib/lifecycle.sh): from herdr's agent
// list, agents.tsv and the lead's stuck record, it picks the agents whose pane wait --lead may read for
// a prompt: line this poll, each with its key, oldest read first. It is the Go copy of the program's
// inline Python, which cmd/swarm's _stuck-rows entry runs in its place. It reads only what the entry
// hands it, and the entry gives it each session's newest own work through Input.Work.
package stuckrows

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// ErrList is an agent list the program fails on: not JSON, not shaped as herdr's list, or holding a
// value the program's comparisons raise on.
var ErrList = errors.New("stuckrows: the agent list is not herdr's JSON")

// Input is what the row program reads.
type Input struct {
	Agents    []byte // herdr's agent list, the program's stdin
	Own       string // this project's pane ids, as own_panes prints them, split on whitespace
	Roles     string // CO_WRITER_ROLES: an agent whose agents.tsv role is one of these is skipped
	AgentsLog []byte // agents.tsv; nil for a file that could not be read, which is none
	Stuck     []byte // LEAD_STUCK, the last poll's record; nil for a file that could not be read
	// Work is the epoch second of the newest own-work entry in session's main log, as last_work gives
	// it, and true; false with no log, no such entry or a read that failed.
	Work func(session string) (int64, bool)
}

// The statuses whose agent may be stopped on a prompt, and so has its pane read.
var stopped = []string{"blocked", "idle", "done"}

// The program's checks on a name and a pane, and the -done<n> a retired agent's name ends with. Go's
// regexp has no lookahead and its [a-z] is ASCII, as Python's is in these patterns.
var (
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	paneRe    = regexp.MustCompile(`^[A-Za-z0-9]+:[A-Za-z0-9]+$`)
	retiredRe = regexp.MustCompile(`-done[0-9]*$`)
)

// The keys a row ends with: carry for a working agent whose last read found manual mode, else
// <status>:<work>, with noWork for a session with no own work found.
const (
	carryKey   = "carry"
	manualKind = "manual"
	noWork     = "-"
	keySep     = ":"
)

// agents.tsv's line, as the program reads it: role and name, and the session in its last field.
const (
	agentsFields = 7
	roleField    = 1
	nameField    = 2
	sessionField = 6
)

// LEAD_STUCK's line: agent, pane, key, kind, read time, and a sixth field for a prompt.
const (
	stuckMinFields = 5
	stuckMaxFields = 6
	stuckKind      = 3
	stuckRead      = 4
)

// readRecord is one LEAD_STUCK line as the program keeps it: when the pane was last read, its digits
// with no leading zero ("" for 0, never read), and the kind that read found.
type readRecord struct {
	at, kind string
}

// row is one candidate: its read time, then the line the program prints.
type row struct {
	at                string
	name, pane, value string
}

// Rows returns the lines the program prints, each `<name>\t<pane>\t<key>`, oldest read first and in
// herdr's order on a tie. A candidate is an agent herdr lists in one of Own's panes, whose name
// matches [a-z][a-z0-9_-]* and does not end -done<n>, whose pane matches [A-Za-z0-9]+:[A-Za-z0-9]+.
// One herdr gives blocked, idle or done is a row unless its agents.tsv role is in Roles, keyed
// <status>:<work>, work from its session's main log alone: a Task subagent still at work would move
// the key every poll while the agent sits at one stop. One with any other status is a carry row
// when its last read found manual mode, so its record and line are kept. On an error, the program's
// failure as a whole, it returns no rows.
func Rows(in Input) ([]string, error) {
	items, err := agentItems(in.Agents)
	if err != nil {
		return nil, err
	}
	own, skip := pyFields(in.Own), pyFields(in.Roles)
	agents := agentsLog(in.AgentsLog)
	read := stuckRecords(in.Stuck)
	var rows []row
	for _, item := range items {
		a, isObject := item.(pyjson.Object)
		if !isObject {
			return nil, fmt.Errorf("%w: an agent that is not an object", ErrList)
		}
		name, pane, ok, err := candidate(a, own)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		last := read[[2]string{name, pane}]
		status, isStopped := listedStatus(a)
		if !isStopped {
			if last.kind == manualKind {
				rows = append(rows, row{last.at, name, pane, carryKey})
			}
			continue
		}
		rec := agents[name]
		if slices.Contains(skip, rec[0]) {
			continue
		}
		rows = append(rows, row{last.at, name, pane, status + keySep + work(in.Work, rec[1])})
	}
	slices.SortStableFunc(rows, func(x, y row) int { return compareDigits(x.at, y.at) })
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.name+"\t"+r.pane+"\t"+r.value)
	}
	return out, nil
}

// candidate is agent a's name and pane, and true when the program goes on with it: herdr lists it in
// one of own's panes, with a name and a pane of the program's form and a name that is not retired.
// The error is where the program raises: a pane_id that is a list or an object (`p not in own`
// hashes it), or, in one of own's panes, a truthy name that is no string (re.fullmatch takes none).
func candidate(a pyjson.Object, own []string) (name, pane string, ok bool, err error) {
	p, _ := a.Get("pane_id")
	if !hashable(p) {
		return "", "", false, fmt.Errorf("%w: a pane_id that is a list or an object", ErrList)
	}
	pane, isString := p.(string)
	if !isString || !slices.Contains(own, pane) {
		return "", "", false, nil
	}
	// a.get("name") or "": a falsy name of any type is the empty name, which the check refuses.
	n, _ := a.Get("name")
	if truthy(n) {
		if name, isString = n.(string); !isString {
			return "", "", false, fmt.Errorf("%w: a name that is no string", ErrList)
		}
	}
	return name, pane, nameRe.MatchString(name) && paneRe.MatchString(pane) && !retiredRe.MatchString(name), nil
}

// listedStatus is herdr's status for agent a, and true when it is blocked, idle or done, the statuses
// that pick a pane to read. The pane, never this status, decides whether the agent is stuck.
func listedStatus(a pyjson.Object) (string, bool) {
	v, _ := a.Get("agent_status")
	s, isString := v.(string)
	return s, isString && slices.Contains(stopped, s)
}

// work is session's newest own work as the key holds it: its epoch second, or noWork with no log or
// no such entry, and for an epoch of 0, which Python's `last_work(path) or "-"` takes as none.
func work(newest func(string) (int64, bool), session string) string {
	t, ok := newest(session)
	if !ok || t == 0 {
		return noWork
	}
	return strconv.FormatInt(t, 10)
}

// agentsLog is each agent's role and session, from its last 7-field line in agents.tsv, read as Python's
// text mode reads it with errors="replace".
func agentsLog(data []byte) map[string][2]string {
	out := map[string][2]string{}
	for _, f := range textRows(data) {
		if len(f) == agentsFields {
			out[f[nameField]] = [2]string{f[roleField], f[sessionField]}
		}
	}
	return out
}

// stuckRecords is each agent and pane's last read, from LEAD_STUCK's 5- and 6-field lines whose read
// time is all digits, the last such line of a pair winning. prompt_lines writes the time from
// `date +%s` or the line it had, so only ASCII digits ever reach it; a line with any other read time
// is passed over, where Python would read other Unicode decimal digits as a number.
func stuckRecords(data []byte) map[[2]string]readRecord {
	out := map[[2]string]readRecord{}
	for _, f := range textRows(data) {
		if len(f) < stuckMinFields || len(f) > stuckMaxFields || !asciiDigits(f[stuckRead]) { // outcome-scan: ok .swarm/lead/stuck's read time, not events.tsv
			continue
		}
		out[[2]string{f[0], f[1]}] = readRecord{strings.TrimLeft(f[stuckRead], "0"), f[stuckKind]} // outcome-scan: ok .swarm/lead/stuck's read time, not events.tsv
	}
	return out
}

// textRows is data's lines as `for l in open(path, encoding="utf-8", errors="replace")` yields them,
// each split on tabs once its "\n" is cut.
func textRows(data []byte) [][]string {
	var out [][]string
	for _, l := range pytext.Lines(pytext.Text(data, pytext.DecodeReplace)) {
		out = append(out, strings.Split(strings.TrimRight(l, "\n"), "\t"))
	}
	return out
}

// asciiDigits reports whether s is a non-empty run of 0 to 9.
func asciiDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// compareDigits orders two whole numbers written as digits with no leading zero, "" being 0, by value,
// so a read time past int64 sorts as Python's int does.
func compareDigits(x, y string) int {
	if c := cmp.Compare(len(x), len(y)); c != 0 {
		return c
	}
	return strings.Compare(x, y)
}

// agentItems returns the list under result.agents, as json.loads(...)["result"]["agents"] and a for loop
// over it read it: an empty object or string is no agents, and any other value that is not a list fails.
func agentItems(data []byte) ([]any, error) {
	v, err := pyjson.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrList, err)
	}
	for _, key := range []string{"result", "agents"} {
		o, isObject := v.(pyjson.Object)
		if !isObject {
			return nil, fmt.Errorf("%w: no object holds %s", ErrList, key)
		}
		if v, isObject = o.Get(key); !isObject {
			return nil, fmt.Errorf("%w: no %s", ErrList, key)
		}
	}
	switch a := v.(type) {
	case []any:
		return a, nil
	case pyjson.Object:
		if len(a) == 0 {
			return nil, nil
		}
	case string:
		if a == "" {
			return nil, nil
		}
	}
	return nil, fmt.Errorf("%w: agents is not a list", ErrList)
}

// pyFields is s split as Python's str.split() splits it, on runs of whitespace.
func pyFields(s string) []string {
	return strings.FieldsFunc(s, pySpace)
}

// pySpace is Python's str.isspace for one character: Unicode's White_Space, as unicode.IsSpace has it,
// and the four separators U+001C to U+001F, which Python counts by their bidirectional class.
func pySpace(r rune) bool {
	return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f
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

// hashable is whether Python can look a decoded JSON value up in a set.
func hashable(v any) bool {
	switch v.(type) {
	case []any, pyjson.Object:
		return false
	}
	return true
}
