// Package upgraderound holds two rules of a round of swarm.sh upgrade (bin/lib/lifecycle.sh's
// upgrade_round), which the binary's _upgrade-round entry (cmd/swarm/upgrade_round.go) runs.
//
// The first is the table of the board's stories that the round looks agents up in: for each story,
// its builder's and review agent's names and its epic. bash found an agent's story by starting
// several processes for every story on the board, and a board of 656 stories with 117 closed agents
// held a run for over half an hour before it asked any agent for anything.
//
// The second is the bound on an agent whose state read gives no answer: after UnansweredRounds
// rounds of reading unknown, the run stops waiting on it.
//
// The port-upgrade epic moves the rest of the round to Go around them.
package upgraderound

import (
	"fmt"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// BacklogEpic is the epic upgrade_epic gives a story with no epic: the backlog's conductor answers
// for it.
const BacklogEpic = "backlog"

// reviewPrefix starts the slug a review agent's name is cut from: review-<slug>.
const reviewPrefix = "review-"

// UnansweredRounds is how many rounds an agent may read unknown, with no known state between, before
// the run stops waiting on it.
const UnansweredRounds = 5

// msPerSecond turns milliseconds into the seconds the reason names.
const msPerSecond = 1000

// Story is one story file on the board: its slug (the file's name less .md) and its epic: value,
// empty when it has none.
type Story struct {
	Slug, Epic string
}

// Row is the table's line for one story: its slug, the agent names of its builder and its review
// agent (bash's agent_name of <slug> and of review-<slug>), and its epic, BacklogEpic for none.
type Row struct {
	Slug, Builder, Review, Epic string
}

// Rows is the table for stories, one row each, in their order. A tab or a line end in an epic would
// split its row, so each becomes a space.
func Rows(stories []Story) []Row {
	rows := make([]Row, 0, len(stories))
	for _, s := range stories {
		epic := strings.Map(func(r rune) rune {
			if r == '\t' || r == '\n' || r == '\r' {
				return ' '
			}
			return r
		}, s.Epic)
		if epic == "" {
			epic = BacklogEpic
		}
		rows = append(rows, Row{
			Slug:    s.Slug,
			Builder: agentnames.Cut(s.Slug, report.AgentNameMax),
			Review:  agentnames.Cut(reviewPrefix+s.Slug, report.AgentNameMax),
			Epic:    epic,
		})
	}
	return rows
}

// Unanswered says whether an agent that first read unknown at firstMs, and still reads unknown at
// nowMs, has waited past the bound: UnansweredRounds rounds of roundMs each. When it has, why says so,
// for the run's `not moved:` line and its summary.
func Unanswered(firstMs, nowMs, roundMs int64) (bool, string) {
	waited := nowMs - firstMs
	if roundMs <= 0 || waited < UnansweredRounds*roundMs {
		return false, ""
	}
	return true, fmt.Sprintf("its state read gave no answer for %d rounds (%ds)", UnansweredRounds, waited/msPerSecond)
}
