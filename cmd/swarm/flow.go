package main

import (
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/flow"
	"github.com/redscaresu/swarm-dev/internal/retro"
	"github.com/redscaresu/swarm-dev/internal/storytext"
)

// flowFailed is flow's exit code on every stop before a section runs, the usage line too, as bash's
// die gave, and on a run where a section failed.
const flowFailed = 1

// The settings flow hands its sections.
const (
	flowGoalKey   = "goal"
	flowLadderKey = "escalate_ladder"
)

// flowStatePrefix starts the gh state file's name under TMPDIR; this process's id ends it, so no two
// runs on the machine share one.
const flowStatePrefix = "swarm-gh-state."

func init() {
	// swarm.sh flow, through its marker bin/ported/flow.
	register("flow", entry{needsFrame: true, run: flowCmd})
}

// flowCmd is swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]
// (flow.Report, over the frame's logs, lists, settings, gh cache and backlog conductor). It runs
// outcomes.Report in this process for the rows, herdr's agent list for the lead's session, and the
// sections through sections.RunFlow, each with gh, git and herdr from PATH and this call's store and
// streams. It exits as the sections did, 1 when one failed, else 0. Every stop before them exits
// flowFailed with its line. It sets the environment the sections read in this process. It reads
// GitHub's budget first (reportBudget), before flow.Report parses the arguments, and the run inside
// reads it no more: a budget under half, or one it cannot read, is such a stop.
func flowCmd(c *call) int {
	if code, refused := reportBudget(c, gh.Host{}, "flow", flowFailed); refused {
		return code
	}
	f := c.frame
	code, err := flow.Report(flow.ReportIn{
		Args: c.args, Outcomes: outcomesIn(c, nil), Home: f.home,
		Project: f.project, Board: f.board, ReposDir: f.setting(reposDirKey),
		Agents: f.agentsLog, Events: f.eventsLog, Findings: f.findingsLog,
		Projects: f.claudeProjects, Archive: f.sessionsDir, Roles: f.builderRoles,
		AgentKinds: f.agentKinds, NoAgentStarts: f.noAgentStarts, AgentNameMax: f.agentNameMax,
		FindingReviewers: f.findingReviewers, GHCache: f.ghCache,
		Goal: f.setting(flowGoalKey), StallMinutes: f.setting(stallMinutesKey), Ladder: f.setting(flowLadderKey),
		Backlog: f.backlogConductor,
		Own:     f.claudeProjects + "/" + retro.ClaudeDirName(f.project),
		Text: func(slug string) string {
			text, _ := storytext.Text(c.store, git.Repo{}, f.board, slug)
			return string(text)
		},
		RepoDir: func(name string) (string, error) {
			return base.RepoDir(c.store, f.project, f.setting(reposDirKey), name)
		},
		HerdrAgents: func() ([]byte, error) { return herdr.Runner{}.Agents(sessionForPaneBound) },
		StateName:   flowStatePrefix + strconv.Itoa(os.Getpid()),
		Getenv:      os.Getenv, Setenv: os.Setenv,
		Stdout: c.stdout, Stderr: c.stderr, Host: gh.Host{}, Store: c.store, Repo: git.Repo{},
	})
	if err != nil {
		return c.die(flowFailed, err.Error())
	}
	return code
}
