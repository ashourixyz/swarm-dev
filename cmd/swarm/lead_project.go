package main

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadsession"
)

// leadProjectUsage starts the line a run with the wrong arguments dies with.
const leadProjectUsage = "_lead-project takes <dir> <agent> <gh-caller> <project>, the last three empty in the lead's session"

func init() {
	// hooks/lead-session.sh's lead_project runs it with no frame, from swarm.sh's lead_caller. The two
	// hooks that act only for the lead, and _lead-rename, call internal/leadsession in their own entries.
	register("_lead-project", entry{run: func(c *call) int { return leadProject(c, git.Repo{}) }})
}

// leadProject is the _lead-project entry: _lead-project <dir> <agent> <gh-caller> <project>, the
// session's folder and the three values the wrapper reads from its environment, any of them empty.
// It prints the project whose lead's session runs in <dir> and exits 0 (leadsession.Project), or
// prints nothing and exits 1. Any other number of arguments dies with exitUsage. It writes no file.
func leadProject(c *call, repo iface.Repo) int {
	if len(c.args) != 4 {
		return c.die(exitUsage, fmt.Sprintf("%s, and was given %d arguments", leadProjectUsage, len(c.args)))
	}
	project, ok := leadsession.Project(repo, c.store, leadsession.Session{
		Dir: c.args[0], Agent: c.args[1], GhCaller: c.args[2], Project: c.args[3]})
	if !ok {
		return 1
	}
	if _, err := fmt.Fprintln(c.stdout, project); err != nil {
		return 1
	}
	return 0
}
