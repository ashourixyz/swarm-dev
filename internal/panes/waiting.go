package panes

import (
	"errors"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The keys WaitingLines reads in herdr's agent list.
const (
	waitingResult = "result"
	waitingAgents = "agents"
	waitingName   = "name"
	waitingPane   = "pane_id"
)

// ErrWaitingList is a herdr agent list WaitingLines cannot read where watch's inline program raised,
// so watch changed nothing on that poll.
var ErrWaitingList = errors.New("herdr's agent list cannot be read")

// SessionLookup gives what an agent's session says, by the agent's name: its word and, for a waiting
// session, what it waits for. It gives nil for an agent herdr answers for (codex, or no session
// recorded).
type SessionLookup func(name string) (s *Session, why string)

// WaitingLines is watch's waiting-agents lines: one "<name> (<why>)" for each agent in list, herdr's
// agent list as `herdr agent list` prints it, that sits in a pane of own and is waiting by AgentState.
// It is "<name>" alone when the agent has no session, or its session gives no reason. They are in
// the list's order. An agent with no name, or a falsy one, is skipped, and so is one in a pane own
// does not hold.
//
// It fails where watch's inline program raised: a list that is not JSON, or has no result.agents;
// agents that is no list (an empty object or string reads as no agents); an agent that is no object;
// a named agent whose pane_id is a list or an object; an agent of own whose name is no string, unless
// herdr has it working; and a line that is not UTF-8 (a lone surrogate from a \u escape), which
// Python's print refused.
func WaitingLines(list []byte, own map[string]bool, lookup SessionLookup) ([]string, error) {
	entries, err := waitingEntries(list)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		a, ok := e.(pyjson.Object)
		if !ok {
			return nil, errors.New("herdr's agent list holds an agent that is no object")
		}
		line, waiting, err := waitingLine(a, own, lookup)
		if err != nil {
			return nil, err
		}
		if waiting {
			out = append(out, line)
		}
	}
	return out, nil
}

// waitingLine is the line for one agent of herdr's list, and whether it has one.
func waitingLine(a pyjson.Object, own map[string]bool, lookup SessionLookup) (string, bool, error) {
	nameValue, _ := a.Get(waitingName)
	if !truthy(nameValue) {
		return "", false, nil
	}
	pane, _ := a.Get(waitingPane)
	switch pane.(type) {
	case []any, pyjson.Object:
		return "", false, errors.New("herdr's agent list holds a " + waitingPane + " that is a list or an object")
	}
	if p, ok := pane.(string); !ok || !own[p] {
		return "", false, nil
	}
	// A name that is no string matches no agents.tsv line, so it has no session, as session_id gave.
	name, isString := nameValue.(string)
	var s *Session
	why := ""
	if isString {
		s, why = lookup(name)
	}
	state, _ := AgentState(a, name, s)
	if !isString {
		if state == Working {
			return "", false, nil
		}
		return "", false, errors.New("herdr's agent list holds an agent of this project whose name is no string")
	}
	if state != Waiting {
		return "", false, nil
	}
	line := name
	if s != nil && why != "" {
		line += " (" + why + ")"
	}
	if !utf8.ValidString(line) {
		return "", false, errors.New("a waiting agent's line is not UTF-8")
	}
	return line, true, nil
}

// waitingEntries is the entries under result.agents in list, as the inline program iterated them.
func waitingEntries(list []byte) ([]any, error) {
	v, err := pyjson.Decode(list)
	if err != nil {
		return nil, errors.Join(ErrWaitingList, err)
	}
	top, ok := v.(pyjson.Object)
	if !ok {
		return nil, errors.Join(ErrWaitingList, errors.New("it is no object"))
	}
	result, ok := top.Get(waitingResult)
	r, isObject := result.(pyjson.Object)
	if !ok || !isObject {
		return nil, errors.Join(ErrWaitingList, errors.New("it has no "+waitingResult+" object"))
	}
	agents, ok := r.Get(waitingAgents)
	if !ok {
		return nil, errors.Join(ErrWaitingList, errors.New("it has no "+waitingResult+"."+waitingAgents))
	}
	switch x := agents.(type) {
	case []any:
		return x, nil
	case pyjson.Object:
		if len(x) == 0 {
			return nil, nil
		}
	case string:
		if x == "" {
			return nil, nil
		}
	}
	// A non-empty object or string gave keys or characters, which have no .get, and any other value
	// cannot be iterated.
	return nil, errors.Join(ErrWaitingList, errors.New("its "+waitingResult+"."+waitingAgents+" is no list"))
}
