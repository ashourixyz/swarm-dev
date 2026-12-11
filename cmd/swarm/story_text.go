package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/storytext"
)

func init() {
	// bash's story_text (bin/lib/agents.sh) runs it, for outcomes, dataset, flow_sections and the
	// step-up brief.
	register("_story-text", entry{needsFrame: true, run: func(c *call) int { return storyText(c, git.Repo{}) }})
}

// storyText is the _story-text entry, which bash runs as `binary_run _story-text <slug>`. It prints
// storytext.Text's bytes for <slug> under the frame's board, unchanged, and exits 0. A story that is
// absent, or a read that failed, prints nothing and exits 0 too, as story_text's `|| return 0` and
// `|| true` did. Any other number of arguments exits exitUsage with one line, and so does a stdout
// that fails to take the text, so a caller never reads a cut story as the whole.
func storyText(c *call, repo iface.Repo) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_story-text takes one <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	text, _ := storytext.Text(c.store, repo, c.frame.board, c.args[0])
	if _, err := c.stdout.Write(text); err != nil {
		return c.die(exitUsage, "_story-text: cannot print: "+err.Error())
	}
	return 0
}
