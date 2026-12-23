package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

func init() {
	// bash's step_up_story (bin/lib/lifecycle.sh) runs it for step_up and step_up_resume; the top-rung hold
	// (internal/leadblock's Hold) calls stepup.Story in-process.
	register("_step-up-story", entry{needsFrame: true, run: stepUpStory})
}

// stepUpStory is the _step-up-story entry, `binary_run _step-up-story <slug>`: internal/stepup's Story
// over the frame's board, repos_dir, AGENT_KINDS and EVENTS_LOG. It prints the story's repo dir, its open
// PR's URL (an empty line for none) and gh's list of its PRs, each on its own line, the list last, and
// exits 0. A refusal goes on stdout, bare, with exit 1, for bash's die in its caller's shell, as
// step_up_story died there. Any number of arguments but one prints one line on stdout too and exits
// exitUsage.
func stepUpStory(c *call) int {
	if len(c.args) != 1 {
		_, _ = io.WriteString(c.stdout, "_step-up-story takes one <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)\n")
		return exitUsage
	}
	b, err := stepup.Story(stepup.StoryDeps{
		FM:       frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		ReposDir: c.frame.setting(reposDirKey), Kinds: c.frame.agentKinds, EventsLog: c.frame.eventsLog, HoldExit: holdFailed,
		Repo: git.Repo{}, Host: gh.Host{Group: true}, Stderr: c.stderr,
	}, c.args[0])
	if err != nil {
		_, _ = io.WriteString(c.stdout, err.Error()+"\n")
		return 1
	}
	// A list bash cannot read would step up with no STEP_PR: fail the step-up instead.
	if _, err := io.WriteString(c.stdout, b.Src+"\n"+b.PR+"\n"+b.PRs+"\n"); err != nil {
		return c.die(1, "step-up: "+c.args[0]+": _step-up-story could not print the story's build: "+err.Error())
	}
	return 0
}
