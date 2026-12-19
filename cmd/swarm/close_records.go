package main

import (
	"fmt"
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/closepanes"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/sessionarchive"
)

// The run functions for the forms bash keeps calling once close-switch deletes their bodies in
// bin/lib/lifecycle.sh and bin/lib/agents.sh: _pane-closed, _agent-fields, _archive, _has-records and
// _label-record. Nothing registers them yet: close-switch registers each beside its bin/ported/ marker.

// closeRecordsStories is the board's stories folder, under the board.
const closeRecordsStories = "/stories"

// closeRecordsNo is _has-records' and _label-record's exit code for no.
const closeRecordsNo = 1

// runPaneClosed is `_pane-closed <pane> <name> [recorded] [slug]`, bash's pane_closed: it appends
// events.tsv's pane-closed line on <name> (- for none), with pane=<pane> and the slug= and role= that
// closepanes.PaneClosed reads. Like record_event, it exits 0 whether or not the line was written, and
// prints nothing but append_event's warnings. A frame it cannot read exits exitUsage.
func runPaneClosed(c *call) int {
	if n := len(c.args); n < 2 || n > 4 {
		return c.die(exitUsage, "_pane-closed takes <pane> <name> [recorded] [slug], and was given "+strconv.Itoa(n)+" argument(s)")
	}
	fields, backlog, err := closeRecordsFields(c)
	if err != nil {
		return c.die(exitUsage, "_pane-closed: "+err.Error())
	}
	retired, err := c.frame.retiredLog()
	if err != nil {
		return c.die(exitUsage, "_pane-closed: "+err.Error())
	}
	d := closepanes.ClosedDeps{Fields: fields, Conductors: agentnames.Conductors{Board: c.frame.board, Backlog: backlog}, Retired: retired}
	line := d.PaneClosed(closepanes.ClosedPane{Pane: c.args[0], Name: c.args[1], Recorded: closeRecordsArg(c, 2), Slug: closeRecordsArg(c, 3)})
	// As record_event's || true: a line that could not be written fails no close.
	_ = events.New(c.store, c.frame.project, c.frame.home, c.stderr).Append(clock.Real(), closepanes.ClosedCommand, line.Target, closepanes.ClosedOutcome, line.Fields...)
	return 0
}

// runAgentFields is `_agent-fields <name> [slug]`, bash's agent_fields: it prints agentnames' Fields
// line, "slug=<slug> role=<role>" with a field it cannot know left out, an empty line for neither. It
// exits 0, 1 when stdout fails, and exitUsage on a frame it cannot read.
func runAgentFields(c *call) int {
	if n := len(c.args); n < 1 || n > 2 {
		return c.die(exitUsage, "_agent-fields takes <name> [slug], and was given "+strconv.Itoa(n)+" argument(s)")
	}
	d, _, err := closeRecordsFields(c)
	if err != nil {
		return c.die(exitUsage, "_agent-fields: "+err.Error())
	}
	if _, err := io.WriteString(c.stdout, d.Fields(c.args[0], closeRecordsArg(c, 1), false)+"\n"); err != nil {
		return c.die(1, "_agent-fields: cannot write the fields: "+err.Error())
	}
	return 0
}

// runArchive is `_archive <name>`, bash's archive_session: sessionarchive's copy of <name>'s session log.
// It exits 0 whatever happens, as archive_session returns 0: a copy that fails says so on stderr.
func runArchive(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_archive takes <name>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	sessionarchive.Archive{
		Store: c.store, Stderr: c.stderr,
		AgentsLog: c.frame.agentsLog, Projects: c.frame.claudeProjects, Dir: c.frame.sessionsDir,
	}.Session(c.args[0])
	return 0
}

// runHasRecords is `_has-records <label>`, bash's has_records: it exits 0 when STATE_DIR holds a tab
// record of <label> or of its numbered overflow, closeRecordsNo when not, and exitUsage on a frame it
// cannot read.
func runHasRecords(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_has-records takes <label>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(exitUsage, "_has-records: "+err.Error())
	}
	return closeRecordsExit(panes.HasRecords(c.store, state, c.args[0]))
}

// runLabelRecord is `_label-record <record> <label>`, bash's label_record: it exits 0 when the record is
// <label>'s own or its numbered overflow's, never a longer label's, closeRecordsNo when not, and
// exitUsage on a frame it cannot read.
func runLabelRecord(c *call) int {
	if len(c.args) != 2 {
		return c.die(exitUsage, "_label-record takes <record> <label>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(exitUsage, "_label-record: "+err.Error())
	}
	return closeRecordsExit(panes.LabelRecord(state, c.args[0], c.args[1]))
}

// closeRecordsArg is the call's argument i, "" when it was not given, as bash's ${n:-}.
func closeRecordsArg(c *call, i int) string {
	if i < len(c.args) {
		return c.args[i]
	}
	return ""
}

// closeRecordsExit is a check's exit code: 0 for yes, closeRecordsNo for no.
func closeRecordsExit(yes bool) int {
	if yes {
		return 0
	}
	return closeRecordsNo
}

// closeRecordsFields is agentnames.FieldsDeps over the frame, and the backlog conductor's name it holds.
// The name comes through backlogConductor, so the entry must be in bin/lib/binary.sh's
// BINARY_BACKLOG_ENTRIES; it is an error otherwise, as is an AGENT_NAME_MAX that is no whole number.
func closeRecordsFields(c *call) (agentnames.FieldsDeps, string, error) {
	backlog, err := c.frame.backlogConductor()
	if err != nil {
		return agentnames.FieldsDeps{}, "", err
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return agentnames.FieldsDeps{}, "", fmt.Errorf("the frame's AGENT_NAME_MAX is %q, not a whole number", c.frame.agentNameMax)
	}
	return agentnames.FieldsDeps{
		Store: c.store, Agents: c.frame.agentsLog, Stories: c.frame.board + closeRecordsStories,
		Roles: c.frame.builderRoles, Backlog: backlog, Max: limit,
	}, backlog, nil
}
