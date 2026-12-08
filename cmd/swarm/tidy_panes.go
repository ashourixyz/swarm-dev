package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// tidyPanesArgs is how many arguments _tidy-panes takes: <state> <agents> <panes> <me>.
const tidyPanesArgs = 4

// tidyPanesUsage names _tidy-panes' arguments in its usage line.
const tidyPanesUsage = "_tidy-panes takes <state> <agents> <panes> <me>"

// The reasons tidy gives for a pane it may close, by the agent state that makes it closable.
const (
	tidyReasonEmpty   = "empty: no agent started"
	tidyReasonRetired = "retired"
)

// The keys tidy reads in herdr's agent and pane lists.
const (
	tidyKeyResult = "result"
	tidyKeyAgents = "agents"
	tidyKeyPanes  = "panes"
	tidyKeyPane   = "pane_id"
	tidyKeyName   = "name"
)

func init() {
	// bash's tidy_panes (bin/lib/lifecycle.sh) runs it in place of bin/lib/tidy_panes.py.
	register("_tidy-panes", entry{needsFrame: true, run: tidyPanesEntry})
}

// tidyPane is one pane tidy may close: its id, its agent's name, why it may go, and the tab record
// file that names it.
type tidyPane struct {
	Pane, Name, Reason, Tab string
}

// tidyInput is what tidyPanes reads: the tab records' folder, herdr's two lists as read, the pane
// tidy runs in, and this project's panes as own_panes prints them.
type tidyInput struct {
	State         string          // STATE_DIR
	Agents, Panes string          // the text of `herdr agent list` and `herdr pane list`
	Me            string          // HERDR_PANE_ID, never closed; "" when unset
	Own           map[string]bool // own_panes' ids (ownPanes)
}

// tidyPanesEntry is the _tidy-panes entry, which bash's tidy_panes runs as
// `binary_run _tidy-panes <state> <agents> <panes> <me>`, with own_panes' ids in the variable
// ownPanes reads. It prints tidyPanes' panes one per line, as tidy_panes.py printed them:
// <pane>\t<name>\t<reason>\t<tab>. It writes nothing. Where tidyPanes fails, or the ids were not
// handed over, it prints no pane and exits 1 with one line, so tidy_panes dies with its own line.
// With any other number of arguments it exits exitUsage.
func tidyPanesEntry(c *call) int {
	if len(c.args) != tidyPanesArgs {
		return c.die(exitUsage, tidyPanesUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	own, ok := ownPanes(os.LookupEnv)
	if !ok {
		return c.die(1, "_tidy-panes: "+envOwn+" is not set, so this project's panes are not known")
	}
	in := tidyInput{State: c.args[0], Agents: c.args[1], Panes: c.args[2], Me: c.args[3], Own: own}
	closable, err := tidyPanes(c.store, in)
	if err != nil {
		return c.die(1, "_tidy-panes: "+err.Error())
	}
	var b strings.Builder
	for _, p := range closable {
		b.WriteString(strings.Join([]string{p.Pane, p.Name, p.Reason, p.Tab}, "\t") + "\n")
	}
	if _, err := c.stdout.Write([]byte(b.String())); err != nil {
		return c.die(1, "_tidy-panes: writing the panes: "+err.Error())
	}
	return 0
}

// tidyPanes is the list tidy closes from: each of this project's panes that herdr still lists, the
// pane tidy runs in aside, whose agent is gone (panes.Empty: a start that failed) or retired
// (panes.Retired: retire_agent's <name>-done, in no turn and on no prompt). It is in the order of
// panes.PaneRecords. A pane's name is herdr's name for its agent, or the tab record's when herdr
// gives none. Working, waiting and idle agents, and herdr's done, are never listed.
//
// herdr's state comes from panes.AgentState with no session: retired is a rename in herdr, which no
// session reports, so this is the one caller that reads herdr's word for a Claude agent.
//
// The error is a list tidy_panes.py raised on, so tidy closes nothing: either list not JSON as
// json.loads reads it, with no result.agents or result.panes, or with no list there (an empty
// object or string reads as no entries); an agent that is no object, or whose pane_id is a list or an
// object; a pane that is no object, or has no pane_id, or one that is a list or an object; a tab
// record that could not be read; an agent whose name is truthy but no string, unless herdr has it
// working or blocked; and an agent whose status is a list or an object that is not empty
// (panes.UnhashableStatus), unless its name is retired. Only where the Python went on does the Go
// differ: a list with bytes that are not UTF-8 is not JSON to pyjson.Decode, where tidy_panes.py
// read its argument with surrogateescape.
func tidyPanes(st iface.Store, in tidyInput) ([]tidyPane, error) {
	agents, err := tidyAgents(in.Agents)
	if err != nil {
		return nil, err
	}
	live, err := tidyLive(in.Panes)
	if err != nil {
		return nil, err
	}
	keep := map[string]bool{}
	for p := range in.Own {
		if live[p] && p != in.Me {
			keep[p] = true
		}
	}
	records, err := panes.PaneRecords(st, in.State, keep)
	if err != nil {
		return nil, err
	}
	var out []tidyPane
	for _, r := range records {
		a := agents[r.Pane]
		name, named := tidyAgentName(a, r.Name)
		state, _ := panes.AgentState(a, name, nil)
		if !named && state != panes.Working && state != panes.Waiting {
			return nil, fmt.Errorf("herdr's agent in pane %s has a name that is no string", r.Pane)
		}
		if state != panes.Retired && panes.UnhashableStatus(a) {
			return nil, fmt.Errorf("herdr's agent in pane %s has a status that is a list or an object", r.Pane)
		}
		reason := ""
		switch state {
		case panes.Empty:
			reason = tidyReasonEmpty
		case panes.Retired:
			reason = tidyReasonRetired
		}
		if reason != "" {
			out = append(out, tidyPane{Pane: r.Pane, Name: name, Reason: reason, Tab: r.Tab})
		}
	}
	return out, nil
}

// tidyAgents is herdr's agent list as tidy_panes.py keyed it, by each agent's pane_id: a later agent
// with the same id wins. An agent whose pane_id is missing, or no string, keys no pane, since a tab
// record's pane is a string.
func tidyAgents(raw string) (map[string]pyjson.Object, error) {
	entries, err := tidyList(raw, "agent", tidyKeyAgents)
	if err != nil {
		return nil, err
	}
	agents := map[string]pyjson.Object{}
	for _, e := range entries {
		a, ok := e.(pyjson.Object)
		if !ok {
			return nil, errors.New("herdr's agent list holds an agent that is no object")
		}
		id, _ := a.Get(tidyKeyPane)
		switch id := id.(type) {
		case string:
			agents[id] = a
		case []any, pyjson.Object:
			return nil, errors.New("herdr's agent list holds a " + tidyKeyPane + " that is a list or an object")
		}
	}
	return agents, nil
}

// tidyLive is the pane ids herdr's pane list gives that are strings.
func tidyLive(raw string) (map[string]bool, error) {
	entries, err := tidyList(raw, "pane", tidyKeyPanes)
	if err != nil {
		return nil, err
	}
	live := map[string]bool{}
	for _, e := range entries {
		p, ok := e.(pyjson.Object)
		if !ok {
			return nil, errors.New("herdr's pane list holds a pane that is no object")
		}
		id, ok := p.Get(tidyKeyPane)
		if !ok {
			return nil, errors.New("herdr's pane list holds a pane with no " + tidyKeyPane)
		}
		switch id := id.(type) {
		case string:
			live[id] = true
		case []any, pyjson.Object:
			return nil, errors.New("herdr's pane list holds a " + tidyKeyPane + " that is a list or an object")
		}
	}
	return live, nil
}

// tidyList is the entries under result.<key> in raw, one of herdr's lists, named for errors by what.
// The Python iterated what it found there: a list gives its entries, and an empty object or an empty
// string none. A non-empty object or string gave keys or characters, which are no entries, and any
// other value could not be iterated, so each of those is an error.
func tidyList(raw, what, key string) ([]any, error) {
	v, err := pyjson.Decode([]byte(raw))
	if err != nil {
		return nil, fmt.Errorf("herdr's %s list: %w", what, err)
	}
	for _, k := range []string{tidyKeyResult, key} {
		o, ok := v.(pyjson.Object)
		if !ok {
			return nil, fmt.Errorf("herdr's %s list has no %s.%s", what, tidyKeyResult, key)
		}
		if v, ok = o.Get(k); !ok {
			return nil, fmt.Errorf("herdr's %s list has no %s.%s", what, tidyKeyResult, key)
		}
	}
	switch x := v.(type) {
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
	return nil, fmt.Errorf("herdr's %s list has no list under %s.%s", what, tidyKeyResult, key)
}

// tidyAgentName is tidy_panes.py's `(a or {}).get("name") or recorded`: herdr's name for the agent
// a, or recorded when a is nil or its name is missing or falsy in Python (null, "", false, 0, [] or
// {}). ok is false for a name that is truthy but no string, which the Python passed on as it was.
func tidyAgentName(a pyjson.Object, recorded string) (name string, ok bool) {
	v, _ := a.Get(tidyKeyName)
	truthy := true
	switch x := v.(type) {
	case nil:
		truthy = false
	case string:
		if x != "" {
			return x, true
		}
		truthy = false
	case bool:
		truthy = x
	case int64:
		truthy = x != 0
	case float64:
		truthy = x != 0
	case []any:
		truthy = len(x) > 0
	case pyjson.Object:
		truthy = len(x) > 0
	}
	if truthy {
		return "", false // a BigInt is never 0, so it is truthy too
	}
	return recorded, true
}
