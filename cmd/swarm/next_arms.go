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
	nextArmsHoldsKind   = "holds"
	nextArmsRowsKind    = "rows"
	nextArmsQueuedKind  = "queued"
	nextArmsRecordsKind = "records"
	nextArmsCostsKind   = "costs"
)

// The records' keys.
const (
	nextArmsRed         = "red"
	nextArmsNoAgent     = "no-agent"
	nextArmsNoAgentExit = "no-agent-exit"
	nextArmsName        = "name"
	nextArmsQueued      = "queued"
	nextArmsHold        = "hold"
	nextArmsItem        = "item"
	nextArmsRow         = "row"
	nextArmsExclude     = "exclude"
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
