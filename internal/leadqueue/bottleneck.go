package leadqueue

// bottleneck.go is the lead-bottleneck: line that swarm.sh status and next print when the lead does
// the work itself: its session has worked past BottleneckLimit since the last start or hand-off,
// nothing is startable, next's step is not the lead's own work, and an agent sits idle. cmd/swarm/lead_bottleneck.go reads the files and
// hands them in.

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
)

// BottleneckLimit is how long the lead may work with nothing started before the line shows.
const BottleneckLimit = 20 * time.Minute

// bottleneckGap is the longest gap between two of the lead's activity times that counts as work. A
// longer gap is the lead waiting: on the user, a background task or a wake. The lead's last activity
// must also be this recent, or the lead is not working now.
const bottleneckGap = 5 * time.Minute

// BottleneckExit is the line's exit: what the lead does about it, a path in commands/swarm.md's "Where
// each job goes".
const BottleneckExit = "hand the work off by Where each job goes in /swarm-dev:swarm: a one-off story with fix: true or its issue, or a survey agent through swarm.sh agent"

// The events.tsv fields the line reads: time, command and pane, then the outcome and its role=
// field through eventsoutcome.
const (
	bottleneckColTime  = 0
	bottleneckColCmd   = 1
	bottleneckColPane  = 3
	bottleneckLeadStop = "lead-stop" // the lead's Stop hook's line, written at each of its turn ends
	bottleneckRoleKey  = "role"
	bottleneckLeadRole = "lead"
	bottleneckStopped  = "allowed" // a lead-stop outcome whose turn ended; "blocked" goes on working
)

// LeadPane also reads a lead-stop line's target: superseded in a session the lead file marks
// superseded, which cmd/swarm/lead_stop.go writes.
const (
	bottleneckColTarget  = 2
	bottleneckSuperseded = "superseded"
)

// bottleneckStarts are the commands whose ok line starts work for an agent: a builder (story, a
// restart, or an escalate onto the next model), a review agent, a conductor, and a planning pass or
// survey agent (agent), which is the lead's hand-off.
var bottleneckStarts = map[string]bool{
	"story": true, "restart": true, "escalate": true, "review-agent": true, "conduct": true, "agent": true,
}

// bottleneckStartSteps are the steps of next that start something: a fix, an agent for a started
// story, a conductor, a build, or a plan. Any other step (wait, collect, gate, done, escalated,
// release, retro, stage, hld) starts nothing.
var bottleneckStartSteps = map[string]bool{
	"fix-main": true, "no-agent": true, "conduct": true, "resume": true, "story": true,
	"plan-epic": true, "plan-hld": true,
}

// bottleneckLeadSteps are the steps of next that start nothing and are the lead's own work: a retro,
// a release, a stage, an HLD's finish, a collect or an escalated story. The line is quiet while one is
// the step, or while a later line of the step names one as "also: <step>": the retro or release a
// conductor's wait carries (internal/next's waitSay).
var bottleneckLeadSteps = map[string]bool{
	"retro": true, "release": true, "stage": true, "hld": true, "collect": true, "escalated": true,
}

// bottleneckAlso starts a later line of next's step that names one more step.
const bottleneckAlso = "also: "

// The herdr agent states that count as idle: finished, or waiting for a next step.
var bottleneckIdleStates = map[string]bool{"idle": true, "done": true}

// The idle: lines name startable capacity, all but the project's findings offer (`idle: "<project>"`)
// and its indented candidates.
const (
	bottleneckIdlePrefix     = "idle: "
	bottleneckFindingsPrefix = `idle: "`
)

// BottleneckInput is what Bottleneck reads.
type BottleneckInput struct {
	Events string          // events.tsv's text, or its tail with any cut first line dropped
	Agents []byte          // herdr's agent list, as `herdr agent list` prints it
	Own    map[string]bool // this project's pane ids (own_panes)
	Log    []string        // the lead's session log lines, or its tail; nil with none found
	Caller string          // the pane that ran next or status when no agent ran it, else ""
	Step   string          // the step next takes, all its lines: the step, its why and any also: lines
	Idle   []string        // the idle: lines printed with that step
	Now    time.Time
}

// event is one events.tsv line that Bottleneck reads.
type event struct {
	at                               time.Time
	cmd, target, pane, outcome, role string // outcome is without its key=value tail
}

// herdrKeyStatus is herdr's agent status key: idleAgents counts the agents it reads idle or done.
const herdrKeyStatus = "agent_status"

// The other keys read in herdr's agent list.
const (
	herdrKeyPane    = "pane_id"
	herdrKeySession = "agent_session"
	herdrKeyValue   = "value"
)

// herdrAgent is one entry of herdr's agent list, its fields read as strings.
type herdrAgent struct {
	pane, status, session string
}

// LeadPane is the lead's pane: the pane of the newest lead-stop line with role=lead in events, else
// caller, the pane that ran next or status when no agent ran it. With lead_stop = off the hook writes
// no lead-stop line, and the lead is the one that runs next. It is "" with neither. A line whose
// target is exactly superseded is a superseded session's, never the lead's: it is skipped, and when
// the pane held is that line's pane, the pane goes back to caller, so the old lead's lines from before
// the take-over do not hold it while the new lead's first turn runs.
func LeadPane(events, caller string) string {
	pane := caller
	for _, e := range bottleneckEvents(events) {
		if e.cmd != bottleneckLeadStop || e.role != bottleneckLeadRole {
			continue
		}
		if e.target != bottleneckSuperseded {
			pane = e.pane
		} else if e.pane == pane {
			pane = caller
		}
	}
	return pane
}

// LeadSession is the session herdr's agent list names for pane, or "" when no entry has that pane.
func LeadSession(agents []byte, pane string) string {
	if pane == "" {
		return ""
	}
	for _, a := range herdrAgents(agents) {
		if a.pane == pane {
			return a.session
		}
	}
	return ""
}

// Bottleneck is the lead-bottleneck: line, or "" when any of its parts is missing. The parts:
//   - the lead's pane is known (LeadPane), and its turn is under way: its session log's last entry of
//     work does not end its turn, and its newest activity is no lead-stop line that allowed the stop;
//   - since the newest ok start (bottleneckStarts), the lead has worked more than BottleneckLimit:
//     the gaps of bottleneckGap or less between its activity times, and the time since the last one,
//     which must itself be within bottleneckGap. Its activity times are the events.tsv lines its pane
//     wrote and its session log's entries of work (leadLog): no prompt or background notification;
//   - nothing is startable: the step is none of bottleneckStartSteps and no idle: line names capacity;
//   - the lead is not on its own work: the step is none of bottleneckLeadSteps, and no also: line of
//     the step names one;
//   - at least one agent in this project's panes, the lead's aside, is idle or done.
func Bottleneck(in BottleneckInput) string {
	evs := bottleneckEvents(in.Events)
	pane := LeadPane(in.Events, in.Caller)
	from := since(evs)
	logged, ended := leadLog(in.Log, from)
	first, rest, _ := strings.Cut(in.Step, "\n")
	if pane == "" || ended || startable(first, in.Idle) || leadWork(first, rest) {
		return ""
	}
	idle := idleAgents(herdrAgents(in.Agents), in.Own, pane)
	if idle == 0 {
		return ""
	}
	var times []time.Time
	var stopped time.Time // the newest lead-stop line of the lead's whose turn ended
	for _, e := range evs {
		if e.pane == pane && !e.at.Before(from) {
			times = append(times, e.at)
		}
		if e.pane == pane && e.cmd == bottleneckLeadStop && strings.HasPrefix(e.outcome, bottleneckStopped) {
			stopped = e.at
		}
	}
	times = append(times, logged...)
	if !stopped.IsZero() && !slices.ContainsFunc(times, stopped.Before) {
		return "" // nothing since its last turn ended: the lead waits
	}
	worked, ok := workedSince(times, in.Now)
	if !ok || worked <= BottleneckLimit {
		return ""
	}
	agents := "agents"
	if idle == 1 {
		agents = "agent"
	}
	return fmt.Sprintf("lead-bottleneck: the lead has worked %d min since the last start or hand-off; %d %s idle; nothing startable, exit: %s",
		int(worked/time.Minute), idle, agents, BottleneckExit)
}

// since is the time of the newest ok start in evs (bottleneckStarts), or the zero time with none.
func since(evs []event) time.Time {
	var at time.Time
	for _, e := range evs {
		if bottleneckStarts[e.cmd] && strings.HasPrefix(e.outcome, waitsOK) {
			at = e.at
		}
	}
	return at
}

// leadWork reports whether next's step, its first line first and its later lines rest, is the lead's
// own work: the first line's word is one of bottleneckLeadSteps, or a later line is "also: " and one of
// them, as "also: retro v0.49.0: <why>" or "also: release: <why>".
func leadWork(first, rest string) bool {
	if bottleneckLeadSteps[stepWord(first)] {
		return true
	}
	for _, l := range strings.Split(rest, "\n") {
		if also, ok := strings.CutPrefix(l, bottleneckAlso); ok && bottleneckLeadSteps[stepWord(also)] {
			return true
		}
	}
	return false
}

// stepWord is a step line's first word, less a ":" that ends it, as a step with no argument has before
// its why on an also: line.
func stepWord(line string) string {
	word, _, _ := strings.Cut(line, " ")
	return strings.TrimSuffix(word, ":")
}

// startable reports whether next's step, its first line, starts something or an idle: line names startable capacity.
func startable(step string, idle []string) bool {
	if bottleneckStartSteps[stepWord(step)] {
		return true
	}
	for _, l := range idle {
		if strings.HasPrefix(l, bottleneckIdlePrefix) && !strings.HasPrefix(l, bottleneckFindingsPrefix) {
			return true
		}
	}
	return false
}

// idleAgents counts the agents in own's panes, but pane, that herdr reads idle or done.
func idleAgents(agents []herdrAgent, own map[string]bool, pane string) int {
	n := 0
	for _, a := range agents {
		if own[a.pane] && a.pane != pane && bottleneckIdleStates[a.status] {
			n++
		}
	}
	return n
}

// workedSince is the lead's working time over times: the gaps of bottleneckGap or less between them,
// in order, and the time from the last to now. It is false when there is no time, or the last is more
// than bottleneckGap before now: the lead is not working now.
func workedSince(times []time.Time, now time.Time) (time.Duration, bool) {
	if len(times) == 0 {
		return 0, false
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	last := times[len(times)-1]
	if now.Sub(last) > bottleneckGap {
		return 0, false
	}
	worked := max(now.Sub(last), 0)
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap <= bottleneckGap {
			worked += gap
		}
	}
	return worked, true
}

// bottleneckEvents is the lines of events.tsv's text with five fields and a time that parses, in
// file order. Any other line is skipped.
func bottleneckEvents(text string) []event {
	var evs []event
	for _, line := range strings.Split(text, "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) != waitsFields {
			continue
		}
		at, err := time.Parse(time.RFC3339, f[bottleneckColTime])
		if err != nil {
			continue
		}
		evs = append(evs, event{at: at, cmd: f[bottleneckColCmd], target: f[bottleneckColTarget], pane: f[bottleneckColPane],
			outcome: eventsoutcome.Outcome(f), role: eventsoutcome.Fields(f)[bottleneckRoleKey]})
	}
	return evs
}

// herdrAgents is herdr's agent list's entries, each field "" where it is missing or no string. A list
// that is no JSON gives none.
func herdrAgents(list []byte) []herdrAgent {
	var d struct {
		Result struct {
			Agents []map[string]any `json:"agents"`
		} `json:"result"`
	}
	if json.Unmarshal(list, &d) != nil {
		return nil
	}
	var out []herdrAgent
	for _, a := range d.Result.Agents {
		h := herdrAgent{pane: text(a[herdrKeyPane]), status: text(a[herdrKeyStatus])}
		if s, ok := a[herdrKeySession].(map[string]any); ok {
			h.session = text(s[herdrKeyValue])
		}
		out = append(out, h)
	}
	return out
}

// text is v when it is a string, else "".
func text(v any) string {
	s, _ := v.(string)
	return s
}

// The session log values leadLog compares an entry's fields with.
const (
	logAssistant = "assistant"
	logEndTurn   = "end_turn"    // the stop_reason of an assistant message that ended its turn
	logSynthetic = "<synthetic>" // the model of Claude Code's own message, which ends no turn
)

// logEntry is the part of a session log line that leadLog reads.
type logEntry struct {
	Type        string `json:"type"`
	Timestamp   string `json:"timestamp"`
	IsSidechain bool   `json:"isSidechain"`
	Message     struct {
		Model      string `json:"model"`
		StopReason string `json:"stop_reason"`
	} `json:"message"`
}

// leadLog is the times of the session log's entries of work at or after from, and whether the last
// entry of work that is no Task subagent's (isSidechain) ends its turn: an assistant message, not
// Claude Code's synthetic one, with stop_reason end_turn. An entry of work is one sessiontail.OwnWork
// counts: an assistant message that is not synthetic, or a tool's result. A prompt, a background
// task's notification, a compaction, a meta entry and a system entry are not: the session writes some
// of them while idle, and a notification that wakes the lead into work is followed by assistant
// entries. A line that is no JSON object, or has no time that parses, is skipped.
func leadLog(lines []string, from time.Time) (times []time.Time, ended bool) {
	for _, l := range lines {
		if !strings.Contains(l, `"timestamp"`) {
			continue
		}
		d, err := pyjson.Decode([]byte(l))
		if err != nil || !sessiontail.OwnWork(d) {
			continue
		}
		var e logEntry
		if json.Unmarshal([]byte(l), &e) != nil {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
		if err != nil {
			continue
		}
		if !e.IsSidechain {
			ended = e.Type == logAssistant && e.Message.Model != logSynthetic && e.Message.StopReason == logEndTurn
		}
		if !at.Before(from) {
			times = append(times, at)
		}
	}
	return times, ended
}
