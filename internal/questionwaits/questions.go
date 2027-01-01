// Package questionwaits holds question_waits (bin/lib/lifecycle.sh, which it replaced): status's
// question: rows under Waiting on you, one for each agent wait --lead found on a prompt question_minutes
// or more ago that is still stopped there. It is the Go of the function's inline Python, and takes its
// candidate rows from stuckrows.Rows, the rows the prompt: lines read too, so herdr's status
// is read in one place. status's wiring (cmd/swarm/status.go) runs it. Stops gives the same agents, and the
// ones on an expired login, as data and at once, for wait --lead's notification (cmd/swarm/lead_notify.go)
// and the outside check's (cmd/swarm/outside_check.go).
package questionwaits

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
	"github.com/redscaresu/swarm-dev/internal/stuckrows"
)

// Input is what Questions and Stops read. The paths are the caller's, so this package holds no second copy of
// LEAD_STUCK's, LEAD_SEEN's or agents.tsv's place.
type Input struct {
	Store     iface.Store
	Agents    []byte // herdr's agent list, as status read it
	Own       string // this project's pane ids, as own_panes prints them
	Roles     string // CO_WRITER_ROLES: an agent with one of these roles in agents.tsv gets no row
	AgentsLog string // agents.tsv
	Projects  string // Claude Code's projects folder, where each session's log is
	Stuck     string // LEAD_STUCK, the record wait --lead last wrote
	Seen      string // LEAD_SEEN, the lines wait --lead last saw; Stops does not read it
	Minutes   int    // question_minutes; Stops does not read it
}

// The words the lines are made of.
const (
	questionsFormat = "  question: %s waiting %d min, exit: %s"
	questionsInPane = "the user answers it in pane "
	questionsPrompt = "prompt: "
	questionsExit   = ", exit: "
	questionsKeySep = ":"
)

// LEAD_STUCK's line: agent, pane, key, kind and read time, then, for a prompt, the time it was first found.
const (
	questionsStuckFields = 5
	questionsKindField   = 3
	questionsSinceField  = 5
)

// The kinds of Stop, as LEAD_STUCK names them.
const (
	KindPrompt = "prompt" // a question or a permission prompt
	KindLogin  = "login"  // an expired login
)

// errQuestionsNoAgents is an empty agent list: who is still stopped is not known.
var errQuestionsNoAgents = errors.New("questionwaits: no agent list")

// errQuestionsRows is an agent list stuckrows cannot read.
var errQuestionsRows = errors.New("questionwaits: the agent list could not be read")

// secondsPerMinute turns question_minutes and a wait into each other.
const secondsPerMinute = 60

// Questions returns status's question: lines, in LEAD_STUCK's order: one for each prompt line there
// first found Minutes or more ago whose agent and pane stuckrows.Rows still gives with a work key
// (herdr lists it blocked, idle or done in one of Own's panes) and whose work, past the key's status,
// is still the line's: an agent that did work since was answered. A line reads
// `  question: <agent> waiting <N> min, exit: <exit>`, N the whole minutes since and <exit> what the
// agent's newest prompt: line with an exit in LEAD_SEEN names, else that the user answers it in its
// pane. There are none with an empty agent list, an empty or unreadable LEAD_STUCK, or an agent list
// stuckrows cannot read, where the bash's `|| return 0` and `|| true` give none. The error is the
// clock's alone.
func Questions(in Input) ([]string, error) {
	stops, _ := Stops(in)
	if len(stops) == 0 {
		return nil, nil
	}
	now, err := clock.Now()
	if err != nil {
		return nil, fmt.Errorf("questionwaits: %w", err)
	}
	exits := questionsExits(in.Store, in.Seen)
	var out []string
	for _, s := range stops {
		waited := now.Unix() - s.Since.Unix()
		if s.Kind != KindPrompt || s.Since.IsZero() || waited < int64(in.Minutes)*secondsPerMinute {
			continue
		}
		exit, seen := exits[s.Agent]
		if !seen {
			exit = questionsInPane + s.Pane
		}
		out = append(out, fmt.Sprintf(questionsFormat, s.Agent, waited/secondsPerMinute, exit))
	}
	return out, nil
}

// Stop is an agent wait --lead found stopped on something only the user can answer, and that sits there still.
type Stop struct {
	Agent, Pane string
	Kind        string    // KindPrompt or KindLogin
	Since       time.Time // when a prompt was first found; zero for a login, which LEAD_STUCK does not date
}

// Stops is each prompt and login line of LEAD_STUCK, in its order, whose agent still sits at that stop, as
// Questions says, from the moment it was found. An error says a read failed, of LEAD_STUCK, the agent list, agents.tsv or
// an agent's session log, so others may wait too; with no LEAD_STUCK nobody does.
func Stops(in Input) ([]Stop, error) {
	if len(in.Agents) == 0 {
		return nil, errQuestionsNoAgents
	}
	stuck, err := in.Store.ReadFile(in.Stuck)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(stuck) == 0 {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("questionwaits: %w", err)
	}
	live, err := questionsLive(in, stuck)
	var out []Stop
	for _, l := range pytext.Lines(pytext.Text(stuck, pytext.DecodeReplace)) {
		f := strings.Split(strings.TrimRight(l, "\n"), "\t")
		if len(f) < questionsStuckFields || f[questionsKindField] != KindPrompt && f[questionsKindField] != KindLogin {
			continue
		}
		if work, listed := live[[2]string{f[0], f[1]}]; !listed || work != questionsAfterSep(f[2]) {
			continue
		}
		s := Stop{Agent: f[0], Pane: f[1], Kind: f[questionsKindField]}
		if s.Kind == KindPrompt && len(f) == questionsSinceField+1 {
			s.Since = questionsSince(f[questionsSinceField])
		}
		out = append(out, s)
	}
	return out, err
}

// questionsLive is each agent and pane stuckrows.Rows keys by its stop, with its work: the key past
// its status. A carry row, which has no status, is left out. The error is a read that failed: of the agent
// list, which leaves no agent, or of agents.tsv or a session log, which counts as no work, as the prompt:
// lines' read does.
func questionsLive(in Input, stuck []byte) (map[[2]string]string, error) {
	var failed error
	log, err := in.Store.ReadFile(in.AgentsLog)
	if err != nil {
		log = nil
		if !errors.Is(err, fs.ErrNotExist) {
			failed = fmt.Errorf("questionwaits: %w", err)
		}
	}
	rows, err := stuckrows.Rows(stuckrows.Input{
		Agents: in.Agents, Own: in.Own, Roles: in.Roles, AgentsLog: log, Stuck: stuck,
		Work: func(session string) (int64, bool) {
			path := report.Logs{Store: in.Store}.SessionLog(in.Projects, session, "")
			if path == "" {
				return 0, false
			}
			t, ok, err := sessiontail.LastWork(in.Store, path)
			if err != nil {
				failed = fmt.Errorf("questionwaits: %w", err)
			}
			return t, ok && err == nil
		},
	})
	if err != nil {
		return nil, errQuestionsRows
	}
	live := map[[2]string]string{}
	for _, r := range rows {
		f := strings.Split(r, "\t")
		if len(f) == 3 && strings.Contains(f[2], questionsKeySep) {
			live[[2]string{f[0], f[1]}] = questionsAfterSep(f[2])
		}
	}
	return live, failed
}

// questionsExits is the exit each agent's last prompt: line in seen names, the text after its first
// ", exit: ", by the agent the line starts with. A seen file that cannot be read has none.
func questionsExits(store iface.Store, seen string) map[string]string {
	exits := map[string]string{}
	data, err := store.ReadFile(seen)
	if err != nil {
		return exits
	}
	for _, l := range pytext.Lines(pytext.Text(data, pytext.DecodeReplace)) {
		l = strings.TrimRight(l, "\n")
		rest, isPrompt := strings.CutPrefix(l, questionsPrompt)
		if !isPrompt || !strings.Contains(l, questionsExit) {
			continue
		}
		name, _, _ := strings.Cut(rest, " ")
		_, exits[name], _ = strings.Cut(l, questionsExit)
	}
	return exits
}

// questionsSince is the time since names, the record's epoch second: ASCII digits alone, as prompt_lines writes
// it from date +%s. Any other text, and digits past an int64, which Python reads as a time far ahead, give the
// zero time.
func questionsSince(since string) time.Time {
	if since == "" || strings.Trim(since, "0123456789") != "" {
		return time.Time{}
	}
	t, err := strconv.ParseInt(since, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(t, 0)
}

// questionsAfterSep is key past its first ":", or all of key with none, as Python's
// key.split(":", 1)[-1] gives it.
func questionsAfterSep(key string) string {
	_, after, found := strings.Cut(key, questionsKeySep)
	if !found {
		return key
	}
	return after
}
