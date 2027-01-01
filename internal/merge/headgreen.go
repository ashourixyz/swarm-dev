package merge

// merge's read of whether its head is green: bin/lib/merge.sh's head_green and ci_green, rule for
// rule, and merge_pr's three lines after them, which turn the read into a refusal or print its note.
// One GraphQL poll first, as wait-pr's is (ci_gate poll, in process), else ci_gate head by REST,
// read again on a network error. The binary's merge (cmd/swarm/merge.go) runs it.

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// HeadGreenWait is MERGE_GRAPHQL_SECONDS: how long the GraphQL read may take before REST reads in
// its place.
const HeadGreenWait = 120 * time.Second

// headGreenWhyChars is POLL_WHY_CHARS: the most of a failed GraphQL read's reason the stderr line says.
const headGreenWhyChars = 200

// headGreenMemo is the memo's folder in the temp folder, as head_green's mktemp names it, and the
// memo's own name in it.
const (
	headGreenMemoDir  = "swarm-head-green.*"
	headGreenMemoFile = "memo"
)

// headGreenLoop is the loop the stderr lines name.
const headGreenLoop = "merge"

// HeadGreenCall is one read of head Head of PR N of Repo, into Base, changing Changed files, and what it
// reads through. Due and Keep are internal/ghrate's, which this package may not import.
type HeadGreenCall struct {
	Repo, Head, Base, N, Changed string
	// Gate is what ci_gate's poll and head modes run with. Its Context bounds both reads, its Store
	// holds the memo, its Stdout takes the note a green head prints and its Stderr the reads' lines.
	Gate Deps
	// PollHost is the GraphQL read's host: its REST reads conditional on .swarm/gh-etag, as
	// pr_poll_graphql's env makes them. The REST read goes through Gate.Host.
	PollHost iface.CodeHost
	// Due is poll_graphql_due for loop merge (ghrate's Loop.GraphQLDue): false when gh_api's rule gives
	// REST. It says on stderr itself when that is for a nearly spent budget.
	Due func() bool
	// Keep is rate_keep_graphql (ghrate's File.KeepGraphQL): it keeps the budget the reply gave.
	Keep func(left, limit, reset string)
	// Nap is NetRead's nap between tries (clock.Nap, scaled).
	Nap func(seconds float64) error
	// Wait bounds the GraphQL read; 0 is HeadGreenWait.
	Wait time.Duration
}

// HeadGreen is merge_pr's check of its head: "" when the head is green, having printed on Gate.Stdout
// the lines after the verdict's first (its `not waited on:` line), else the refusal: `cannot tell
// whether the head <h7> is green: <why>; run swarm.sh merge again` when every try failed on the
// network, and `the head <h7> is not green: <lines joined by '; '>` for any other read that is not
// green.
func HeadGreen(c HeadGreenCall) string {
	v := HeadGreenRead(c)
	h7 := cutRunes(c.Head, shortSHA)
	switch {
	case v.code == NetFailed:
		return "cannot tell whether the head " + h7 + " is green: " + v.Why + "; run swarm.sh merge again"
	case v.code != 0:
		return "the head " + h7 + " is not green: " + v.Why
	}
	return ""
}

// HeadGreenVerdict is one read's answer: Why is "" for a green head, else the red and waiting checks on
// one line, or with Unread the error that left the read with no verdict.
type HeadGreenVerdict struct {
	Why    string
	Unread bool
	code   int
}

// HeadGreenRead is HeadGreen's read, which swarm.sh ready takes too, as it words a read that failed apart
// from a check that is not green. A green head's note goes to Gate.Stdout, as HeadGreen says.
func HeadGreenRead(c HeadGreenCall) HeadGreenVerdict {
	why, code := c.headGreenRead()
	if code != 0 {
		if code != NetFailed {
			why = strings.ReplaceAll(why, "\n", "; ")
		}
		return HeadGreenVerdict{Why: why, Unread: code != headRed && code != headWaiting, code: code}
	}
	if _, note, ok := strings.Cut(why, "\n"); ok {
		printLine(c.Gate, note)
	}
	return HeadGreenVerdict{}
}

// headGreenRead is head_green: the GraphQL poll's verdict when it stands, else ci_green's. It gives
// the lines as $( ) gives them, trailing newlines cut, and the exit.
func (c HeadGreenCall) headGreenRead() (string, int) {
	if why, code, ok := c.headGreenPoll(); ok {
		return why, code
	}
	return c.headGreenREST()
}

// headGreenPoll is head_green's GraphQL read: ci_gate poll on the head, with a memo of its own, under
// c.Wait. ok is false when ci_green reads in its place: the memo cannot be made, Due gives REST, the
// read is cut, it fails (said on stderr, as wait-pr says it), its verdict is past
// CI_GATE_ERROR, or it is CI_GATE_ERROR on the network. The budget a reply gave is kept, cut reads
// aside.
func (c HeadGreenCall) headGreenPoll() (why string, code int, ok bool) {
	dir, err := c.Gate.Store.MkdirTemp("", headGreenMemoDir)
	if err != nil {
		return "", 0, false
	}
	// As head_green's rm -f: a memo left behind changes no answer.
	defer func() { _ = c.Gate.Store.RemoveAll(dir) }()
	if !c.Due() {
		return "", 0, false
	}
	ctx, cancel := context.WithTimeout(cigateContext(c.Gate), cmp.Or(c.Wait, HeadGreenWait))
	defer cancel()
	var out bytes.Buffer
	d := c.Gate
	d.Host, d.Context, d.Stdout = c.PollHost, ctx, &out
	code = CIGate(d, []string{"poll", c.Repo, c.N, c.Head, pollGQLNone, filepath.Join(dir, headGreenMemoFile), c.Base, c.Changed})
	if ctx.Err() != nil {
		return "", 0, false
	}
	lines := strings.TrimRight(out.String(), "\n")
	rate := append(headGreenRate(lines), "", "", "")
	c.Keep(rate[0], rate[1], rate[2])
	if code == pollREST {
		failed := strings.TrimPrefix(lines[strings.LastIndex(lines, "\n")+1:], "error ")
		_, _ = fmt.Fprintf(c.Gate.Stderr, "swarm: %s: the GraphQL read of %s failed (%s), so polls read it by REST until one succeeds\n",
			headGreenLoop, c.Repo, cutRunes(failed, headGreenWhyChars))
		return "", 0, false
	}
	// poll's lines: the budget, the head fields, then its verdict. One line alone is all three's.
	if _, after, found := strings.Cut(lines, "\n"); found {
		lines = after
	}
	_, why, _ = strings.Cut(lines, "\n")
	if code > ciError || code == ciError && NetError(why[strings.LastIndex(why, "\n")+1:]) {
		return "", 0, false
	}
	return why, code, true
}

// headGreenRate is poll_rate's fields: those of the first line of out that is a budget, three whole
// numbers of 1 to 12 digits split on spaces and tabs, as rate_parse reads one; nil when none is.
func headGreenRate(out string) []string {
	for line := range strings.SplitSeq(out, "\n") {
		f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(f) == 3 && headGreenNumber(f[0]) && headGreenNumber(f[1]) && headGreenNumber(f[2]) {
			return f
		}
	}
	return nil
}

// headGreenNumber reports whether s is 1 to 12 digits.
func headGreenNumber(s string) bool {
	return len(s) >= 1 && len(s) <= 12 && strings.Trim(s, "0123456789") == ""
}

// headGreenREST is ci_green: ci_gate head on the head with its base, number and file count, its
// stderr passed on, read again through NetRead with no bound but Gate.Context's when it exits
// CI_GATE_ERROR on the network. A red or pending head is no error, and is never read again. A nap
// that fails ends the read as one that failed on the network every try, naming why: no verdict
// came, and the refusal asks for another run.
func (c HeadGreenCall) headGreenREST() (string, int) {
	o := NetReadOpts{Unbound: true, Code: ciError, Nap: c.Nap}
	got, err := NetRead(cigateContext(c.Gate), o, func(ctx context.Context) NetTry {
		var out, errs bytes.Buffer
		d := c.Gate
		d.Context, d.Stdout, d.Stderr = ctx, &out, &errs
		code := CIGate(d, []string{"head", c.Repo, c.Head, c.Base, c.N, c.Changed})
		return NetTry{Stdout: out.String(), Stderr: errs.String(), Code: code}
	})
	if err != nil {
		return "the read stopped between tries: " + err.Error(), NetFailed
	}
	// As net_read's cat: a stream that cannot take the lines cannot be told so.
	_, _ = io.WriteString(c.Gate.Stderr, got.Stderr)
	return strings.TrimRight(got.Stdout, "\n"), got.Code
}
