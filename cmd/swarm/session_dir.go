package main

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/leadsession"
)

// sessionDirUsage starts the line a run with the wrong arguments dies with.
const sessionDirUsage = "_session-dir takes <cwd> <project-dir> <config-dir> <home>, the middle two empty when unset"

func init() {
	// hooks/lead-session.sh's session_dir runs it with no frame, from the two hooks that act only for
	// the lead, before _lead-project.
	register("_session-dir", entry{run: sessionDir})
}

// sessionDir is the _session-dir entry: _session-dir <cwd> <project-dir> <config-dir> <home>, the hook
// input's cwd and the three values the wrapper reads from its environment. It prints the folder a hook
// looks for the lead from and exits 0 (leadsession.SessionDir), or prints nothing and exits 1. Any other
// number of arguments dies with exitUsage. It writes no file.
func sessionDir(c *call) int {
	if len(c.args) != 4 {
		return c.die(exitUsage, fmt.Sprintf("%s, and was given %d arguments", sessionDirUsage, len(c.args)))
	}
	dir, ok := leadsession.SessionDir(c.store, leadsession.Dirs{
		Cwd: c.args[0], ProjectDir: c.args[1], ConfigDir: c.args[2], Home: c.args[3]})
	if !ok {
		return 1
	}
	if _, err := fmt.Fprintln(c.stdout, dir); err != nil {
		return 1
	}
	return 0
}
