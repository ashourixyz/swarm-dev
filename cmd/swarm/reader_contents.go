package main

import (
	"context"
	"errors"
	"math"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// readerContents is the form's name.
const readerContents = "contents"

// _reader contents' exits. Absent is 3, never 1: binary_run's own die (no binary to run) exits 1, and
// bash's pr_contents must read that as a failure, not as an absent file. Unread shares exitUsage's 2,
// as both are a read that did not happen.
const (
	readerContentsExitRead   = 0
	readerContentsExitUnread = 2
	readerContentsExitAbsent = 3
)

// readerContentsArgs and readerContentsWaitArgs are the form's argument counts: <owner/repo> <ref>
// <path>, then optionally <wait>.
const (
	readerContentsArgs     = 3
	readerContentsWaitArgs = 4
)

// readerContentsMinWait is the shortest bound a <wait> gives the read, as merge.sh's within floors
// <seconds> at 1.
const readerContentsMinWait = time.Second

func init() {
	registerReader(readerContents, readerForm{run: func(c *call) int { return readerContentsRun(c, gh.Host{}) }})
}

// readerContentsRun is `_reader contents <owner/repo> <ref> <path> [wait]`, which bash's pr_contents
// (bin/lib/merge.sh) runs: <path> at <ref> in <owner/repo>, read through host by merge.Contents. It
// prints the file's bytes exactly as gh gave them and exits 0. A file gh answers HTTP 404 for prints
// nothing and exits readerContentsExitAbsent. Any other failure prints nothing on stdout, prints
// Contents's text and a LF on stderr when it has any (gh's error, or why gh could not start), and
// exits readerContentsExitUnread. A non-empty <wait> bounds the read at that many seconds, at least
// 1, as within does: a read it cuts short fails, saying "gh api took over <wait>s". With no <wait>,
// or an empty one, the read has no bound, as pr_contents had none. Any other number of arguments, or
// a <wait> that is no finite number, exits exitUsage with one line. It writes no file.
func readerContentsRun(c *call, host iface.CodeHost) int {
	n := len(c.args)
	if n != readerContentsArgs && n != readerContentsWaitArgs {
		return c.die(exitUsage, "_reader contents takes <owner/repo> <ref> <path> [wait], and was given "+strconv.Itoa(n)+" argument(s)")
	}
	repo, ref, path, wait := c.args[0], c.args[1], c.args[2], ""
	if n == readerContentsWaitArgs {
		wait = c.args[3]
	}
	ctx := context.Background()
	if wait != "" {
		bound, ok := readerContentsBound(wait)
		if !ok {
			return c.die(exitUsage, "_reader contents: '"+wait+"' is not a wait in seconds")
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, bound, errors.New("gh api took over "+wait+"s"))
		defer cancel()
	}
	body, err := merge.Contents(ctx, host, repo, path, ref)
	if errors.Is(err, merge.ErrContentsAbsent) {
		return readerContentsExitAbsent
	}
	if err != nil {
		// Contents gives no other error than a *ContentsError, whose Stderr is pr_contents's line; any
		// other is printed whole, so a failure never passes for a read.
		text := err.Error()
		var failed *merge.ContentsError
		if errors.As(err, &failed) {
			text = failed.Stderr
		}
		if text != "" {
			_, _ = c.stderr.Write([]byte(text + "\n"))
		}
		return readerContentsExitUnread
	}
	if _, err := c.stdout.Write(body); err != nil {
		return c.die(readerContentsExitUnread, "_reader contents: cannot print: "+err.Error())
	}
	return readerContentsExitRead
}

// readerContentsBound is how long a <wait> of text lets the read run: text as seconds, fraction kept,
// and readerContentsMinWait for anything shorter, zero and below included. It is false for text that
// is no finite number.
func readerContentsBound(text string) (time.Duration, bool) {
	secs, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsInf(secs, 0) || math.IsNaN(secs) {
		return 0, false
	}
	if secs >= float64(math.MaxInt64)/float64(time.Second) {
		return time.Duration(math.MaxInt64), true
	}
	return max(time.Duration(secs*float64(time.Second)), readerContentsMinWait), true
}
