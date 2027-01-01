package main

// waits_decisions.go is swarm.sh waits --decisions: what the user has to decide or answer, oldest first, each
// with what it holds up. It is for reading before they leave; the lead still asks one question at a time.

import (
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/review"
)

const (
	waitsDecisionsFlag    = "--decisions"
	waitsDecisionsHeading = "Waiting on your decision"
	waitsDecisionsHolds   = ", holds up: "
	waitsDecisionsNone    = ", holds up nothing on the board"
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
	now := clock.Real()
	var picked, unchecked []waitsRow
	for _, r := range rows {
		switch {
		case r.Text == waitsOutside || r.Text == waitsNoList:
			unchecked = append(unchecked, r)
		case r.Decision:
			if r.Agent != "" {
				r.HoldsUp = waitsDecisionsAgent(c, r.Agent)
			}
			holds := waitsDecisionsNone
			if len(r.HoldsUp) > 0 {
				holds = waitsDecisionsHolds + strings.Join(r.HoldsUp, ", ")
			}
			r.Text, r.Said = r.line(now)+holds, true
			picked = append(picked, r)
		}
	}
	slices.SortStableFunc(picked, func(a, b waitsRow) int {
		switch {
		case a.Since.IsZero() == b.Since.IsZero():
			return a.Since.Compare(b.Since)
		case a.Since.IsZero():
			return 1
		}
		return -1
	})
	return append(picked, unchecked...)
}

// waitsDecisionsAgent is the item a stopped agent holds up: the story it builds or reviews, or the epic it
// conducts. A name that starts as a review agent's or a conductor's is read as theirs first, as board-pr refuses
// a new story of such a slug. It is none for an agent of no item on the board, or of one no longer open.
func waitsDecisionsAgent(c *call, agent string) []string {
	for _, of := range []struct{ prefix, dir string }{{reviewAgentPrefix, nextStories}, {driveConductor, nextEpics}, {"", nextStories}} {
		dir := c.frame.board + "/" + of.dir + "/"
		files, _ := c.store.Glob(dir, nextItemGlob) // the pattern is fixed, so it cannot fail
		slugs := make([]string, len(files))
		for i, f := range files {
			slugs[i] = nextReadsRowsSlug(f)
		}
		slug, ok := review.NameSlug(agent, of.prefix, slugs)
		if !ok {
			continue
		}
		g := graph.Graph{Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}, Repo: refsRepo(c.readCtx())}
		if open, err := g.OpenItem(dir + slug + nextItemExt); err == nil && !open { // one that cannot be read is still named
			return nil
		}
		return []string{slug}
	}
	return nil
}
