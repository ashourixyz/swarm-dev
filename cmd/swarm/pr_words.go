package main

import (
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

// prWordsFailed is _pr-words' exit code for a value it cannot read or words it cannot print, so
// pr_words, which exits on it, never takes a failed read for a story with no PR.
const prWordsFailed = 1

func init() {
	// bash's pr_words (bin/lib/lifecycle.sh) runs it, for review_heads and story_prs. It needs no frame:
	// it reads nothing but its stdin.
	register("_pr-words", entry{run: prWords})
}

// prWords is the _pr-words entry, which bash runs as `binary_run _pr-words` with a prs: value on stdin.
// It prints storyprs.Words' URLs on one line, space-separated, or nothing when the value has none, and
// exits 0 either way. It writes no file. Given an argument it exits exitUsage, and when stdin or stdout
// fails prWordsFailed, each with one line on stderr.
func prWords(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_pr-words takes no argument, the prs: value on stdin, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	value, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(prWordsFailed, "_pr-words cannot read the value: "+err.Error())
	}
	words := storyprs.Words(string(value))
	if len(words) == 0 {
		return 0
	}
	if _, err := io.WriteString(c.stdout, strings.Join(words, " ")+"\n"); err != nil {
		return c.die(prWordsFailed, "_pr-words cannot print the URLs: "+err.Error())
	}
	return 0
}
