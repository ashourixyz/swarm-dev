package main

import (
	"errors"
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The lines where (where.go) dies with when whereFind names no agent.
const (
	whereNotJSON = "herdr gave an agent list that is not JSON"
	whereNoAgent = "herdr lists no agent called %s in this project's panes"
)

// whereNoRecord is the tab record's name when no record in the state dir holds the pane.
const whereNoRecord = "-"

// The keys of herdr's lists and entries that where reads.
const (
	whereResult = "result"
	whereAgents = "agents"
	wherePanes  = "panes"
	whereName   = "name"
	wherePaneID = "pane_id"
)

// whereFind is the entry of agentList, herdr's agent list as read, for the agent called name whose
// pane is one of own: the entry, or the line where dies with when the list is not JSON or
// names no such agent. The error is for an agent list whose agents are no list of objects, where the
// Python raised.
func whereFind(agentList, name string, own []string) (pyjson.Object, string, error) {
	agents, ok := herdrList(agentList, whereAgents)
	if !ok {
		return nil, whereNotJSON, nil
	}
	owned := map[string]bool{}
	for _, p := range own {
		owned[p] = true
	}
	a, ok := whereAgent(agents, name, owned)
	if !ok {
		return nil, "", errors.New("herdr's agent list holds agents that are no list of objects")
	}
	if a == nil {
		return nil, fmt.Sprintf(whereNoAgent, name), nil
	}
	return a, "", nil
}

// whereRecord is the name of the first tab record in state that holds a's pane, whereNoRecord for none.
// The error is for a tab record it cannot read.
func whereRecord(c *call, state string, a pyjson.Object) (string, error) {
	rec, found, err := panes.FirstRecord(c.store, state, wherePane(a))
	if err != nil || !found {
		return whereNoRecord, err
	}
	return rec.Tab, nil
}

// whereLabels is a's pane and its workspace and tab labels, panes.PaneWhere's over the pane's entry in
// paneList and a, with herdr's workspace and tab labels from wsList and tabs and record, the name of
// the tab record that holds the pane.
func whereLabels(a pyjson.Object, record, paneList, wsList, tabs string) (pane, ws, tab string) {
	pane = wherePane(a)
	labels := panes.Labels{
		Workspaces: panes.HerdrLabels(wsList, "workspaces", "workspace_id"),
		Tabs:       panes.HerdrLabels(tabs, "tabs", "tab_id"),
	}
	ws, tab = labels.PaneWhere(pane, []any{livePane(paneList, pane), a}, record)
	return pane, ws, tab
}

// wherePane is a's pane_id, which whereAgent matched among own's strings.
func wherePane(a pyjson.Object) string {
	p, _ := a.Get(wherePaneID)
	s, _ := p.(string)
	return s
}

// herdrList is json.loads(raw)["result"][key]: the value, and false when raw is not JSON or either
// step is no object holding its key, where the Python's ValueError, KeyError or TypeError was caught.
func herdrList(raw, key string) (any, bool) {
	v, err := pyjson.Decode([]byte(raw))
	if err != nil {
		return nil, false
	}
	for _, k := range []string{whereResult, key} {
		o, ok := v.(pyjson.Object)
		if !ok {
			return nil, false
		}
		if v, ok = o.Get(k); !ok {
			return nil, false
		}
	}
	return v, true
}

// whereAgent is the first entry of agents named name whose pane_id is in own, nil for none. ok is
// false where the Python's walk raised: agents is no list, empty object or empty string, or an entry
// before the match is no object.
func whereAgent(agents any, name string, own map[string]bool) (a pyjson.Object, ok bool) {
	switch x := agents.(type) {
	case pyjson.Object:
		return nil, len(x) == 0
	case string:
		return nil, x == ""
	case []any:
		for _, e := range x {
			o, isObj := e.(pyjson.Object)
			if !isObj {
				return nil, false
			}
			n, _ := o.Get(whereName)
			p, _ := o.Get(wherePaneID)
			ns, isName := n.(string)
			ps, isPane := p.(string)
			if isName && ns == name && isPane && own[ps] {
				return o, true
			}
		}
		return nil, true
	}
	return nil, false
}

// livePane is the pane list's first entry whose pane_id is pane, as an any for PaneWhere's entries:
// nil when the list is not JSON, holds no list of panes, has no such entry, or holds an entry that is
// no object before it, where the Python caught the error and took None.
func livePane(raw, pane string) any {
	v, ok := herdrList(raw, wherePanes)
	if !ok {
		return nil
	}
	list, _ := v.([]any)
	for _, e := range list {
		o, isObj := e.(pyjson.Object)
		if !isObj {
			return nil
		}
		if p, _ := o.Get(wherePaneID); p == any(pane) { // only a string equals the pane id
			return o
		}
	}
	return nil
}
