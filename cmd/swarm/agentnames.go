package main

import (
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/drive"
)

// agentnamesClashLine is name_clash's refusal of start s, over herdr's agent list and the tab records
// under stateDir: agentnames.NameClash for the holder of s.Name cut at s.Max, or "" when the start may
// go on. The agent entry (agent.go) reads it too.
func agentnamesClashLine(c *call, stateDir string, s agentnames.Start, list []byte) string {
	return agentnames.NameClash(s, agentnames.Holder(c.store, stateDir, list, agentnames.Cut(s.Name, s.Max), agentnamesConductors(c)))
}

// agentnamesConductors is what tells whose a tab record's conductor line is: the frame's board, and the
// backlog conductor's name for the frame's project.
func agentnamesConductors(c *call) agentnames.Conductors {
	return agentnames.Conductors{Board: c.frame.board, Backlog: drive.BacklogConductor(c.frame.project)}
}

// agentnamesPrint writes lines to stdout, each ended by a newline: 0, or 1 when stdout fails.
func agentnamesPrint(c *call, lines []string) int {
	if len(lines) == 0 {
		return 0
	}
	if _, err := io.WriteString(c.stdout, strings.Join(lines, "\n")+"\n"); err != nil {
		return 1
	}
	return 0
}
