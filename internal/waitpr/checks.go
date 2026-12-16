// Package waitpr is wait-pr's rules, ported from bin/lib/merge.sh's wait_pr. Nothing runs it yet:
// wait-pr-switch wires it into the binary's wait-pr entry.
package waitpr

// wait-pr's two reads of a head's checks: the check read, ci_gate head on the head (wait_pr's REST
// pass), and the GraphQL pass, ci_gate poll on the PR (pr_poll_graphql's pr arm). Each runs ci_gate in
// process through ChecksDeps.CIGate, under one bound (bound.go). What the loop does with their answers
// (the budget kept, the fallback said once, the note printed once, the pause) is the loop's.

import (
	"context"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The GraphQL pass's codes, as pr_poll_graphql returns them: an answer, or a fall back to REST's reads.
// A pass its time cut is BoundCut.
const (
	ChecksAnswered = 0
	ChecksFellBack = 1
)

// ChecksNoVerdict is a GraphQL pass's Verdict when it judged no commit.
const ChecksNoVerdict = -1

// ci_gate poll's exits beside head's (internal/merge's pollUnjudged and pollREST).
const (
	checksUnjudged = 4
	checksREST     = 5
)

// checksNone is the argument ci_gate poll reads as empty.
const checksNone = "-"

// checksWhyChars is POLL_WHY_CHARS: the most of a fallback's reason the pass gives.
const checksWhyChars = 200

// checksRateLimit marks a fallback for GraphQL's budget: its budget gone, or GitHub's per-minute limit.
var checksRateLimit = regexp.MustCompile(`[Rr]ate [Ll]imit`)

// checksBudgetPart is one field of a budget line, as rate_parse takes it.
var checksBudgetPart = regexp.MustCompile(`^[0-9]{1,12}$`)

// checksAged is a whole number of seconds in the age note.
var checksAged = regexp.MustCompile(`^[0-9]+$`)

// ChecksDeps is what the check read and the GraphQL pass work through.
type ChecksDeps struct {
	// CIGate runs ci_gate's command line, run.Args, under ctx, with run.Host as its code host and
	// run.Getenv as its environment, writes its lines to stdout and returns its exit. wait-pr-switch
	// fills it with merge.CIGate, ctx as its Context.
	CIGate func(ctx context.Context, run ChecksGate, stdout io.Writer) int
	// Host is the conditional host (cmd/swarm's ghEnvHosts): its REST reads are conditional and leave
	// the budget in .swarm/gh-rate. Each call wraps it in the call's bound.
	Host iface.CodeHost
	// Store reads and empties the age note.
	Store iface.Store
	// Getenv is the process's environment.
	Getenv func(key string) string
	// PollGetenv is Getenv with the poll cache on for entries under seconds old and its age note at
	// ageFile (cmd/swarm's ghEnvPollGetenv): the overlay a check read passes while the share is on.
	PollGetenv func(seconds int, ageFile string) func(key string) string
	// Context is the wait's own, which a stop ends; nil is context.Background.
	Context context.Context
}

// ChecksGate is one ci_gate call: its arguments, the host it reads through and its environment.
type ChecksGate struct {
	Args   []string
	Host   iface.CodeHost
	Getenv func(key string) string
}

// ChecksCall is one read of PR N of Repo. Head is the head to judge, "" before the head read found
// one, and Want the start of the SHA --head waits for, "" for none. Memo is the expected-workflow
// memo, read once a wait. Expect is ci_gate head's <base> <pr> <changed> <memo>, nil when the head
// read took no changed file count. Left is the time left. Share is the poll cache's max age
// (ChecksShare), and AgeFile the age note it is read back from.
type ChecksCall struct {
	Repo, N, Head, Want, Memo string
	Expect                    []string
	Left                      time.Duration
	Share                     int
	AgeFile                   string
}

// ChecksRead is a check read's answer: ci_gate head's exit (BoundCut when the time cut it), its first
// line, the lines after it (its `not waited on:` line, kept apart so the loop prints it once) and the
// age note: how many seconds old the poll cache's entry was that stood in for the read, 0 for none.
type ChecksRead struct {
	Code int
	Why  string
	Note string
	Aged int
}

// ChecksPass is a GraphQL pass's answer. Code is ChecksAnswered, ChecksFellBack or BoundCut. An
// answer has Head, the PR's head fields as wait-pr's REST head read gives them, and Verdict and Why,
// ci_gate head's exit and lines on the commit it judged (ChecksNoVerdict when it judged none). Rate is
// the budget the reply gave, `<remaining> <limit> <reset epoch>`, "" for none. A fallback has Why
// FellBack (its last line, cut to checksWhyChars), Replied when a reply came back all the same (past
// one page), whose points count, and Spent when the fallback is for GraphQL's budget.
type ChecksPass struct {
	Code     int
	Head     string
	Verdict  int
	Why      string
	Rate     string
	Replied  bool
	Spent    bool
	FellBack string
}

// ChecksShare is the poll cache's max age: under the shorter of a poll and a retry pause, so a lone
// wait never reads its own entry, and 0, off, for a pause of a second or less, or under WAIT_PR_FRESH
// (fresh), merge's own wait.
func ChecksShare(poll, retry int, fresh bool) int {
	if fresh {
		return 0
	}
	return max(min(poll, retry)-1, 0)
}

// Checks is the check read: ci_gate head on c.Head, with c.Expect, through the conditional host. While
// the share is on it passes the poll cache's overlay, empties the age note first and reads it back
// after, as wait_pr's `: > age` and `read -r aged` do.
func (d ChecksDeps) Checks(c ChecksCall) ChecksRead {
	getenv := d.Getenv
	if c.Share > 0 {
		getenv = d.PollGetenv(c.Share, c.AgeFile)
		_ = d.Store.WriteFile(c.AgeFile, nil) // as `: > age`: one not emptied reads back as before
	}
	args := append([]string{"head", c.Repo, c.Head}, c.Expect...)
	out, code := d.checksGate(args, getenv, c.Left)
	r := ChecksRead{Code: code}
	r.Why, r.Note, _ = strings.Cut(out, "\n")
	if c.Share > 0 {
		r.Aged = d.checksAged(c.AgeFile)
	}
	return r
}

// checksAged is the age note's first line as whole seconds, or 0 when it is missing or not a number.
func (d ChecksDeps) checksAged(path string) int {
	b, err := d.Store.ReadFile(path)
	if err != nil {
		return 0
	}
	line, _, _ := strings.Cut(string(b), "\n")
	line = strings.Trim(line, " \t")
	if !checksAged.MatchString(line) {
		return 0
	}
	n, err := strconv.Atoi(line)
	if err != nil {
		return 0
	}
	return n
}

// GraphQL is the GraphQL pass: ci_gate poll on PR c.N, its REST reads conditional and its environment
// the process's, since a GraphQL read is never shared. A first read (no head) passes the memo; a later
// one the memo, base and changed file count the head read took, when it took them.
func (d ChecksDeps) GraphQL(c ChecksCall) ChecksPass {
	args := []string{"poll", c.Repo, c.N, checksOr(c.Head), checksOr(c.Want)}
	switch {
	case c.Head == "":
		args = append(args, checksOr(c.Memo))
	case len(c.Expect) == 4:
		args = append(args, c.Expect[3], c.Expect[0], c.Expect[2])
	default:
		args = append(args, checksNone)
	}
	out, code := d.checksGate(args, d.Getenv, c.Left)
	switch {
	case code == BoundCut:
		return ChecksPass{Code: BoundCut, Verdict: ChecksNoVerdict}
	case code < 0 || code > checksREST:
		// No answer: no mode ran, or one that died.
		out, code = "ci_gate poll exited "+strconv.Itoa(code), checksREST
	}
	p := ChecksPass{Verdict: ChecksNoVerdict, Rate: checksRate(out)}
	if code == checksREST {
		return checksFallBack(p, out)
	}
	// ci_gate poll's lines: the budget, the head fields, then its verdict.
	if _, rest, ok := strings.Cut(out, "\n"); ok {
		out = rest
	}
	p.Head, p.Why, _ = strings.Cut(out, "\n")
	if code != checksUnjudged {
		p.Verdict = code
	}
	return p
}

// checksFallBack is p for a pass that falls back to REST's reads, out being ci_gate poll's lines.
func checksFallBack(p ChecksPass, out string) ChecksPass {
	p.Code, p.Replied = ChecksFellBack, p.Rate != ""
	why := out[strings.LastIndex(out, "\n")+1:]
	why = strings.TrimPrefix(why, "error ")
	if r := []rune(why); len(r) > checksWhyChars {
		why = string(r[:checksWhyChars])
	}
	p.FellBack, p.Spent = why, checksRateLimit.MatchString(why)
	return p
}

// checksRate is poll_rate: the first line of out that is a budget, three whole numbers of up to 12
// digits, else "".
func checksRate(out string) string {
	for line := range strings.SplitSeq(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && checksBudgetPart.MatchString(f[0]) && checksBudgetPart.MatchString(f[1]) &&
			checksBudgetPart.MatchString(f[2]) {
			return line
		}
	}
	return ""
}

// checksGate runs args through d.CIGate under the bound for left, the conditional host wrapped in that
// bound, and gives its output with its trailing newlines cut, as $( ) gives it, and its exit.
func (d ChecksDeps) checksGate(args []string, getenv func(string) string, left time.Duration) (string, int) {
	parent := d.Context
	if parent == nil {
		parent = context.Background()
	}
	out, code := boundRun(parent, left, func(ctx context.Context, stdout io.Writer) int {
		return d.CIGate(ctx, ChecksGate{Args: args, Host: boundHost{host: d.Host, ctx: ctx}, Getenv: getenv}, stdout)
	})
	return strings.TrimRight(out, "\n"), code
}

// checksOr is s, or the argument ci_gate poll reads as empty.
func checksOr(s string) string {
	if s == "" {
		return checksNone
	}
	return s
}
