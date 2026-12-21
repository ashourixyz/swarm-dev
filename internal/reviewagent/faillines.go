package reviewagent

// This file is the start brief's FAIL-line paragraph: the tests a PR adds whose FAIL line its body
// lacks, read once at review-agent's start through the code host and matched by faillines.Unchecked,
// the one matcher `swarm.sh findings` and `swarm.sh fail-lines` run too. --next adds nothing: the green
// step's findings prints the same lines each round.

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/faillines"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stackparents"
)

// FailLinesBound bounds each gh read the FAIL-line check makes, as findings bounds its own.
const FailLinesBound = 60 * time.Second

// The paragraph's words: its head over the list, the line a read that failed gives in its place, and
// a stacked parent's line, as findings words it.
const (
	failLinesHead      = "FAIL lines: at this start, each test below is new in the PR and its body has no FAIL line for it, as `swarm.sh findings` will print it in the green step:"
	failLinesNoRun     = "FAIL lines: the check for new tests with no FAIL line in the PR body could not run at this start: "
	failLinesNoRunEnd  = "; the green step's `swarm.sh findings` checks them again."
	failLinesParent    = "  FAIL lines: stacked parent "
	failLinesParentNo  = " not read ("
	failLinesParentEnd = " failed), so its new tests count as this PR's"
)

// The GitHub URL parts a parent's repo is cut from.
const (
	failLinesURLHost = "https://github.com/"
	failLinesURLPull = "/pull/"
)

// failLinesGreen is the green step's first words, which FailLinesInto puts the paragraph before.
const failLinesGreen = "Before you review, wait for the PR's checks to go green."

// FailLines is the start brief's paragraph for the PR at pr whose head is head: a head line, then
// faillines.Unchecked's rules-unchecked line for each new test whose FAIL line the body lacks, after a
// line for each stacked parent that could not be read (its tests then count as this PR's). It is ""
// when every new test has its FAIL line, or the PR adds none. A read of the body or the diff that fails
// gives one line saying the check could not run and why, never an empty list. Each gh read is bounded
// by FailLinesBound.
func FailLines(host iface.CodeHost, pr, head string) string {
	view, why := failLinesGh(host, "pr", "view", pr, "--json", "body")
	var body struct {
		Body string `json:"body"`
	}
	if why == "" && json.Unmarshal(view, &body) != nil {
		why = "gh pr view gave no JSON body"
	}
	var diff []byte
	if why == "" {
		diff, why = failLinesGh(host, "pr", "diff", pr)
	}
	if why != "" {
		return failLinesNoRun + why + failLinesNoRunEnd + "\n"
	}
	var parents, notes strings.Builder
	for _, url := range stackparents.Parents(body.Body, pr) {
		if d, call := failLinesParentDiff(host, url, head); call != "" {
			notes.WriteString(failLinesParent + url + failLinesParentNo + call + failLinesParentEnd + "\n")
		} else {
			parents.WriteString(d + "\n")
		}
	}
	lines := faillines.Unchecked(faillines.PR{Diff: string(diff), Parents: parents.String(), Body: body.Body, URL: pr})
	if len(lines) == 0 {
		return ""
	}
	return failLinesHead + "\n" + notes.String() + strings.Join(lines, "\n") + "\n"
}

// FailLinesInto is brief with para, when it is not "", put before the green step, with a blank line
// after it; a brief with no green step gets it at its end.
func FailLinesInto(brief, para string) string {
	if para == "" {
		return brief
	}
	if i := strings.Index(brief, failLinesGreen); i >= 0 {
		return brief[:i] + para + "\n" + brief[i:]
	}
	return brief + "\n" + para
}

// failLinesParentDiff is the diff of the stacked parent at url from its base to the merge base of its
// head and head, as findings reads it, or the gh call that failed.
func failLinesParentDiff(host iface.CodeHost, url, head string) (string, string) {
	repo := strings.TrimPrefix(url, failLinesURLHost)
	if i := strings.LastIndex(repo, failLinesURLPull); i >= 0 {
		repo = repo[:i]
	}
	repo = "repos/" + repo
	pv, why := failLinesGh(host, "pr", "view", url, "--json", "baseRefName,headRefOid")
	var p struct {
		Base string `json:"baseRefName"`
		Head string `json:"headRefOid"`
	}
	if why != "" || json.Unmarshal(pv, &p) != nil || p.Base == "" || p.Head == "" {
		return "", "gh pr view"
	}
	mb, why := failLinesGh(host, "api", "--jq", ".merge_base_commit.sha", repo+"/compare/"+p.Head+"..."+head)
	if why != "" {
		return "", "gh api compare"
	}
	d, why := failLinesGh(host, "api", "-H", "Accept: application/vnd.github.diff", repo+"/compare/"+p.Base+"..."+atheadTrim(string(mb)))
	if why != "" {
		return "", "gh api compare"
	}
	return atheadTrim(string(d)), ""
}

// failLinesGh runs gh with args under FailLinesBound: its stdout, or why it failed ("" when it exited 0).
func failLinesGh(host iface.CodeHost, args ...string) ([]byte, string) {
	ctx, cancel := context.WithTimeout(context.Background(), FailLinesBound)
	defer cancel()
	r := host.Run(ctx, args...)
	what := "gh " + strings.Join(args[:2], " ")
	switch {
	case r.NoStart != nil:
		return nil, what + " did not start (" + r.NoStart.Error() + ")"
	case r.CutShort:
		return nil, what + " ran past " + FailLinesBound.String()
	case r.Exit != 0:
		why := what + " failed (exit " + strconv.Itoa(r.Exit)
		if first, _, _ := strings.Cut(strings.TrimSpace(string(r.Stderr)), "\n"); first != "" {
			why += ": " + first
		}
		return nil, why + ")"
	}
	return r.Stdout, ""
}
