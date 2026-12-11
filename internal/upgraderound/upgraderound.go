// Package upgraderound holds three rules of a round of swarm.sh upgrade (bin/lib/lifecycle.sh's
// upgrade_round), which the binary's _upgrade-round entry (cmd/swarm/upgrade_round.go) runs.
//
// The first is the table of the board's stories that the round looks agents up in: for each story,
// its builder's and review agent's names and its epic. bash found an agent's story by starting
// several processes for every story on the board, and a board of 656 stories with 117 closed agents
// held a run for over half an hour before it asked any agent for anything.
//
// The second is the bound on an agent whose state read gives no answer: after UnansweredRounds
// unknown reads in a row, over as many rounds, the run stops waiting on it.
//
// The third is the check for an agent whose story or epic has left the board (Board.Gone): the run
// skips it, as it has nothing to move it for.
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

// UnansweredRounds is how many unknown reads in a row, one a round, and how many rounds of time since
// the first, an agent may have before the run stops waiting on it. Both count: a slow round, as on a
// loaded machine, must not turn a few bad reads into a bound passed.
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

// Unanswered says whether an agent that first read unknown at firstMs, and has read unknown reads
// times in a row by nowMs, has waited past the bound: at least UnansweredRounds reads, and
// UnansweredRounds rounds of roundMs each. When it has, why says so, for the run's `not moved:` line
// and its summary.
func Unanswered(firstMs, nowMs, roundMs int64, reads int) (bool, string) {
	waited := nowMs - firstMs
	if roundMs <= 0 || reads < UnansweredRounds || waited < UnansweredRounds*roundMs {
		return false, ""
	}
	return true, fmt.Sprintf("its state read gave no answer %d times in a row, over %ds", reads, waited/msPerSecond)
}

// ConductRole is the role of an epic's conductor, and conductPrefix starts its agent name:
// conduct-<epic>, cut as agent_name cuts it.
const (
	ConductRole   = "conduct"
	conductPrefix = "conduct-"
)

// reviewRoles are the roles of a review agent, whose name is review-<slug> (reviewPrefix).
var reviewRoles = []string{"review", "review-fallback"}

// Agent is one agent of the run's list: its name and the role agents.tsv's newest line gives it.
type Agent struct {
	Name, Role string
}

// Board is what an agent's story or epic is looked up in: the round's table of the board's stories
// (Rows), the slugs of its epic files, the backlog conductor's name, and the roles that build a story.
type Board struct {
	Rows         []Row
	Epics        []string
	Backlog      string
	BuilderRoles []string
}

// Gone reports whether the story of a builder or review agent, or the epic of a conductor, is no
// longer on the board, so an upgrade has nothing to move it for. A builder is matched to a row by its
// builder name, a review agent by its review name, each exactly. A conductor is live while it is the
// backlog's, or its name is conduct-<epic> for an epic with a file on the board or a story naming it.
// An agent of any other role, such as a planner or the lead, has no story, and is never gone.
func (b Board) Gone(a Agent) bool {
	switch {
	case contains(b.BuilderRoles, a.Role):
		for _, r := range b.Rows {
			if r.Builder == a.Name {
				return false
			}
		}
		return true
	case contains(reviewRoles, a.Role):
		for _, r := range b.Rows {
			if r.Review == a.Name {
				return false
			}
		}
		return true
	case a.Role == ConductRole:
		return !b.conductorLive(a.Name)
	}
	return false
}

// conductorLive says whether name is the backlog's conductor or the conductor of an epic on the board.
func (b Board) conductorLive(name string) bool {
	if name == b.Backlog {
		return true
	}
	epics := append([]string(nil), b.Epics...)
	for _, r := range b.Rows {
		if r.Epic != BacklogEpic {
			epics = append(epics, r.Epic)
		}
	}
	for _, e := range epics {
		if agentnames.Cut(conductPrefix+e, report.AgentNameMax) == name {
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
