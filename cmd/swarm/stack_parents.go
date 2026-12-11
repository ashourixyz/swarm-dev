package main

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/stackparents"
)

func init() {
	// Nothing in bin/ runs it since swarm.sh findings moved to Go: internal/findings calls
	// stackparents.Parents itself. Its tests still pin the parents it prints.
	register("_stack-parents", entry{run: stackParents})
}

// stackParents is the _stack-parents entry, which bash's fail_lines ran as `binary_run _stack-parents`
// with `gh pr view --json body,url`'s JSON on stdin. It prints each parent PR URL that
// stackparents.Parents finds in the body, one a line, and exits 0; it prints nothing for a PR that is
// not stacked. It writes no file. With any argument, a stdin that is not that JSON, or a stdout that
// fails, it exits exitUsage with one line.
func stackParents(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_stack-parents takes no arguments, and was given "+strconv.Itoa(len(c.args)))
	}
	var pr struct {
		Body string `json:"body"`
		URL  string `json:"url"`
	}
	if err := json.NewDecoder(c.stdin).Decode(&pr); err != nil {
		return c.die(exitUsage, "_stack-parents: stdin is not gh pr view's body and url JSON: "+err.Error())
	}
	var out strings.Builder
	for _, u := range stackparents.Parents(pr.Body, pr.URL) {
		out.WriteString(u + "\n")
	}
	if _, err := io.WriteString(c.stdout, out.String()); err != nil {
		return c.die(exitUsage, "_stack-parents: cannot print: "+err.Error())
	}
	return 0
}
