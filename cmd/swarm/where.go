package main

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// whereEntry is the entry's name: swarm.sh where <agent>, a read-only command, which bin/swarm.sh's
// dispatch runs in the binary through its marker bin/ported/where.
const whereEntry = "where"

// The lines where dies with, each after "where: ".
const (
	whereUsage    = "takes one agent (swarm.sh where <agent>)"
	whereNoList   = "herdr gave no agent list"
	whereUnread   = "herdr gave a list swarm.sh could not read"
	whereOwnUnset = "the panes this project opened could not be read: "
)

// whereWait is how long each of where's herdr reads may take, as tell's pane reads get, so a herdr
// that never answers fails where rather than holding it. whereWaitEnv, a whole number of seconds at
// least 1, sets it for tests.
const (
	whereWait    = 10 * time.Second
	whereWaitEnv = "SWARM_WHERE_HERDR_WAIT"
)

// whereHerdr is the four herdr lists where reads: iface.AgentRunner's, which herdr.Runner gives.
type whereHerdr interface {
	Agents(bound time.Duration) ([]byte, error)
	Panes(bound time.Duration) ([]byte, error)
	Workspaces(bound time.Duration) ([]byte, error)
	Tabs(bound time.Duration) ([]byte, error)
}

func init() {
	register(whereEntry, entry{needsFrame: true, run: func(c *call) int {
		own := func(stdout io.Writer, args ...string) int { return c.swarm(stdout, "_"+nextReadsForm, args...) }
		// Group: a cut agent list kills all herdr started, as bash's within did, so no child of
		// a wrapper herdr holds the read open past its bound or runs on after where.
		return whereRun(c, herdr.Runner{Group: true}, own, os.LookupEnv)
	}})
}

// whereRun is `swarm.sh where <agent>`: this project's agent called <agent> (a slug, review-<slug>,
// conduct-<epic> or a herdr agent name, cut per byte as bash's agent_name cuts it when it starts
// the agent: agentnames.Cut), as "<name>: pane P, workspace W, tab T", and exit 0. It reads herdr's agent list first, then the panes
// this project opened through own (the `_next-reads report` arm, own_panes once), so an unknown agent
// fails with no other herdr read. Then it reads the pane, workspace and tab lists, each once; a failed
// or cut one reads as empty. Each herdr read gets whereWait (whereWaitEnv sets it). The labels are
// _agent-where's (agent_where.go). It dies with exit 1, `where: <why>`: for any number of agents but one,
// an agent list herdr gave none of or that was cut, one that is not JSON, one with no such agent in
// this project's panes, and own panes that could not be read. An agent list whose agents are no list
// of objects, or a tab record it cannot read, dies `where: herdr gave a list swarm.sh could not read`,
// as bash's where did. It writes nothing.
func whereRun(c *call, h whereHerdr, own nextArmsRunner, lookup lookupEnv) int {
	if len(c.args) != 1 {
		return c.die(1, whereEntry+": "+whereUsage)
	}
	name := agentnames.Cut(c.args[0], report.AgentNameMax)
	bound := whereBound(lookup)
	agents, err := h.Agents(bound)
	if err != nil {
		return c.die(1, whereEntry+": "+whereNoList)
	}
	rep, err := nextArmsReportRead(own, nil)
	if err != nil {
		return c.die(1, whereEntry+": "+whereOwnUnset+err.Error())
	}
	a, line, err := whereFind(string(agents), name, rep.Own)
	if err != nil {
		return c.die(1, whereEntry+": "+whereUnread)
	}
	if line != "" {
		return c.die(1, whereEntry+": "+line)
	}
	record, err := whereRecord(c, filepath.Join(c.frame.project, ".swarm", "state"), a)
	if err != nil {
		return c.die(1, whereEntry+": "+whereUnread)
	}
	paneList, wsList, tabs := whereList(h.Panes, bound), whereList(h.Workspaces, bound), whereList(h.Tabs, bound)
	pane, ws, tab := whereLabels(a, record, paneList, wsList, tabs)
	_, _ = io.WriteString(c.stdout, whereLine(name, pane, ws, tab))
	return 0
}

// whereLine is where's one line: the agent's name, its pane, its workspace's label and its tab's.
func whereLine(name, pane, ws, tab string) string {
	return name + ": pane " + pane + ", workspace " + ws + ", tab " + tab + "\n"
}

// whereList is what read gave under bound, or "" when it failed or bound cut it.
func whereList(read func(time.Duration) ([]byte, error), bound time.Duration) string {
	out, err := read(bound)
	if err != nil {
		return ""
	}
	return string(out)
}

// whereBound is whereWait, or whereWaitEnv's seconds when it is a whole number of at least 1 with no
// leading zero, as bash's ^[1-9][0-9]*$ took it.
func whereBound(lookup lookupEnv) time.Duration {
	v, _ := lookup(whereWaitEnv)
	if v == "" || v[0] == '0' {
		return whereWait
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || strconv.Itoa(n) != v {
		return whereWait
	}
	return time.Duration(n) * time.Second
}
