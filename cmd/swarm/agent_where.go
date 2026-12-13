package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// agentWhereArgs is how many arguments _agent-where takes: <name> <own panes> <state dir> <agent list>
// <pane list> <workspace list>.
const agentWhereArgs = 6

// The lines _agent-where prints on stdout, and exits 1 after, as agent_where_in's Python did; where
// (where.go) dies with them.
const (
	whereNotJSON = "herdr gave an agent list that is not JSON"
	whereNoAgent = "herdr lists no agent called %s in this project's panes"
)

// whereNoRecord is the tab record's name when no record in the state dir holds the pane.
const whereNoRecord = "-"

// The keys of herdr's lists and entries that _agent-where reads.
const (
	whereResult = "result"
	whereAgents = "agents"
	wherePanes  = "panes"
	whereName   = "name"
	wherePaneID = "pane_id"
)

func init() {
	// No bash calls it since where moved to the binary (where.go), which runs its rule in-process; it
	// stays for the fixtures that run the rule alone (tests/diff_fixtures_where.sh).
	register("_agent-where", entry{needsFrame: true, run: agentWhere})
}

// agentWhere is the _agent-where entry, `swarm.sh _agent-where <name> <own panes> <state dir> <agent
// list> <pane list> <workspace list>`, the tab list in the variable that panes_env.go names. It prints
// "<pane>\t<workspace label>\t<tab label>" of the agent called <name> whose pane is one of <own panes>
// (own_panes's text), and exits 0. The labels are panes.PaneWhere's,
// over the pane's entry in the pane list and its agent list's entry, with herdr's workspace and tab
// labels (the tab list read by panes_env.go's tabList) and the name of the first tab record in <state
// dir> that holds the pane, - for none. It prints a line and exits 1 when the agent list is not JSON or
// names no such agent. An agent list whose agents are no list of objects, or a tab record it cannot
// read, ends it on stderr with exit 1 and nothing on stdout, where the Python raised. It writes nothing.
func agentWhere(c *call) int {
	if len(c.args) != agentWhereArgs {
		return c.die(exitUsage, "_agent-where takes <name> <own panes> <state dir> <agent list> <pane list> "+
			"<workspace list>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	name, ownText, state, lists := c.args[0], c.args[1], c.args[2], c.args[3:]
	agentList, paneList, wsList := lists[0], lists[1], lists[2]
	a, line, err := whereFind(agentList, name, panes.Fields(ownText))
	if err != nil {
		return c.die(1, "_agent-where: "+err.Error())
	}
	if line != "" {
		return whereFail(c, line)
	}
	record, err := whereRecord(c, state, a)
	if err != nil {
		return c.die(1, "_agent-where: "+err.Error())
	}
	paneID, ws, tab := whereLabels(a, record, paneList, wsList, tabList(os.LookupEnv))
	// A stdout that fails to take the line leaves bash an empty answer, as a failed python3 did.
	_, _ = c.stdout.Write([]byte(paneID + "\t" + ws + "\t" + tab + "\n"))
	return 0
}

// whereFind is the entry of agentList, herdr's agent list as read, for the agent called name whose
// pane is one of own: the entry, or the line to print and exit 1 after when the list is not JSON or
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

// whereFail prints line on stdout and returns 1.
func whereFail(c *call, line string) int {
	_, _ = c.stdout.Write([]byte(line + "\n"))
	return 1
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
