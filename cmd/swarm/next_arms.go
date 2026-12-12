package main

// The reads next makes that other epics port stay in bash for now, and the binary asks for them through
// one dispatch arm, `_next-reads <kind> [args...]` (bin/lib/merge.sh's next_bridge_reads), each kind in
// one bash start. This file has one func per kind. Each takes the runner that starts the arm, so the
// switch can hand it the bridge's bounded form (bridgeWithin) under the report's deadline, and parses
// the arm's records as the bash callers read the functions' output. The arm prints one record a line,
// its key, a tab, then its value.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// nextArmsAgentsEnv names the file that holds herdr's agent list, the one list the caller read: the arm
// answers every `herdr agent list` from it, and with no file every reader fails as a failed list does.
const nextArmsAgentsEnv = "SWARM_REPORT_AGENTS_FILE"

// The arm's kinds, its first argument.
const (
	nextArmsStepKind    = "step"
	nextArmsRedKind     = "red"
	nextArmsReportKind  = "report"
	nextArmsHoldsKind   = "holds"
	nextArmsRowsKind    = "rows"
	nextArmsFieldsKind  = "fields"
	nextArmsStopKind    = "stop"
	nextArmsBetweenKind = "between"
	nextArmsQueuedKind  = "queued"
	nextArmsRecordsKind = "records"
	nextArmsCostsKind   = "costs"
)

// The records' keys.
const (
	nextArmsRed         = "red"
	nextArmsNoAgent     = "no-agent"
	nextArmsNoAgentExit = "no-agent-exit"
	nextArmsOwn         = "own"
	nextArmsName        = "name"
	nextArmsPane        = "pane"
	nextArmsStatus      = "status"
	nextArmsStop        = "stop"
	nextArmsEpic        = "epic"
	nextArmsQueued      = "queued"
	nextArmsHold        = "hold"
	nextArmsItem        = "item"
	nextArmsRow         = "row"
	nextArmsExclude     = "exclude"
	nextArmsBetween     = "between"
	nextArmsClaude      = "claude"
	nextArmsClaudeExit  = "claude-exit"
	nextArmsRecords     = "records"
	nextArmsCosts       = "costs"
)

// nextArmsPairFields is how many tab-separated fields a records or costs record's value has: the
// label or file, then its answer.
const nextArmsPairFields = 2

// nextArmsRedFields is how many tab-separated fields a red record's value has: sha, repo, base, checks.
const nextArmsRedFields = 4

// nextArmsHoldFields is how many tab-separated fields a hold record's value has: slug, granted, records.
const nextArmsHoldFields = 3

// nextArmsYes and nextArmsNo are a hold record's answers.
const (
	nextArmsYes = "yes"
	nextArmsNo  = "no"
)

// errNextArmsCut is the error for a run the runner cut at its deadline (bridgeCutExit): what it printed
// is not read, as a read cut at a report's deadline gives nothing.
var errNextArmsCut = errors.New("_next-reads was cut at the report's deadline")

// nextArmsRunner starts `_next-reads <args...>` with its stdout to stdout, and returns its exit code.
type nextArmsRunner func(stdout io.Writer, args ...string) int

// nextArmsRedMain is main_red's line: the newest red base with a fix-main ready to build.
type nextArmsRedMain struct {
	Sha, Repo, Base string
	Checks          string // its red checks as ci_data makes them, fit to quote as data
}

// nextArmsStepReads is the step kind's answer: next_step's two reads that other epics port.
type nextArmsStepReads struct {
	Red         *nextArmsRedMain // nil when no red base has a fix-main to build
	NoAgent     []string         // no_agent_lines' lines, in its order
	NoAgentExit int              // no_agent_lines' exit: 0 once it checked, 2 when it could not
	Excludes    []string         // board_excludes' lines: the release reads' :(exclude) pathspecs
}

// nextArmsAgent is one agent name's reads in the report kind.
type nextArmsAgent struct {
	Name   string
	Pane   string   // agent_field's pane_id: this project's pane for the name, "" for none
	Status string   // agent_field's agent_status any: whichever project's agent holds the name, "" for none
	Stop   string   // stop_kind's api-error or model-error, "" for none
	Epic   string   // conduct_epic: the epic a conductor's name is for, or backlog
	Queued []string // queued_lines' lines for the PRs its watch covers
}

// nextArmsReportReads is the report kind's answer.
type nextArmsReportReads struct {
	Own    []string // own_panes: the panes this project opened
	Agents []nextArmsAgent
}

// nextArmsHoldReads is one slug's answers in the holds kind.
type nextArmsHoldReads struct {
	Slug    string
	Granted bool // no_agent_granted: its agreed HLD grants merge
	Records bool // has_records: a tab record of it, or of its numbered overflow, is in .swarm/state
}

// nextArmsItemRows is one item file's merge_rows lines in the rows kind.
type nextArmsItemRows struct {
	File string
	Rows []string
}

// nextArmsRecord is one line the arm printed: its key and its value.
type nextArmsRecord struct {
	key, value string
}

// nextArmsRead runs the arm with args and splits what it printed into records. A run that exits other
// than 0 is an error, errNextArmsCut for one cut at its deadline, and so is a line with no tab.
func nextArmsRead(run nextArmsRunner, args ...string) ([]nextArmsRecord, error) {
	var out bytes.Buffer
	switch code := run(&out, args...); code {
	case 0:
	case bridgeCutExit:
		return nil, errNextArmsCut
	default:
		return nil, fmt.Errorf("_next-reads %s exited %d", args[0], code)
	}
	var recs []nextArmsRecord
	for _, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "\t")
		if !ok {
			return nil, fmt.Errorf("_next-reads %s printed a line with no key: %q", args[0], line)
		}
		recs = append(recs, nextArmsRecord{k, v})
	}
	return recs, nil
}

// nextArmsUnknown is the error for a record of a key the kind does not print.
func nextArmsUnknown(kind string, r nextArmsRecord) error {
	return fmt.Errorf("_next-reads %s printed an unknown record %q", kind, r.key+"\t"+r.value)
}

// nextArmsStepRead is the step kind: main_red's line and no_agent_lines' lines and exit, as next_step
// reads them. A run that gives no exit for no_agent_lines did not finish, and is an error.
func nextArmsStepRead(run nextArmsRunner) (nextArmsStepReads, error) {
	return nextArmsStepKindRead(run, nextArmsStepKind)
}

// nextArmsRedRead is the red kind: the step kind's main_red line and board_excludes' lines, with no
// read of no_agent_lines, so it reads no herdr list: no-agent-exit is 2, as no_agent_lines' could
// not check.
func nextArmsRedRead(run nextArmsRunner) (nextArmsStepReads, error) {
	return nextArmsStepKindRead(run, nextArmsRedKind)
}

// nextArmsStepKindRead is the step or the red kind's records.
func nextArmsStepKindRead(run nextArmsRunner, kind string) (nextArmsStepReads, error) {
	recs, err := nextArmsRead(run, kind)
	if err != nil {
		return nextArmsStepReads{}, err
	}
	var s nextArmsStepReads
	exit := false
	for _, r := range recs {
		switch r.key {
		case nextArmsRed:
			f := strings.SplitN(r.value, "\t", nextArmsRedFields)
			if len(f) != nextArmsRedFields || s.Red != nil {
				return nextArmsStepReads{}, fmt.Errorf("_next-reads step printed a bad red line %q", r.value)
			}
			s.Red = &nextArmsRedMain{Sha: f[0], Repo: f[1], Base: f[2], Checks: f[3]}
		case nextArmsNoAgent:
			s.NoAgent = append(s.NoAgent, r.value)
		case nextArmsNoAgentExit:
			n, err := strconv.Atoi(r.value)
			if err != nil || exit {
				return nextArmsStepReads{}, fmt.Errorf("_next-reads step printed a bad no-agent exit %q", r.value)
			}
			s.NoAgentExit, exit = n, true
		case nextArmsExclude:
			s.Excludes = append(s.Excludes, r.value)
		default:
			return nextArmsStepReads{}, nextArmsUnknown(nextArmsStepKind, r)
		}
	}
	if !exit {
		return nextArmsStepReads{}, errors.New("_next-reads step printed no exit for no_agent_lines")
	}
	return s, nil
}

// nextArmsReportRead is the report kind for the agent names: own_panes once, then each name's
// pane_id, agent_status any, stop_kind, conduct_epic and queued_lines. The answer has one entry per
// name, in their order, each with all four fields, or it is an error.
func nextArmsReportRead(run nextArmsRunner, names []string) (nextArmsReportReads, error) {
	return nextArmsAgentsRead(run, nextArmsReportKind, nextArmsAgentFields, names)
}

// nextArmsFieldsRead is the fields kind for the agent names: the report kind's reads less the pane
// read and the queued lines, so it makes no herdr or gh call. Each name has its pane, status and epic.
func nextArmsFieldsRead(run nextArmsRunner, names []string) (nextArmsReportReads, error) {
	return nextArmsAgentsRead(run, nextArmsFieldsKind, nextArmsFieldsFields, names)
}

// nextArmsAgentsRead is the report or the fields kind, whose agents each have every one of fields.
func nextArmsAgentsRead(run nextArmsRunner, kind string, fields, names []string) (nextArmsReportReads, error) {
	recs, err := nextArmsRead(run, append([]string{kind}, names...)...)
	if err != nil {
		return nextArmsReportReads{}, err
	}
	var rep nextArmsReportReads
	var seen []string // the fields the current agent has
	for _, r := range recs {
		n := len(rep.Agents)
		switch r.key {
		case nextArmsOwn:
			if n > 0 {
				return nextArmsReportReads{}, fmt.Errorf("_next-reads %s printed own pane %q after a name", kind, r.value)
			}
			rep.Own = append(rep.Own, r.value)
			continue
		case nextArmsName:
			if n > 0 && len(seen) != len(fields) {
				return nextArmsReportReads{}, fmt.Errorf("_next-reads %s gave %s only %v", kind, rep.Agents[n-1].Name, seen)
			}
			rep.Agents, seen = append(rep.Agents, nextArmsAgent{Name: r.value}), nil
			continue
		}
		if n == 0 {
			return nextArmsReportReads{}, fmt.Errorf("_next-reads %s printed %s before any name", kind, r.key)
		}
		a := &rep.Agents[n-1]
		if r.key == nextArmsQueued {
			a.Queued = append(a.Queued, r.value)
			continue
		}
		field := nextArmsAgentField(a, r.key)
		if field == nil || !slices.Contains(fields, r.key) || slices.Contains(seen, r.key) {
			return nextArmsReportReads{}, nextArmsUnknown(kind, r)
		}
		*field, seen = r.value, append(seen, r.key)
	}
	if n := len(rep.Agents); n > 0 && len(seen) != len(fields) {
		return nextArmsReportReads{}, fmt.Errorf("_next-reads %s gave %s only %v", kind, rep.Agents[n-1].Name, seen)
	}
	got := make([]string, 0, len(rep.Agents))
	for _, a := range rep.Agents {
		got = append(got, a.Name)
	}
	if !slices.Equal(got, names) {
		return nextArmsReportReads{}, fmt.Errorf("_next-reads %s answered for %q, not %q", kind, got, names)
	}
	return rep, nil
}

// nextArmsAgentFields are the keys each agent in the report kind has once, and nextArmsFieldsFields
// those in the fields kind.
var (
	nextArmsAgentFields  = []string{nextArmsPane, nextArmsStatus, nextArmsStop, nextArmsEpic}
	nextArmsFieldsFields = []string{nextArmsPane, nextArmsStatus, nextArmsEpic}
)

// nextArmsAgentField is the field of a that key fills, or nil for a key that fills none.
func nextArmsAgentField(a *nextArmsAgent, key string) *string {
	switch key {
	case nextArmsPane:
		return &a.Pane
	case nextArmsStatus:
		return &a.Status
	case nextArmsStop:
		return &a.Stop
	case nextArmsEpic:
		return &a.Epic
	}
	return nil
}

// nextArmsHoldsRead is the holds kind for the slugs: no_agent_granted and has_records for each, one
// answer per slug in their order, or an error.
func nextArmsHoldsRead(run nextArmsRunner, slugs []string) ([]nextArmsHoldReads, error) {
	recs, err := nextArmsRead(run, append([]string{nextArmsHoldsKind}, slugs...)...)
	if err != nil {
		return nil, err
	}
	holds := make([]nextArmsHoldReads, 0, len(recs))
	for i, r := range recs {
		f := strings.Split(r.value, "\t")
		if r.key != nextArmsHold || len(f) != nextArmsHoldFields || i >= len(slugs) || f[0] != slugs[i] {
			return nil, nextArmsUnknown(nextArmsHoldsKind, r)
		}
		granted, gok := nextArmsYesNo(f[1])
		records, rok := nextArmsYesNo(f[2])
		if !gok || !rok {
			return nil, nextArmsUnknown(nextArmsHoldsKind, r)
		}
		holds = append(holds, nextArmsHoldReads{Slug: f[0], Granted: granted, Records: records})
	}
	if len(holds) != len(slugs) {
		return nil, fmt.Errorf("_next-reads holds answered %d of %d slugs", len(holds), len(slugs))
	}
	return holds, nil
}

// nextArmsYesNo is a hold record's answer as a bool, and whether it was yes or no.
func nextArmsYesNo(s string) (bool, bool) {
	return s == nextArmsYes, s == nextArmsYes || s == nextArmsNo
}

// nextArmsRowsRead is the rows kind for the item files in review: each one's merge_rows lines, as
// waiting_on_user adds them, one entry per file in their order, or an error.
func nextArmsRowsRead(run nextArmsRunner, files []string) ([]nextArmsItemRows, error) {
	return nextArmsRowsWith(run, nil, files)
}

// nextArmsRowsHolds ends the rows kind's own words: the protected_holds text a caller read follows it.
const nextArmsRowsHolds = "--holds"

// nextArmsRowsWith is the rows kind, with holds the protected_holds text the caller read when it is
// not nil, so the arm reads none of its own.
func nextArmsRowsWith(run nextArmsRunner, holds *string, files []string) ([]nextArmsItemRows, error) {
	args := []string{nextArmsRowsKind}
	if holds != nil {
		args = append(args, nextArmsRowsHolds, *holds)
	}
	recs, err := nextArmsRead(run, append(args, files...)...)
	if err != nil {
		return nil, err
	}
	var items []nextArmsItemRows
	for _, r := range recs {
		n := len(items)
		switch {
		case r.key == nextArmsItem && n < len(files) && r.value == files[n]:
			items = append(items, nextArmsItemRows{File: r.value})
		case r.key == nextArmsRow && n > 0:
			items[n-1].Rows = append(items[n-1].Rows, r.value)
		default:
			return nil, nextArmsUnknown(nextArmsRowsKind, r)
		}
	}
	if len(items) != len(files) {
		return nil, fmt.Errorf("_next-reads rows answered %d of %d files", len(items), len(files))
	}
	return items, nil
}

// nextArmsStopReads is the stop kind's answer: stop_kind's word, and the claude_agents listing
// conductor_stop's session_state read after it, with its exit.
type nextArmsStopReads struct {
	Stop       string // api-error or model-error, "" for none
	Claude     string // the listing, its lines joined as $( ) would take them
	ClaudeExit int
}

// nextArmsStopRead is the stop kind: stop_kind for the agent on the pane, after the one pane read
// conductor_stop makes, then claude_agents' listing. A run that gives no exit for claude_agents did
// not finish, and is an error.
func nextArmsStopRead(run nextArmsRunner, name, pane string) (nextArmsStopReads, error) {
	recs, err := nextArmsRead(run, nextArmsStopKind, name, pane)
	if err != nil {
		return nextArmsStopReads{}, err
	}
	if len(recs) == 0 || recs[0].key != nextArmsStop {
		return nextArmsStopReads{}, errors.New("_next-reads stop printed no stop first")
	}
	got := nextArmsStopReads{Stop: recs[0].value}
	var lines []string
	for i, r := range recs[1:] {
		switch {
		case r.key == nextArmsClaude:
			lines = append(lines, r.value)
		case r.key == nextArmsClaudeExit && i == len(recs)-2:
			code, err := strconv.Atoi(r.value)
			if err != nil {
				return nextArmsStopReads{}, fmt.Errorf("_next-reads stop printed a bad claude exit %q", r.value)
			}
			got.Claude, got.ClaudeExit = strings.TrimRight(strings.Join(lines, "\n"), "\n"), code
			return got, nil
		default:
			return nextArmsStopReads{}, nextArmsUnknown(nextArmsStopKind, r)
		}
	}
	return nextArmsStopReads{}, errors.New("_next-reads stop printed no exit for claude_agents")
}

// nextArmsBetweenRead is the between kind: between_turns' answer for the agent.
func nextArmsBetweenRead(run nextArmsRunner, name string) (bool, error) {
	recs, err := nextArmsRead(run, nextArmsBetweenKind, name)
	if err != nil {
		return false, err
	}
	if len(recs) == 1 && recs[0].key == nextArmsBetween {
		if yes, ok := nextArmsYesNo(recs[0].value); ok {
			return yes, nil
		}
	}
	return false, fmt.Errorf("_next-reads between printed %d records, not one yes or no", len(recs))
}

// nextArmsQueuedRead is the queued kind for the conductors: each one's queued_lines lines, one entry
// per name in their order, or an error.
func nextArmsQueuedRead(run nextArmsRunner, names []string) ([][]string, error) {
	recs, err := nextArmsRead(run, append([]string{nextArmsQueuedKind}, names...)...)
	if err != nil {
		return nil, err
	}
	var out [][]string
	for _, r := range recs {
		n := len(out)
		switch {
		case r.key == nextArmsName && n < len(names) && r.value == names[n]:
			out = append(out, nil)
		case r.key == nextArmsQueued && n > 0:
			out[n-1] = append(out[n-1], r.value)
		default:
			return nil, nextArmsUnknown(nextArmsQueuedKind, r)
		}
	}
	if len(out) != len(names) {
		return nil, fmt.Errorf("_next-reads queued answered %d of %d conductors", len(out), len(names))
	}
	return out, nil
}

// nextArmsRecordsRead is the records kind: has_records for each label, in their order, or an error.
func nextArmsRecordsRead(run nextArmsRunner, labels []string) ([]bool, error) {
	pairs, err := nextArmsPairsRead(run, nextArmsRecordsKind, nextArmsRecords, labels)
	if err != nil {
		return nil, err
	}
	out := make([]bool, len(pairs))
	for i, p := range pairs {
		yes, ok := nextArmsYesNo(p)
		if !ok {
			return nil, fmt.Errorf("_next-reads records gave %s %q, not yes or no", labels[i], p)
		}
		out[i] = yes
	}
	return out, nil
}

// nextArmsCostsRead is the costs kind: costs_tags' tag for each item file, in their order, "" for
// none, or an error.
func nextArmsCostsRead(run nextArmsRunner, files []string) ([]string, error) {
	return nextArmsPairsRead(run, nextArmsCostsKind, nextArmsCosts, files)
}

// nextArmsPairsRead is a kind that prints one `<key> <arg> <answer>` record per argument, in their
// order: the answers.
func nextArmsPairsRead(run nextArmsRunner, kind, key string, args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, nil
	}
	recs, err := nextArmsRead(run, append([]string{kind}, args...)...)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(args))
	for i, r := range recs {
		f := strings.SplitN(r.value, "\t", nextArmsPairFields)
		if r.key != key || len(f) != nextArmsPairFields || i >= len(args) || f[0] != args[i] {
			return nil, nextArmsUnknown(kind, r)
		}
		out = append(out, f[1])
	}
	if len(out) != len(args) {
		return nil, fmt.Errorf("_next-reads %s answered %d of %d", kind, len(out), len(args))
	}
	return out, nil
}
