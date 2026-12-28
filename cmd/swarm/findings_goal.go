package main

import (
	"os"

	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/goal"
)

// findingsGoalWords are _findings-goal's arguments, each named as its bash arm named it.
var findingsGoalWords = []string{"slug", "since", "goal file", "from"}

// findingsGoalSetting is the setting whose N is the goal's turn bound.
const findingsGoalSetting = "goal"

func init() {
	// tell's `swarm.sh _findings-goal` runs it through bin/swarm.sh's dispatch, which adds reply_sentence
	// as <reply>.
	register("_findings-goal", entry{needsFrame: true, run: func(c *call) int {
		signalsKeepBackground()
		return findingsGoal(c)
	}})
}

// findingsGoal is `_findings-goal <slug> <since> <goal file> <from>`: it writes goal.Findings for <from>
// (review, else the conductor), what a builder replies (brief.ReplySentence) and the goal setting to
// <goal file>, then runs _send-goal's sendGoal in findings mode for <slug> since <since>, to TELL_PANE
// (else own_target's pane), which types the file's /goal. It exits as sendGoal does; a missing or empty
// argument, or a goal file it cannot write, exits 1 naming it. It ignores any more arguments.
func findingsGoal(c *call) int {
	for i, word := range findingsGoalWords {
		if _, ok := frameArmArg(c, i+1, word); !ok {
			return 1
		}
	}
	slug, since, file, from := c.args[0], c.args[1], c.args[2], c.args[3] // outcome-scan: ok _findings-goal's command line, no file's columns
	text := goal.Findings(from, brief.ReplySentence(), c.frame.setting(findingsGoalSetting))
	if err := c.store.WriteFile(file, []byte(text)); err != nil {
		return c.die(1, "_findings-goal: the goal file "+file+" could not be written: "+err.Error())
	}
	c.args = []string{slug, file, goal.KindFindings, since, os.Getenv("TELL_PANE")}
	return sendGoal(c)
}
