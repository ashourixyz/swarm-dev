// Package eventreads holds reads of events.tsv that the ladder's red scan and watch take as
// functions, rule for rule from bash: build_started (bin/lib/lifecycle.sh) and base_merged
// (bin/lib/merge.sh). Each reads an outcome without its key=value tail (eventsoutcome.Outcome).
// cmd/swarm/red_scan.go runs them for the red scan and as _build-started and _base-merged, which
// bash's two functions, now one binary_run call each, run.
package eventreads

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// eventreadsBaseMerged starts the outcome of a merge line that merged the base into a story's PR,
// and eventreadsFrom follows its sha when the line names the head it was made from.
const (
	eventreadsBaseMerged = "base-merged "
	eventreadsFrom       = " from "
)

// eventreadsRows is events at path split into rows of tab-separated columns, as awk -F'\t' reads
// them. A file that cannot be read has no rows, as bash's awk 2>/dev/null gives nothing.
func eventreadsRows(st iface.Store, path string) [][]string {
	data, err := st.ReadFile(path)
	if err != nil {
		return nil
	}
	var rows [][]string
	for l := range strings.SplitSeq(string(data), "\n") {
		rows = append(rows, strings.Split(l, "\t"))
	}
	return rows
}

// eventreadsCol is row's column i, "" past its end, as awk's $(i+1) is.
func eventreadsCol(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

// BuildStarted is build_started: the time column of the newest line in events whose outcome starts
// with ok and that is a story or escalate line for slug, or an agent line for agent, the agent name
// swarm.sh gives slug (agentnames.Cut at the frame's limit). It is "" with none.
func BuildStarted(st iface.Store, events, slug, agent string) string {
	t := ""
	for _, r := range eventreadsRows(st, events) {
		if !strings.HasPrefix(eventsoutcome.Outcome(r), "ok") {
			continue
		}
		cmd, target := eventreadsCol(r, 1), eventreadsCol(r, 2)
		if (cmd == "story" || cmd == "escalate") && target == slug || cmd == "agent" && target == agent {
			t = r[0]
		}
	}
	return t
}

// BaseMerged is base_merged: events has a merge line for slug, or for any story when slug is "",
// whose outcome is `base-merged <sha>`, with or without ` from <head>` after it.
func BaseMerged(st iface.Store, events, slug, sha string) bool {
	want := eventreadsBaseMerged + sha
	for _, r := range eventreadsRows(st, events) {
		if eventreadsCol(r, 1) != "merge" || slug != "" && eventreadsCol(r, 2) != slug {
			continue
		}
		if o := eventsoutcome.Outcome(r); o == want || strings.HasPrefix(o, want+eventreadsFrom) {
			return true
		}
	}
	return false
}
