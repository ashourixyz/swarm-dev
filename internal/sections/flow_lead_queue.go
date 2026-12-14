package sections

import (
	"fmt"
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadqueue"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flowLeadQueueName is the lead_queue section's name: its marker is bin/sections/flow/lead_queue.
const flowLeadQueueName = "lead_queue"

// The environment the section reads, as internal/flow's Context sets it.
const (
	flowLeadQueueEnvKinds   = "SWARM_AGENT_KINDS"     // the story kinds an agent builds
	flowLeadQueueEnvStarts  = "SWARM_NO_AGENT_STARTS" // the commands whose ok line starts an agent
	flowLeadQueueEnvNameMax = "SWARM_AGENT_NAME_MAX"  // the agent name limit, 32 when unset
)

func init() {
	Register(FlowRunner, flowLeadQueueName, Section{Run: flowLeadQueue})
}

// flowLeadQueue is flow's lead_queue section: how long items wait on the lead, from events.tsv's ok
// lines. internal/leadqueue holds its rules. The section prints, in this order:
//   - the per-day table of the items that waited on the lead;
//   - the no-agent table, when the window has a no-agent item or wake;
//   - a blank line and the closing row over the per-day table's items.
//
// Its context comes from ReadFlow: the window, and events.tsv's path, whose project holds the board.
// The waits stop at the earlier of now and local midnight after --until.
//
// An until that does not parse, an events.tsv that is there and cannot be read, or a board read that
// fails, ends the section through Fail before it prints. A SWARM_AGENT_NAME_MAX that is not a whole
// number fails through Fail below the per-day table, which the Python had printed by then. The wrong
// number of arguments exits 2.
func flowLeadQueue(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowLeadQueueName+": "+err.Error())
		return 2
	}
	since, until, events := flowLeadQueueArg(f, "since"), flowLeadQueueArg(f, "until"), flowLeadQueueArg(f, "events")
	board := leadqueue.NewBoard(in.Store, in.Repo, events, in.Getenv)
	stop, err := leadqueue.Stop(until, clock.Real())
	if err != nil {
		return in.Fail(err.Error())
	}
	text, err := leadqueue.ReadEvents(in.Store, events)
	if err != nil {
		return in.Fail(err.Error())
	}
	rows := leadqueue.ParseEvents(text)
	waits, err := leadqueue.NewWaits(leadqueue.WaitsInput{Rows: rows, Board: board, Merge: board.Merge(),
		MergeCosts: board.MergeCosts(), Stop: stop, Since: since, Until: until})
	if err != nil {
		return in.Fail(err.Error())
	}
	days, err := waits.DayTable()
	if err != nil {
		return in.Fail(err.Error())
	}
	if err := flowLeadQueueWrite(in.Stdout, days); err != nil {
		return 1
	}
	noAgent, err := leadqueue.NoAgent(leadqueue.NoAgentInput{
		Rows:    rows,
		Starts:  pyFields(in.Getenv(flowLeadQueueEnvStarts)),
		NameMax: in.Getenv(flowLeadQueueEnvNameMax),
		Kinds:   pyFields(in.Getenv(flowLeadQueueEnvKinds)),
		Since:   since,
		Until:   until,
		Stop:    stop,
		Board:   board,
		Name:    report.AgentNameCut,
	})
	if err != nil {
		return in.Fail(err.Error())
	}
	closing, err := waits.ClosingRow()
	if err != nil {
		return in.Fail(err.Error())
	}
	if err := flowLeadQueueWrite(in.Stdout, append(noAgent, closing...)); err != nil {
		return 1
	}
	return 0
}

// flowLeadQueueArg is the value of the context key key.
func flowLeadQueueArg(f Flow, key string) string {
	for _, a := range f.Args {
		if a.Key == key {
			return a.Value
		}
	}
	return ""
}

// flowLeadQueueWrite writes lines to w, each ended by a newline, as Python's print writes them.
func flowLeadQueueWrite(w io.Writer, lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	_, err := io.WriteString(w, strings.Join(lines, "\n")+"\n")
	return err
}
