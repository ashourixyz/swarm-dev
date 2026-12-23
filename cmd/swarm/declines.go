package main

import (
	"errors"
	"io/fs"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/review"
)

// declinesArgs is how many arguments _declines takes: <findings.tsv> <pr>.
const declinesArgs = 2

// declinesFailed is _declines' exit code when it cannot read the findings or write the list.
const declinesFailed = 1

func init() {
	// bash's codex_story_prompt ran it; codex-review now reads the log in process (codex_review.go).
	register("_declines", entry{needsFrame: true, run: declines})
}

// declines is the _declines entry, which bash's codex_story_prompt (bin/swarm.sh) ran as
// `binary_run _declines <findings.tsv> <pr>`. It reads <findings.tsv> through the store and prints
// review.Declines of it for <pr>: the findings declined on that PR, one line each. A missing file
// prints nothing. A file it cannot read, and any other number of arguments, fail with one line.
func declines(c *call) int {
	if len(c.args) != declinesArgs {
		return c.die(exitUsage, "_declines takes <findings.tsv> <pr>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	path, pr := c.args[0], c.args[1]
	data, err := c.store.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if err != nil {
		return c.die(declinesFailed, "cannot read "+path+": "+err.Error())
	}
	if _, err := c.stdout.Write([]byte(review.Declines(data, pr))); err != nil {
		return c.die(declinesFailed, "cannot write the declined findings: "+err.Error())
	}
	return 0
}
