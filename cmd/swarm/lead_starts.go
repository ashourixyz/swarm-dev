package main

// The lead's poll makes two starts that stay in bash: wait --lead's restart of a review agent whose
// start was cut short (review_restart), and the resume of an agent whose turn a sleep or outage stop
// cut off (lead_sleep_exit, which runs wait_lead_resume). Each is a detached start, and the wiring
// starts no process outside cmd/swarm/bridge.go, so the binary asks bash for them through their own
// arm, `_lead-starts <kind> [args...]` (bin/lib/lifecycle.sh's lead_bridge_starts), each in one bash
// start. Both keep their mkdir locks in bash; the Go takes none. This file has one func per kind. Each
// takes the runner lead_reads.go's funcs take, here one that starts `_lead-starts`, and parses the arm's
// one record: its kind, a tab, then its value. A run that fails, or a record that does not parse, is an
// error, never an answer.

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The arm's kinds, its first argument, which are also the keys of their records.
const (
	leadStartsReviewRestartKind = "review-restart"
	leadStartsSleepExitKind     = "sleep-exit"
)

// The exits review-restart gives: review_restart's own, 0 when it started the review agent again.
const (
	leadStartsStarted    = "0"
	leadStartsNotStarted = "1"
)

// The <new> flag sleep-exit takes and gives: 1 for a stop new to the lead's queue, 0 for one it has had.
const (
	leadStartsNew = "1"
	leadStartsOld = "0"
)

// The stop kinds sleep-exit answers for: prompt_lines' sleep and outage kinds, the stops wait --lead
// resumes.
const (
	leadStartsSleepKind  = "sleep"
	leadStartsOutageKind = "outage"
)

// errLeadStartsCut is the error for a run the runner cut at its deadline (bridgeCutExit): what it
// printed is not read.
var errLeadStartsCut = errors.New("_lead-starts was cut at its deadline")

// leadStartsSleep is one sleep-exit question: the exit for Agent's sleep or outage stop (Kind) in Pane,
// Stop the time of its newest own work, Read the pane read the stop was found in, New whether the stop
// is new to the lead's queue and LastKind the kind its last record had.
type leadStartsSleep struct {
	Agent, Stop, Read, Pane string
	New                     bool
	LastKind, Kind          string
}

// leadStartsRecord runs the arm's kind with args and gives the value of the one record it printed,
// whose key must be kind. A run that exits other than 0 is an error, errLeadStartsCut for one cut at
// its deadline, and so is output that is not one line, or a line with no tab or another key.
func leadStartsRecord(run leadReadsRunner, kind string, args ...string) (string, error) {
	var out bytes.Buffer
	switch code := run(nil, &out, append([]string{kind}, args...)...); code {
	case 0:
	case bridgeCutExit:
		return "", errLeadStartsCut
	default:
		return "", fmt.Errorf("_lead-starts %s exited %d", kind, code)
	}
	line, ended := strings.CutSuffix(out.String(), "\n")
	k, v, tab := strings.Cut(line, "\t")
	if !ended || strings.Contains(line, "\n") || !tab || k != kind {
		return "", fmt.Errorf("_lead-starts %s printed %q, not one %s record", kind, out.String(), kind)
	}
	return v, nil
}

// leadStartsReviewRestart is the review-restart kind: review_restart of review-<slug> for its PR at
// url, at try try. It gives true when the restart started, false when review_restart started nothing
// (its lock held, the last restart still running, or try no longer the next).
func leadStartsReviewRestart(run leadReadsRunner, slug, url string, try int) (bool, error) {
	v, err := leadStartsRecord(run, leadStartsReviewRestartKind, slug, url, strconv.Itoa(try))
	if err != nil {
		return false, err
	}
	switch v {
	case leadStartsStarted:
		return true, nil
	case leadStartsNotStarted:
		return false, nil
	}
	return false, fmt.Errorf("_lead-starts review-restart gave exit %q, not 0 or 1", v)
}

// leadStartsSleepExit is the sleep-exit kind: lead_sleep_exit for q, which resumes the agent when no
// resume is on record for its stop. It gives whether the stop is new to the lead's queue and the
// line's exit. A kind other than sleep or outage is an error before any start.
func leadStartsSleepExit(run leadReadsRunner, q leadStartsSleep) (bool, string, error) {
	if q.Kind != leadStartsSleepKind && q.Kind != leadStartsOutageKind {
		return false, "", fmt.Errorf("_lead-starts sleep-exit: kind %q is not %s or %s", q.Kind, leadStartsSleepKind, leadStartsOutageKind)
	}
	isNew := leadStartsOld
	if q.New {
		isNew = leadStartsNew
	}
	v, err := leadStartsRecord(run, leadStartsSleepExitKind, q.Agent, q.Stop, q.Read, q.Pane, isNew, q.LastKind, q.Kind)
	if err != nil {
		return false, "", err
	}
	flag, exit, ok := strings.Cut(v, "\t")
	if !ok || exit == "" || (flag != leadStartsNew && flag != leadStartsOld) {
		return false, "", fmt.Errorf("_lead-starts sleep-exit answered %q, not <new> <exit>", v)
	}
	return flag == leadStartsNew, exit, nil
}
