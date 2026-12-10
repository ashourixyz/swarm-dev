package main

import (
	"context"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/finish"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// finishOpenUsage is the one line a call with the wrong arguments prints.
const finishOpenUsage = "_finish-open takes <epic> [<story> <owner/repo> <prs|->]..."

// finishOpenNoPRs is a story's <prs> when its prs: names none.
const finishOpenNoPRs = "-"

// finishOpenStory is how many arguments give one story: its slug, its owner/repo and its prs.
const finishOpenStory = 3

// finishOpenRefused is _finish-open's exit when a story PR is open or could not be read: finish_item
// then stops, and opens no board PR.
const finishOpenRefused = 1

func init() {
	// finish_item (bin/lib/board.sh) runs it on an epic, before remove_item opens the board PR.
	register("_finish-open", entry{needsFrame: true, run: func(c *call) int { return finishOpen(c, gh.Host{}) }})
}

// finishOpen is the _finish-open entry, which finish_item runs as `binary_run _finish-open <epic>
// [<story> <owner/repo> <prs|->]...`, three arguments for each story that counts in the epic: <prs> is
// its prs: value as the board has it, split as pr_words splits it (frontmatter.PRWords), or - for none. It prints nothing and exits 0 when none of them has an
// open PR. Otherwise it exits finishOpenRefused with one line naming each open PR (finish.Refusal), or
// saying which read failed. Arguments in any other shape exit exitUsage with one line.
func finishOpen(c *call, host iface.CodeHost) int {
	if len(c.args) == 0 || (len(c.args)-1)%finishOpenStory != 0 {
		return c.die(exitUsage, finishOpenUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	var stories []finish.Story
	for i := 1; i < len(c.args); i += finishOpenStory {
		if !mergeWaiterRepo.MatchString(c.args[i+1]) {
			return c.die(exitUsage, finishOpenUsage+": <owner/repo> is not '"+c.args[i+1]+"'")
		}
		s := finish.Story{Slug: c.args[i], Repo: c.args[i+1]}
		if p := c.args[i+2]; p != finishOpenNoPRs {
			s.PRs = frontmatter.PRWords(p)
		}
		stories = append(stories, s)
	}
	open, err := finish.Open(context.Background(), host, stories)
	if err != nil {
		return c.die(finishOpenRefused, "finish: "+err.Error())
	}
	if len(open) > 0 {
		return c.die(finishOpenRefused, finish.Refusal(c.args[0], open))
	}
	return 0
}
