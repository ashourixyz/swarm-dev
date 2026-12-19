package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/goal"
)

// goalPreflightArgs is how many arguments _goal-preflight takes: <checked> <slug> <story-path> <reply>.
const goalPreflightArgs = 4

func init() {
	// bash's goal_preflight (bin/lib/build.sh) runs it for build_story, step_up, step_up_resume and
	// start_rung (through restart_fresh_ready too), and sets PREFLIGHT_GOAL from its stdout. Its herdr
	// call, the agent list, keeps the signals it had under require_claude, which ran no signalsJobQuit.
	register("_goal-preflight", entry{needsFrame: true, run: goalPreflight})
}

// goalPreflight is the _goal-preflight entry, which bash's goal_preflight runs as `binary_run
// _goal-preflight <checked> <slug> <story-path> <reply>`: <checked> is CLAUDE_CHECKED, <story-path>
// story_path's (empty with goal off, when nothing reads it) and <reply> reply_sentence's. It runs
// goal.Preflight on the board's story file, read through the store, with the goal setting from the frame
// and HERDR_PANE_ID. It prints the goal condition on one line (nothing with goal off) and exits 0.
// A refusal goes on stdout, bare, with exit 1, for bash's die in its caller's shell, as goal_preflight
// died there; a story it cannot read reads as one with no Done when, as awk's failed read did. A
// condition it cannot print dies with 1 on stderr. Any other number of arguments prints one line on
// stdout too and exits exitUsage.
func goalPreflight(c *call) int {
	if len(c.args) != goalPreflightArgs {
		_, _ = fmt.Fprintln(c.stdout, "_goal-preflight takes <checked> <slug> <story-path> <reply>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
		return exitUsage
	}
	checked, slug, path, reply := c.args[0], c.args[1], c.args[2], c.args[3] // outcome-scan: ok _goal-preflight's command line, no file's columns
	text, _ := c.store.ReadFile(c.frame.board + "/stories/" + slug + ".md")  // an unread story has no Done when
	cond, err := goal.Preflight(goal.PreflightIn{
		Goal:    goal.Goal{Slug: slug, Path: path, Text: string(text), Reply: reply, Turns: c.frame.setting("goal")},
		Checked: checked != "", Pane: os.Getenv(startcheckPaneVar), Claude: herdr.Runner{},
	})
	if err != nil {
		_, _ = fmt.Fprintln(c.stdout, err.Error())
		return 1
	}
	if cond == "" {
		return 0
	}
	// A condition bash cannot read would start the builder with no /goal: fail the start instead.
	if _, err := fmt.Fprintln(c.stdout, cond); err != nil {
		return c.die(1, slug+": _goal-preflight could not print its goal condition: "+err.Error())
	}
	return 0
}
