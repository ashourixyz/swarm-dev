package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reconcile"
)

// combinedIntoUsage names _combined-into's one argument in its usage line.
const combinedIntoUsage = "_combined-into takes <pr-url>"

// combinedIntoGhBound bounds each of _combined-into's two gh reads on its own.
const combinedIntoGhBound = 30 * time.Second

// combinedIntoHost is the host both reads go to: the one reconcile.ParsePR takes a URL on, whatever
// GH_HOST names.
const combinedIntoHost = "github.com"

// _combined-into's exits, one per outcome, so bash reads the outcome on the code alone. Unread shares
// exitUsage's 2: bash reads any exit but 0 and 1 as unread, and leaves the story as it is.
const (
	combinedIntoExitInto   = 0
	combinedIntoExitNone   = 1
	combinedIntoExitUnread = 2
)

func init() {
	// reconcile_board (bin/lib/board.sh) runs it on a PR that closed unmerged, before it reopens the story.
	register("_combined-into", entry{needsFrame: true, run: func(c *call) int {
		return combinedIntoCmd(c, gh.Host{})
	}})
}

// combinedIntoCmd is the _combined-into entry, which bash runs as `binary_run _combined-into <pr-url>`
// for a PR that closed unmerged. It reads who closed the PR and the PR's comments through host, each
// read under its own deadline, and judges them with reconcile.Combined. It prints `combined <n>` and
// exits 0 when the closer said the PR was combined into #<n>, `none` and exits 1 when no comment of the
// closer's says so, or when the one that does names the PR itself, and `unread` and exits 2, with why
// on stderr, when a read failed. A URL that is not a GitHub PR's, or any other number of arguments,
// exits exitUsage and prints nothing on stdout. It writes no file.
func combinedIntoCmd(c *call, host iface.CodeHost) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, combinedIntoUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	pr, err := reconcile.ParsePR(c.args[0])
	if err != nil {
		return c.die(exitUsage, "_combined-into: "+err.Error())
	}
	closer, comments, readErr := combinedIntoRead(host, pr)
	got := reconcile.Combined(closer, comments, readErr)
	if got.Outcome == reconcile.Into && got.Into == pr.Number {
		got = reconcile.Result{Outcome: reconcile.None} // a PR combined into itself went nowhere
	}
	line, code := "none", combinedIntoExitNone
	switch got.Outcome {
	case reconcile.Into:
		line, code = "combined "+strconv.Itoa(got.Into), combinedIntoExitInto
	case reconcile.Unread:
		line, code = "unread", combinedIntoExitUnread
		_, _ = fmt.Fprintln(c.stderr, "swarm: _combined-into: "+readErr.Error())
	}
	if _, err := fmt.Fprintln(c.stdout, line); err != nil {
		return c.die(combinedIntoExitUnread, "_combined-into: writing its line: "+err.Error())
	}
	return code
}

// combinedIntoRead reads the login that closed pr and pr's comments, oldest first. The error names the
// first read that failed. The comments are not read once the closer's read failed, nor when GitHub
// names no closer (closed_by is null), since reconcile.Combined counts no comment then.
func combinedIntoRead(host iface.CodeHost, pr reconcile.PR) (string, []reconcile.Comment, error) {
	issue := "repos/" + pr.Owner + "/" + pr.Repo + "/issues/" + strconv.Itoa(pr.Number)
	out, err := combinedIntoGh(host, issue)
	if err != nil {
		return "", nil, err
	}
	closer, err := reconcile.Closer(out)
	if err != nil {
		return "", nil, fmt.Errorf("gh api %s: %w", issue, err)
	}
	if closer == "" {
		return "", nil, nil // GitHub names no closer, so no comment can count: the comments go unread
	}
	out, err = combinedIntoGh(host, issue+"/comments?per_page=100", "--paginate")
	if err != nil {
		return "", nil, err
	}
	comments, err := reconcile.Comments(out)
	if err != nil {
		return "", nil, fmt.Errorf("gh api %s/comments: %w", issue, err)
	}
	return closer, comments, nil
}

// combinedIntoGh runs one gh api read of path on combinedIntoHost, with flags before the path, under
// combinedIntoGhBound, and gives its stdout, or why it failed.
func combinedIntoGh(host iface.CodeHost, path string, flags ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), combinedIntoGhBound)
	defer cancel()
	args := append(append([]string{"api"}, flags...), path, "--hostname", combinedIntoHost)
	got := host.Run(ctx, args...)
	switch {
	case got.NoStart != nil:
		return nil, fmt.Errorf("gh could not start: %w", got.NoStart)
	case got.CutShort:
		return nil, errors.New("gh api " + path + " ran past " + combinedIntoGhBound.String())
	case got.Exit != 0:
		return nil, errors.New("gh api " + path + " failed (exit " + strconv.Itoa(got.Exit) + ")")
	}
	return got.Stdout, nil
}
