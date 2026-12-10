package sections

import (
	"fmt"
	"io"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/idleslots"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/recurring"
)

// flowIdleSlotsName is the flow section's name, and its marker bin/sections/flow/idle_slots.
const flowIdleSlotsName = "idle_slots"

func init() {
	Register(FlowRunner, flowIdleSlotsName, Section{Run: flowIdleSlots})
}

// The environment the section reads, as bin/lib/reports.sh's flow_sections sets it.
const (
	flowIdleSlotsEnvBoard   = "SWARM_BOARD"             // the board folder
	flowIdleSlotsEnvRepos   = "SWARM_REPOS_DIR"         // where a story's other repos are checked out
	flowIdleSlotsEnvKinds   = "SWARM_AGENT_KINDS"       // the story kinds an agent builds
	flowIdleSlotsEnvBacklog = "SWARM_BACKLOG_CONDUCTOR" // the backlog conductor's agent name today
)

// The columns of outcomes' rows the section reads.
const (
	flowIdleSlotsSlug    = "slug"
	flowIdleSlotsStarted = "started"
	flowIdleSlotsDate    = "date"
	flowIdleSlotsEpic    = "epic"
	flowIdleSlotsWait    = "ready_wait_min"
)

// flowIdleSlots is flow's idle_slots section, which flow_idle_slots.py was: one TSV row per epic of
// the minutes a story of it was ready and blocked by no running build, while its conductor ran
// (idle_min) and while none did (no_conductor_min), and the most of its stories ready at once; then
// the all row, or with --epic that epic's row alone. internal/idleslots holds the rules; this reads
// the environment, the context and the time, and prints. Its one git warning goes to stderr. Where
// the Python raised, it fails through in.Fail with the text str(e) gave: a column outcomes' header
// lacks (a KeyError, the quoted key), an int() of a ready_wait_min that is no whole number, or a time
// out of range.
func flowIdleSlots(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowIdleSlotsName+": "+err.Error())
		return 2
	}
	rows, err := flowIdleSlotsRows(f.Rows)
	if err != nil {
		return in.Fail(err.Error())
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	board := in.Getenv(flowIdleSlotsEnvBoard)
	lines, err := idleslots.Section(idleslots.SectionInput{
		Store:    in.Store,
		Repo:     in.Repo,
		Warner:   &recurring.Warner{Out: in.Stderr, Board: board},
		Board:    board,
		ReposDir: in.Getenv(flowIdleSlotsEnvRepos),
		Kinds:    in.Getenv(flowIdleSlotsEnvKinds),
		Backlog:  in.Getenv(flowIdleSlotsEnvBacklog),
		Since:    arg["since"],
		Until:    arg["until"],
		Epic:     arg["epic"],
		Events:   arg["events"],
		Findings: arg["findings"],
		Rows:     rows,
		Now:      clock.Real(),
	})
	for _, l := range lines {
		if _, werr := io.WriteString(in.Stdout, l+"\n"); werr != nil {
			return 1
		}
	}
	if err != nil {
		return in.Fail(err.Error())
	}
	return 0
}

// flowIdleSlotsRows is outcomes' rows as the section reads them. Every row has the header's
// columns, so a column the header lacks is lacking in all of them, and fails as the Python's first
// read of it raised KeyError: slug, then started, with any row; date when a row's start is no time;
// epic with any row; ready_wait_min when a row's start is one.
func flowIdleSlotsRows(rows [][]Field) ([]idleslots.SpansRow, error) {
	out := make([]idleslots.SpansRow, 0, len(rows))
	timed, untimed := false, false
	for _, row := range rows {
		get := map[string]string{}
		for _, c := range row {
			get[c.Key] = c.Value
		}
		if flowIdleSlotsTimed(get[flowIdleSlotsStarted]) {
			timed = true
		} else {
			untimed = true
		}
		out = append(out, idleslots.SpansRow{
			Slug: get[flowIdleSlotsSlug], Started: get[flowIdleSlotsStarted], Date: get[flowIdleSlotsDate],
			Epic: get[flowIdleSlotsEpic], ReadyWaitMin: get[flowIdleSlotsWait],
		})
	}
	if len(rows) == 0 {
		return out, nil
	}
	need := []string{flowIdleSlotsSlug, flowIdleSlotsStarted}
	if untimed {
		need = append(need, flowIdleSlotsDate)
	}
	need = append(need, flowIdleSlotsEpic)
	if timed {
		need = append(need, flowIdleSlotsWait)
	}
	for _, k := range need {
		if _, ok := flowHoldsField(rows[0], k); !ok {
			return nil, flowHoldsKeyError(k)
		}
	}
	return out, nil
}

// flowIdleSlotsTimed reports whether a row's started is a time, as the Python's secs reads it.
func flowIdleSlotsTimed(started string) bool {
	d, ok := pyfmt.FromISO(started)
	if !ok {
		return false
	}
	_, err := pyfmt.Timestamp(d)
	return err == nil
}
