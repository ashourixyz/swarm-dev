package main

// waits_decisions.go is swarm.sh waits --decisions: what the user has to decide or answer, oldest first, each
// with what it holds up. It is for reading before they leave; the lead still asks one question at a time.

import (
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/review"
)

const (
	waitsDecisionsFlag    = "--decisions"
	waitsDecisionsHeading = "Waiting on your decision"
	waitsDecisionsHolds   = ", holds up: "
	waitsDecisionsNone    = ", holds up nothing on the board"
	waitsDecisionsDone    = "done"
)

func init() {
	registerWaits(waitsDecisionsFlag, waitsForm{usage: waitsDecisionsFlag, run: waitsDecisions})
}

// waitsDecisions is the form: waitsReport over the decisions alone.
func waitsDecisions(c *call, args []string) int {
	if len(args) != 0 {
		return waitsBadUsage(c)
	}
	return waitsReport(c, waitsDecisionsHeading, func(rows []waitsRow) []waitsRow { return waitsDecisionsPick(c, rows) })
}

// waitsDecisionsPick is the decisions and questions among rows, oldest first and those of unknown age last,
// each ending with what it holds up. The row that says the questions were not checked stays, at the end.
func waitsDecisionsPick(c *call, rows []waitsRow) []waitsRow {
	var picked, unchecked []waitsRow
	for _, r := range rows {
		switch {
		case r.Text == waitsOutside || r.Text == waitsNoList:
			unchecked = append(unchecked, r)
		case r.Decision:
			if r.Agent != "" {
				r.HoldsUp = waitsDecisionsAgent(c, r.Agent)
			}
			r.After = waitsDecisionsNone
			if len(r.HoldsUp) > 0 {
				r.After = waitsDecisionsHolds + strings.Join(r.HoldsUp, ", ")
			}
			picked = append(picked, r)
		}
	}
	slices.SortStableFunc(picked, func(a, b waitsRow) int {
		if a.Since.IsZero() != b.Since.IsZero() {
			if a.Since.IsZero() {
				return 1
			}
			return -1
		}
		return a.Since.Compare(b.Since)
	})
	return append(picked, unchecked...)
}

// waitsDecisionsAgent is the item a stopped agent holds up: the story it builds or reviews, or the epic it
// conducts. A name that starts as a review agent's or a conductor's is read as theirs first, as board-pr refuses
// a new story of such a slug. It is none for an agent of no item on the board, or of one that is done.
func waitsDecisionsAgent(c *call, agent string) []string {
	for _, of := range []struct{ prefix, dir string }{{reviewAgentPrefix, nextStories}, {driveConductor, nextEpics}, {"", nextStories}} {
		files, _ := c.store.Glob(c.frame.board+"/"+of.dir, nextItemGlob) // the pattern is fixed, so it cannot fail
		slugs := make([]string, len(files))
		for i, f := range files {
			slugs[i] = nextReadsRowsSlug(f)
		}
		if slug, ok := review.NameSlug(agent, of.prefix, slugs); ok {
			fm := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
			st, _, err := fm.FM(c.frame.board+"/"+of.dir+"/"+slug+".md", "status")
			if err == nil && nextTrim(st) == waitsDecisionsDone { // one that cannot be read is still named
				return nil
			}
			return []string{slug}
		}
	}
	return nil
}
