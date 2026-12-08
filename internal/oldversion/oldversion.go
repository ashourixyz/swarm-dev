// Package oldversion finds the agents still running an older plugin than the one installed, for
// swarm.sh status. herdr's agent list carries no version, but every events.tsv line ends with its
// writer's version=<v>, and its fourth column is the writer's herdr pane. So an agent's version is the
// version= of the last line written from its pane.
//
// It reads through the store and starts nothing. The binary's _old-version entry
// (cmd/swarm/old_version.go) is its caller.
package oldversion

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/plugin"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// manifest is the plugin.json the installed version is read from, relative to the plugin root, as
// swarm.sh version reads it.
const manifest = "/.claude-plugin/plugin.json"

// versionKey starts the field of an events.tsv line's tail that names its writer's version.
const versionKey = "version="

// The columns of an events.tsv line: time, command, target, pane, then the outcome and its tail.
const (
	paneColumn    = 3
	outcomeColumn = 4
)

// The keys read in herdr's agent list.
const (
	keyResult = "result"
	keyAgents = "agents"
	keyPane   = "pane_id"
	keyName   = "name"
)

// noName is a tab record's name when its line gives the pane alone (panes.Record).
const noName = "-"

// doneSuffix is what retire_agent adds to a retired agent's name, before an optional count.
const doneSuffix = "-done"

// digits is what a version's part is made of.
const digits = "0123456789"

// exit is the command each line names to move the agent.
const exit = "swarm.sh upgrade"

// Input is what Lines reads.
type Input struct {
	State  string // STATE_DIR, the tab records of the panes this project opened
	Events string // EVENTS_LOG, the project's events.tsv
	Home   string // the plugin root, whose plugin.json holds the installed version
	Agents string // the text of `herdr agent list`
	Log    string // AGENTS_LOG, the agents.tsv that records each agent's Claude session
	Claude string // the text of `claude agents --json`, "" when that call failed
}

// Lines is one line per agent on an older version than the installed one, sorted by agent name:
// `old version: <agent> on <v> (installed <installed>), exit: swarm.sh upgrade`.
//
// An agent counts when herdr lists it in a pane this project opened (panes.PaneRecords over State).
// Its name is herdr's, or the tab record's when herdr gives none. A retired agent (retire_agent's
// <name>-done) is left out, as swarm.sh upgrade does not move it. So is one whose Claude session has
// ended (sessions.StateGone, the session agents.tsv records for it, which the Claude list no longer
// holds): status shows it gone, and upgrade skips it as closed. So is an agent with no events.tsv line from its
// pane, one whose last line has no version=, and one whose version or the installed one is not a
// dotted run of numbers: its age is not known, so it is not guessed. A missing events.tsv is no line
// for any agent.
//
// An agent list that is not JSON, or has no list at result.agents, gives no line and no error: status
// already says herdr gave no agent list. The error is a plugin.json with no version, an events.tsv or
// tab record that could not be read.
func Lines(st iface.Store, in Input) ([]string, error) {
	agents := listed(in.Agents)
	if len(agents) == 0 {
		return nil, nil
	}
	raw, err := st.ReadFile(in.Home + manifest)
	if err != nil {
		return nil, fmt.Errorf("the installed version could not be read: %w", err)
	}
	installed, ok := plugin.Version(raw)
	if !ok {
		return nil, errors.New("the installed version could not be read: " + in.Home + manifest + " names none")
	}
	keep := map[string]bool{}
	for p := range agents {
		keep[p] = true
	}
	records, err := panes.PaneRecords(st, in.State, keep)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, nil
	}
	last, err := lastVersions(st, in.Events, keep)
	if err != nil {
		return nil, err
	}
	type old struct{ name, version string }
	var olds []old
	for _, r := range records {
		a := agents[r.Pane]
		name := agentName(a, r.Name)
		if name == "" {
			continue
		}
		if retired(name) || gone(st, in, name) {
			continue
		}
		v, found := last[r.Pane]
		if !found || !older(v, installed) {
			continue
		}
		olds = append(olds, old{name, v})
	}
	sort.SliceStable(olds, func(i, j int) bool { return olds[i].name < olds[j].name })
	out := make([]string, 0, len(olds))
	for _, o := range olds {
		out = append(out, "old version: "+o.name+" on "+o.version+" (installed "+installed+"), exit: "+exit)
	}
	return out, nil
}

// listed is herdr's agents keyed by their pane, from the text of its agent list. An entry that is no
// object, or whose pane_id is no string, keys no pane; a later agent in the same pane wins. A list
// that is not JSON, or has none at result.agents, is no agent.
func listed(raw string) map[string]pyjson.Object {
	v, err := pyjson.Decode([]byte(raw))
	if err != nil {
		return nil
	}
	top, _ := v.(pyjson.Object)
	res, _ := top.Get(keyResult)
	resObj, _ := res.(pyjson.Object)
	list, _ := resObj.Get(keyAgents)
	entries, _ := list.([]any)
	agents := map[string]pyjson.Object{}
	for _, e := range entries {
		a, ok := e.(pyjson.Object)
		if !ok {
			continue
		}
		if p, ok := a.Get(keyPane); ok {
			if pane, ok := p.(string); ok && pane != "" {
				agents[pane] = a
			}
		}
	}
	return agents
}

// agentName is herdr's name for the agent a, or the tab record's name when herdr gives none that is a
// string; "" when neither names it.
func agentName(a pyjson.Object, record string) string {
	if v, ok := a.Get(keyName); ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	if record == noName {
		return ""
	}
	return record
}

// retired reports whether name is a retired agent's: it ends -done and any digits, as panes reads
// a retired name.
func retired(name string) bool {
	return strings.HasSuffix(strings.TrimRight(name, digits), doneSuffix)
}

// gone reports whether name's Claude session has ended, as status reads it: an agent with no session
// recorded (a codex agent) is not gone, and neither is one when the Claude list could not be read.
func gone(st iface.Store, in Input, name string) bool {
	sid := sessions.Sessions{Store: st}.SessionID(in.Log, name)
	s, ok := sessions.SessionState(sid, in.Claude)
	return ok && s.Status == sessions.StateGone
}

// lastVersions is the version= of the last events.tsv line written from each pane in keep, "" for a
// last line with none. A pane with no line has no entry. A missing file is no line.
func lastVersions(st iface.Store, path string, keep map[string]bool) (map[string]string, error) {
	data, err := st.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s could not be read: %w", path, err)
	}
	last := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) <= outcomeColumn || !keep[cols[paneColumn]] {
			continue
		}
		last[cols[paneColumn]] = lineVersion(cols[outcomeColumn])
	}
	return last, nil
}

// lineVersion is the version= value in an outcome column's key=value tail, after events.Sep; "" when
// the tail has none.
func lineVersion(outcome string) string {
	_, tail, found := strings.Cut(outcome, events.Sep)
	if !found {
		return ""
	}
	v := ""
	for _, f := range strings.Fields(tail) {
		if rest, ok := strings.CutPrefix(f, versionKey); ok {
			v = rest
		}
	}
	return v
}

// older reports whether v is a lower version than installed, both dotted runs of numbers compared
// part by part, a missing part as 0. It is false when either is not one.
func older(v, installed string) bool {
	a, okA := parts(v)
	b, okB := parts(installed)
	if !okA || !okB {
		return false
	}
	for i := 0; i < len(a) || i < len(b); i++ {
		x, y := at(a, i), at(b, i)
		if x != y {
			return x < y
		}
	}
	return false
}

// parts is v's dotted numbers, and false when v is empty or any part is not a whole number.
func parts(v string) ([]int, bool) {
	if v == "" {
		return nil, false
	}
	fields := strings.Split(v, ".")
	out := make([]int, 0, len(fields))
	for _, f := range fields {
		if f == "" || strings.Trim(f, digits) != "" {
			return nil, false
		}
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// at is p[i], or 0 past its end.
func at(p []int, i int) int {
	if i < len(p) {
		return p[i]
	}
	return 0
}
