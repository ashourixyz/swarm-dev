package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/optimise"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// The environment that names Claude Code's projects folder, as bin/lib/agents.sh's CLAUDE_PROJECTS
// reads it: CLAUDE_PROJECTS_DIR, else CLAUDE_CONFIG_DIR/projects, else HOME/.claude/projects.
const envProjectsDir = "CLAUDE_PROJECTS_DIR"

// An agents.tsv line (bin/lib/agents.sh's AGENTS_LOG): date, role, name, kind, model, effort,
// session. Only a claude agent has a Claude Code session log.
const (
	agentsFields  = 7
	agentsDate    = 0
	agentsKind    = 3
	agentsSession = 6
	agentsClaude  = "claude"
	dayLength     = len("2006-01-02")
)

// optProjects is Claude Code's projects folder, or "" with none of its variables set.
func optProjects() string {
	if d := os.Getenv(envProjectsDir); d != "" {
		return d
	}
	if d := os.Getenv(envClaudeConfig); d != "" {
		return filepath.Join(d, "projects")
	}
	if h := os.Getenv(envUserHome); h != "" {
		return filepath.Join(h, ".claude", "projects")
	}
	return ""
}

// optOwnDir is the lead's own Claude Code folder for project: projects/<project with each character but
// an ASCII letter or digit as ->, as flow_sections (bin/lib/reports.sh) names it.
func optOwnDir(projects, project string) string {
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, project)
	return filepath.Join(projects, name)
}

// optWork is what the session logs show of the lead's work and the agents' from since on, as flow's
// cost section splits the sessions. The agents' are the claude sessions of agents.tsv's lines dated
// the day before since's or later, each read once, from Claude Code's log or else close's copy in .swarm/sessions.
// The lead's are its own folder's logs that agents.tsv names nowhere. A log that cannot be read counts
// no work, and a folder that is missing holds no log.
func optWork(c *call, since time.Time) (lead, agents optimise.Work) {
	projects := optProjects()
	if projects == "" {
		return lead, agents
	}
	logs := report.Logs{Store: c.store}
	archive := filepath.Join(c.frame.project, ".swarm", "sessions")
	data, _ := c.store.ReadFile(filepath.Join(c.frame.project, ".swarm", "agents.tsv"))
	named, counted := map[string]bool{}, map[string]bool{}
	day := since.Add(-24 * time.Hour).UTC().Format(time.DateOnly) // agents.tsv's day is local: a day early reads every zone's
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != agentsFields {
			continue
		}
		sid := f[agentsSession]
		named[sid] = true
		if counted[sid] || f[agentsKind] != agentsClaude || len(f[agentsDate]) < dayLength || f[agentsDate][:dayLength] < day {
			continue
		}
		if path := logs.SessionLog(projects, sid, archive); path != "" {
			counted[sid] = true
			agents = agents.Add(optimise.SessionWork(logs.LogLines(path), since))
		}
	}
	paths, _ := c.store.Glob(optOwnDir(projects, c.frame.project), "*.jsonl")
	for _, p := range paths {
		if !named[strings.TrimSuffix(filepath.Base(p), ".jsonl")] {
			lead = lead.Add(optimise.SessionWork(logs.LogLines(p), since))
		}
	}
	return lead, agents
}
