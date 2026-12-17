package main

import (
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/drive"
)

func init() {
	// bash's own_panes and list_field (bin/lib/agents.sh) and name_clash (bin/lib/build.sh) run them, each
	// in place of its awk and json reads. herdr's agent list comes on stdin: bash reads it, so a herdr that
	// bash wraps as a function (herdr_from, bound_herdr, report_wrappers, _next-reads' one list) still
	// answers it.
	register("_own-panes", entry{run: agentnamesOwnPanesCmd})
	register("_agent-field", entry{run: agentnamesFieldCmd})
	register("_name-clash", entry{needsFrame: true, run: agentnamesClashCmd})
}

// agentnamesOwnPanesCmd is the _own-panes entry, which own_panes runs as `binary_run _own-panes
// <state-dir>`. It prints agentnames.OwnPanes' panes, one a line, and exits 0; 1 when stdout fails.
func agentnamesOwnPanesCmd(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_own-panes takes <state-dir>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	return agentnamesPrint(c, agentnames.OwnPanes(c.store, c.args[0]))
}

// agentnamesFieldCmd is the _agent-field entry, which list_field runs as `binary_run _agent-field
// <state-dir> <name> <field> [any]`, herdr's agent list on stdin. It prints agentnames.Field's value on
// one line. A list that cannot be read prints nothing, as bash's `|| true` did. It exits 0, 1 when
// stdout fails, and exitUsage with one line for other arguments.
func agentnamesFieldCmd(c *call) int {
	if len(c.args) < 3 || len(c.args) > 4 {
		return c.die(exitUsage, "_agent-field takes <state-dir> <name> <field> [any], and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	q := agentnames.Query{Name: c.args[1], Field: c.args[2], Any: len(c.args) == 4 && c.args[3] != ""}
	list, err := io.ReadAll(c.stdin)
	if err != nil {
		return 0
	}
	v, err := agentnames.Field(list, agentnames.OwnPanes(c.store, c.args[0]), q)
	if err != nil {
		return 0
	}
	return agentnamesPrint(c, []string{v})
}

// agentnamesClashCmd is the _name-clash entry, which name_clash runs as `binary_run _name-clash
// <state-dir> <command> <name> [pane-name]`, herdr's agent list on stdin. It cuts <name> at the frame's
// AGENT_NAME_MAX, finds the holder of that name (agentnames.Holder: none when the list cannot be read)
// and dies with 1 and agentnames.NameClash's line when the start must not go on. It exits 0, printing
// nothing, otherwise, and exitUsage for bad arguments or a frame AGENT_NAME_MAX that is no whole number.
func agentnamesClashCmd(c *call) int {
	if len(c.args) < 3 || len(c.args) > 4 {
		return c.die(exitUsage, "_name-clash takes <state-dir> <command> <name> [pane-name], and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return c.die(exitUsage, "_name-clash: the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	s := agentnames.Start{Command: c.args[1], Name: c.args[2], Max: limit}
	if len(c.args) == 4 {
		s.PaneName = c.args[3]
	}
	list, err := io.ReadAll(c.stdin)
	if err != nil {
		list = nil
	}
	if line := agentnamesClashLine(c, c.args[0], s, list); line != "" {
		return c.die(1, line)
	}
	return 0
}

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
