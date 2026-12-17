package main

import (
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// waitingAgentsArgs is how many arguments _waiting-agents takes: <agents.tsv>.
const waitingAgentsArgs = 1

func init() {
	// tests/nopy_list.txt's waiting_agents_body runs it; the watch entry (watch.go) reads the same lines
	// in process, through waitingAgentsLines.
	register("_waiting-agents", entry{needsFrame: true, run: waitingAgents})
}

// waitingAgents is the _waiting-agents entry, `_waiting-agents <agents.tsv>`, as bash's watch_prs ran it,
// with herdr's agent list on stdin, this project's pane ids
// in the variable ownPanes reads and the text of `claude agents --json` in the one sessionList reads.
// It prints panes.WaitingLines, one line per waiting agent of this project, as the inline program
// printed them. Each agent's session is sessions.SessionState for its sessions.SessionID in
// <agents.tsv>. It writes nothing and exits 0. A stdin it cannot read, a list WaitingLines cannot
// read, a missing variable or a stdout that fails exits 1 with one line, so watch changes nothing on
// that poll, as when the program raised. The program read the session list only on reaching an agent
// of this project; this entry needs it set whatever the list holds, as watch_prs always set it.
// With any other number of arguments it exits exitUsage.
func waitingAgents(c *call) int {
	if len(c.args) != waitingAgentsArgs {
		return c.die(exitUsage, "_waiting-agents takes <agents.tsv>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	own, ok := ownPanes(os.LookupEnv)
	if !ok {
		return c.die(1, "_waiting-agents: "+envOwn+" is not set, so this project's panes are not known")
	}
	listing, ok := sessionList(os.LookupEnv)
	if !ok {
		return c.die(1, "_waiting-agents: "+envSessions+" is not set, so the agents' sessions are not known")
	}
	list, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, "_waiting-agents: reading herdr's agent list: "+err.Error())
	}
	lines, err := waitingAgentsLines(c, c.args[0], list, own, listing)
	if err != nil {
		return c.die(1, "_waiting-agents: "+err.Error())
	}
	if len(lines) == 0 {
		return 0
	}
	if _, err := c.stdout.Write([]byte(strings.Join(lines, "\n") + "\n")); err != nil {
		return c.die(1, "_waiting-agents: writing the agents: "+err.Error())
	}
	return 0
}

// waitingAgentsLines is panes.WaitingLines over herdr's agent list, this project's panes own and the
// text of claude agents --json, each agent's session the one agentsLog records for it: the lines this
// entry prints and the watch entry (watch.go) says.
func waitingAgentsLines(c *call, agentsLog string, list []byte, own map[string]bool, listing string) ([]string, error) {
	reader := sessions.Sessions{Store: c.store}
	lookup := func(name string) (*panes.Session, string) {
		st, ok := sessions.SessionState(reader.SessionID(agentsLog, name), listing)
		if !ok {
			return nil, ""
		}
		return &panes.Session{Word: st.Status}, st.Why
	}
	return panes.WaitingLines(list, own, lookup)
}
