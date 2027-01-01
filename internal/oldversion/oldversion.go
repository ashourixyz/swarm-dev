// Package oldversion finds the agents still running an older plugin than the one installed, for
// swarm.sh status. herdr's agent list carries no version, but every events.tsv line ends with its
// writer's version=<v>, and its fourth column is the writer's herdr pane. So an agent's version is the
// version= of the last line swarm.sh wrote from its pane, or the version recorded for it under the
// versions folder (by its start, or by the swarm.sh upgrade that moved it) when that was written later.
// A line a hook wrote is left out of it: with two
// swarm-dev installs enabled, the other install's hooks write from the same pane with their own version.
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
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/plugin"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// manifest is the plugin.json the installed version is read from, relative to the plugin root, as
// swarm.sh version reads it.
const manifest = "/.claude-plugin/plugin.json"

// versionField is the key of an events.tsv line's tail field that names its writer's version.
const versionField = "version"

// The columns of an events.tsv line read before its pane: its time, and the two a hook is told apart
// by, its command and its target.
const (
	timeColumn    = 0
	commandColumn = 1
	targetColumn  = 2
)

// The lines a hook writes, as docs/reference-logs.md gives them: the merge guard's incident, target -
// and outcome one of guardKinds then its form, and the lead's Stop hook's lead-stop line.
const (
	guardCommand    = "incident"
	guardTarget     = "-"
	leadStopCommand = "lead-stop"
)

// guardKinds are the outcome prefixes of the merge guard's incident (hooks/merge-guard.sh's Blocked kinds).
var guardKinds = []string{"merge-blocked: ", "guard-blocked: "}

// paneColumn is the column of an events.tsv line that holds its writer's herdr pane, after the time,
// command and target, and before the outcome and its tail.
const paneColumn = 3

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

// twoInstalls is what a hooks-differ line says after the two versions.
const twoInstalls = ": more than one swarm-dev install may be enabled (claude plugin list)"

// Input is what Lines reads.
type Input struct {
	State    string // STATE_DIR, the tab records of the panes this project opened
	Events   string // EVENTS_LOG, the project's events.tsv
	Versions string // VERSIONS_DIR, one file per agent name: the version it last started on or was moved to
	Home     string // the plugin root, whose plugin.json holds the installed version
	Agents   string // the text of `herdr agent list`
	Log      string // AGENTS_LOG, the agents.tsv that records each agent's Claude session
	Claude   string // the text of `claude agents --json`, "" when that call failed
}

// Lines is one line per agent on an older version than the installed one, sorted by agent name:
// `old version: <agent> on <v> (installed <installed>), exit: swarm.sh upgrade`. After them comes one
// line for each pair of versions where a counted agent's last hook line is on another version than its
// last swarm.sh line, sorted: `hooks on <v>, swarm.sh on <w>: more than one swarm-dev install may be
// enabled (claude plugin list)`. It names no upgrade, which cannot fix it.
//
// An agent's version is its last swarm.sh line's, or the one recorded for it under Versions when that
// line was not logged after the record was written. A hook line not logged after the record is from
// before the agent's start or move, so it is compared with nothing. An agent with no record is read
// from its lines alone.
//
// An agent counts when herdr lists it in a pane this project opened (panes.PaneRecords over State).
// Its name is herdr's, or the tab record's when herdr gives none. A retired agent (retire_agent's
// <name>-done) is left out, as swarm.sh upgrade does not move it. So is one whose Claude session has
// ended (sessions.StateGone, the session agents.tsv records for it, which the Claude list no longer
// holds): status shows it gone, and upgrade skips it as closed. So is an agent with no events.tsv line from its
// pane but hooks', one whose last swarm.sh line has no version=, and one whose version or the installed one is not a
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
	own, hooks, err := lastVersions(st, in.Events, keep)
	if err != nil {
		return nil, err
	}
	type old struct{ name, version string }
	var olds []old
	differ := map[string]bool{}
	for _, r := range records {
		a := agents[r.Pane]
		name := agentName(a, r.Name)
		if name == "" {
			continue
		}
		if retired(name) || gone(st, in, name) {
			continue
		}
		last, found := own[r.Pane]
		v, h := last.version, hooks[r.Pane].version
		if rec, at, ok := recorded(st, in.Versions, name); ok {
			if !last.at.After(at) {
				v = rec
			}
			if !hooks[r.Pane].at.After(at) {
				h = ""
			}
		}
		if found && v != "" && h != "" && h != v {
			differ["hooks on "+h+", swarm.sh on "+v+twoInstalls] = true
		}
		if !found || !older(v, installed) {
			continue
		}
		olds = append(olds, old{name, v})
	}
	sort.SliceStable(olds, func(i, j int) bool { return olds[i].name < olds[j].name })
	out := make([]string, 0, len(olds)+len(differ))
	for _, o := range olds {
		out = append(out, "old version: "+o.name+" on "+o.version+" (installed "+installed+"), exit: "+exit)
	}
	pairs := make([]string, 0, len(differ))
	for l := range differ {
		pairs = append(pairs, l)
	}
	sort.Strings(pairs)
	return append(out, pairs...), nil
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

// recorded is the version in name's file under dir and when it was written, and false when there is no
// such file, or it cannot be read or is empty.
func recorded(st iface.Store, dir, name string) (string, time.Time, bool) {
	file := dir + "/" + name
	info, err := st.Stat(file)
	if err != nil {
		return "", time.Time{}, false
	}
	data, err := st.ReadFile(file)
	v := strings.TrimSpace(string(data))
	return v, info.ModTime(), err == nil && v != ""
}

// logged is what one events.tsv line says of its writer: its version=, "" for none, and its time, to
// the second, the zero time when it cannot be read.
type logged struct {
	version string
	at      time.Time
}

// lastVersions is the last events.tsv line written from each pane in keep: own over the lines swarm.sh wrote, hooks over the lines a hook wrote (hookLine).
// A pane with no such line has no entry in that map. A missing file is no line.
func lastVersions(st iface.Store, path string, keep map[string]bool) (own, hooks map[string]logged, err error) {
	own, hooks = map[string]logged{}, map[string]logged{}
	data, err := st.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return own, hooks, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s could not be read: %w", path, err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) <= paneColumn || !keep[cols[paneColumn]] {
			continue
		}
		last := own
		if hookLine(cols) {
			last = hooks
		}
		at, _ := time.Parse(time.RFC3339, cols[timeColumn])
		last[cols[paneColumn]] = logged{eventsoutcome.Fields(cols)[versionField], at}
	}
	return own, hooks, nil
}

// hookLine reports whether the events.tsv line cols, of more than paneColumn columns, is one a hook
// wrote: a lead-stop line, or an incident on target - whose outcome starts with one of guardKinds.
// swarm.sh writes incident lines too (record_incident, intervene, codex-review), never in those forms.
func hookLine(cols []string) bool {
	if cols[commandColumn] == leadStopCommand {
		return true
	}
	if cols[commandColumn] != guardCommand || cols[targetColumn] != guardTarget {
		return false
	}
	outcome := eventsoutcome.Outcome(cols)
	for _, k := range guardKinds {
		if strings.HasPrefix(outcome, k) {
			return true
		}
	}
	return false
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
