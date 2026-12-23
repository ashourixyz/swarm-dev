package main

// The _epic-env entry: bash's epic_env (bin/lib/build.sh), which upgrade_env runs, through
// internal/conduct's EpicEnv and story_env's storyEnvNames. The conduct entry (conduct.go) runs EpicEnv
// in process.

import (
	"fmt"
	"os"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/conduct"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

func init() {
	register("_epic-env", entry{needsFrame: true, run: func(c *call) int { return epicEnvCmd(c, os.Environ()) }})
}

// epicEnvCmd is `_epic-env <epic>`, an empty <epic> the backlog: conduct.EpicEnv over the frame's board
// and AGENT_KINDS, each story checked by storyEnvNames over environ, swarm.sh's environment. It prints
// the names with no newline (nothing for none) and exits 0, or prints the refusal on stdout, where both
// bash callers take it for their die, and exits 1.
func epicEnvCmd(c *call, environ []string) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, fmt.Sprintf("_epic-env takes <epic>, empty for the backlog, and was given %d argument(s)", len(c.args)))
	}
	l, err := agentenv.Load()
	if err != nil {
		return c.die(1, err.Error())
	}
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	names, err := conduct.EpicEnv(r, strings.Fields(c.frame.agentKinds), c.args[0], func(story string) (string, error) {
		return storyEnvNames(c, l, story, environ)
	})
	if err != nil {
		_, _ = fmt.Fprintln(c.stdout, err)
		return 1
	}
	if _, err := fmt.Fprint(c.stdout, names); err != nil {
		return 1
	}
	return 0
}
