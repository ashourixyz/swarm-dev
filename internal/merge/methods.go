package merge

// ci_gate's methods mode, `methods <owner/repo>`: the merge method swarm.sh merge uses for the repo,
// read with gh repo view and tried again on a network failure, as merge.sh's net_read tries a read.
// The binary's _ci-gate entry runs it, and merge_pr (bin/lib/merge.sh) calls it.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

func init() { registerMode("methods", methodsMode) }

// methodsFields are the repo settings gh repo view reads, one per method, in the order merge prefers
// them: squash, then a merge commit, then rebase.
const methodsFields = "squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed"

// methodsOrder pairs each of methodsFields with the method merge passes to gh pr merge.
var methodsOrder = []struct{ field, method string }{
	{"squashMergeAllowed", "squash"},
	{"mergeCommitAllowed", "merge"},
	{"rebaseMergeAllowed", "rebase"},
}

// methodsTries is how many reads methods makes when each fails on the network (merge.sh's NET_TRIES).
const methodsTries = 3

// methodsWaits are the seconds before the second and the third read, scaled by the sleep scale
// (clock.Scaled), as merge.sh's nap scales NET_WAITS.
var methodsWaits = []float64{2, 5}

// methodsNetFailed is methods' exit when every read failed on the network (merge.sh's NET_FAILED).
const methodsNetFailed = 5

// methodsNetWords are the words of a failure on the network, as merge.sh's NET_ERRORS lists them,
// matched as whole words in any case, as grep -iw matches them.
var methodsNetWords = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_])(?:timeout|timed out|connection reset|connection refused|EOF|TLS handshake|no such host|server misbehaving|check your internet connection|network is unreachable|stream error)(?:[^\p{L}\p{N}_]|$)`)

// methodsHTTPStatus is an HTTP status in an error, matched as a whole word, as grep -w matches it.
var methodsHTTPStatus = regexp.MustCompile(`(?:^|[^\p{L}\p{N}_])HTTP [0-9]{3}(?:[^\p{L}\p{N}_]|$)`)

// methodsPathWord is a word that holds a /, such as a URL or a repo path.
var methodsPathWord = regexp.MustCompile(`[^\s]*/[^\s]*`)

// methodsNetError reports whether line, gh's error line, is a failure on the network, as merge.sh's
// net_error has it: with every word that holds a / taken out, it names one of methodsNetWords and no
// HTTP status. So a 404, a 422 or a 403 rate limit is not one, and nor is an error about a repo named
// timeout.
func methodsNetError(line string) bool {
	t := methodsPathWord.ReplaceAllString(line, "")
	return !methodsHTTPStatus.MatchString(t) && methodsNetWords.MatchString(t)
}

// methodsMode prints the method merge uses for repo: squash when the repo allows it, else merge, else
// rebase, and an empty line when it allows none. A read whose gh fails on the network (methodsNetError
// over gh's last stderr line) is made again after the next of methodsWaits, methodsTries reads in
// all. When the last fails on the network too, it prints "the read failed on the network after <n>
// tries: <gh's line>" and exits methodsNetFailed. Any other failure, and an answer it cannot read, is
// an error at once, which runMode prints as "error <text>".
func methodsMode(d Deps, repo string, args []string) (int, error) {
	if len(args) != 0 {
		return 0, errors.New("methods takes <owner/repo> alone")
	}
	ctx, h := context.Background(), hostCalls{d.Host}
	for try := 1; ; try++ {
		out, err := h.gh(ctx, "repo", "view", repo, "--json", methodsFields)
		if err == nil {
			return methodsPrint(d, out)
		}
		var failed *Err
		if !errors.As(err, &failed) || !methodsNetError(ghWords(err)) {
			return 0, err
		}
		if try >= methodsTries {
			// The line is the answer; a stdout that cannot take it cannot be told so either.
			_, _ = fmt.Fprintln(d.Stdout, "the read failed on the network after "+strconv.Itoa(try)+" tries: "+ghWords(err))
			return methodsNetFailed, nil
		}
		pause, err := clock.Scaled(methodsWaits[try-1])
		if err != nil {
			return 0, err
		}
		d.Sleep(pause)
	}
}

// methodsPrint prints the method out, gh's answer, allows first in methodsOrder, as Python's truth
// test takes each field, or an empty line for none. An answer that is not a JSON object, or that
// lacks a field, is an Err naming it.
func methodsPrint(d Deps, out string) (int, error) {
	answer, err := Loads(out)
	if err != nil {
		return 0, errf("unreadable answer for the merge methods: %v", err)
	}
	o, ok := answer.(*Object)
	if !ok {
		return 0, errf("unreadable answer for the merge methods: the answer is not an object")
	}
	method := ""
	for _, m := range methodsOrder {
		v, ok := o.Get(m.field)
		if !ok {
			return 0, errf("unreadable answer for the merge methods: no %s", m.field)
		}
		if pyTruthy(v) {
			method = m.method
			break
		}
	}
	// The method is the line; a stdout that cannot take it cannot be told so either.
	_, _ = fmt.Fprintln(d.Stdout, method)
	return 0, nil
}
