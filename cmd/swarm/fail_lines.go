package main

import (
	"context"
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/faillines"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stackparents"
)

// failLinesName is the entry's name: swarm.sh fail-lines, which bin/swarm.sh's dispatch runs in the
// binary through its marker bin/ported/fail-lines.
const failLinesName = "fail-lines"

// failLinesUsage is the line a missing or empty <body-file>, or a second argument, dies with.
const failLinesUsage = "usage: swarm.sh fail-lines <body-file>"

// The entry's exits past 0 (every new test has its FAIL line): 1 when it printed a rules-unchecked
// line, and 2, as exitUsage is, when it could not check: a body file, a checkout or a base it cannot read.
const (
	failLinesFound  = 1
	failLinesFailed = exitUsage
)

// failLinesURL stands for the PR's URL in each line, since the PR may not be open yet.
const failLinesURL = "<PR URL>"

// failLinesGitBound bounds each git run: a local read, or the fetch of a stacked parent's branches.
const failLinesGitBound = 60 * time.Second

// failLinesGhBound bounds each gh call, as findings bounds its own.
const failLinesGhBound = 60 * time.Second

// failLinesDiff is the start of each git diff the entry reads: plain text with a/ and b/ before each
// path and renames found, whatever the user's diff config says, as gh pr diff gives a PR's.
var failLinesDiff = []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "-M"}

// The refs and paths the entry names to git.
const (
	failLinesOrigin   = "refs/remotes/origin/"
	failLinesHeads    = "refs/heads/"
	failLinesNoFile   = "/dev/null"
	failLinesNoIndex  = "--no-index"
	failLinesCommit   = "^{commit}"
	failLinesPullRef  = "refs/pull/"
	failLinesPullHead = "/head"
)

// failLinesSHA is a commit id as gh gives a head: 40 hex digits, or 64 in a SHA-256 repo. Nothing
// else reaches git as an argument.
var failLinesSHA = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// The ends of the line a stacked parent the entry cannot read prints, as findings' lines read.
const (
	failLinesParentHead = "  FAIL lines: stacked parent "
	failLinesParentTail = " failed), so its new tests count as this PR's"
)

func init() {
	register(failLinesName, entry{needsFrame: true, run: func(c *call) int { return failLinesRun(c, gh.Host{}, git.Repo{}) }})
}

// failLinesRun is `swarm.sh fail-lines <body-file>`, a builder's check before gh pr create and before
// a push that adds a test. It reads the checkout the cwd is in: its diff from the merge base of HEAD
// and origin's base (as base.Pick picks and fetches it) to the working tree, with each untracked test
// file as a new file, and each stacked parent the body names after `Merge after`, read as findings
// reads it (failLinesParent). It prints faillines.Unchecked's rules-unchecked lines over them and the
// body file's text, each naming failLinesURL for the PR, and exits failLinesFound when there are any
// and 0 when there are none. A parent it cannot read prints a line saying so, and its new tests count
// as this PR's. A body file, checkout, base or diff it cannot read exits failLinesFailed with one line.
// It changes no file of the checkout: the fetches update only origin's refs.
func failLinesRun(c *call, host iface.CodeHost, repo iface.Repo) int {
	if len(c.args) != 1 || c.args[0] == "" {
		return c.die(exitUsage, failLinesUsage)
	}
	raw, err := c.store.ReadFile(c.args[0])
	if err != nil {
		return c.die(failLinesFailed, "fail-lines: cannot read the body file "+c.args[0]+": "+err.Error())
	}
	body := string(raw)
	top, why := failLinesGit(repo, ".", "rev-parse", "--show-toplevel")
	if why != "" {
		return c.die(failLinesFailed, "fail-lines: not in a git checkout: "+why)
	}
	top = strings.TrimRight(top, "\n")
	b, err := base.Pick(base.Input{Repo: repo, Dir: top, Branches: c.frame.setting(baseBranchesKey), Stdout: c.stderr, Stderr: c.stderr})
	if err != nil {
		return c.die(failLinesFailed, "fail-lines: "+err.Error())
	}
	diff, why := failLinesOwn(repo, top, b)
	if why != "" {
		return c.die(failLinesFailed, "fail-lines: cannot read "+top+"'s diff from origin/"+b+": "+why)
	}
	var parents, out strings.Builder
	for _, url := range stackparents.Parents(body, "") {
		if d, read := failLinesParent(host, repo, top, url); read != "" {
			out.WriteString(failLinesParentHead + url + " not read (" + read + failLinesParentTail + "\n")
		} else {
			parents.WriteString(d + "\n")
		}
	}
	lines := faillines.Unchecked(faillines.PR{Diff: diff, Parents: parents.String(), Body: body, URL: failLinesURL})
	for _, l := range lines {
		out.WriteString(l + "\n")
	}
	if _, err := io.WriteString(c.stdout, out.String()); err != nil {
		return c.die(failLinesFailed, "fail-lines: cannot print: "+err.Error())
	}
	if len(lines) > 0 {
		return failLinesFound
	}
	return 0
}

// failLinesOwn is the checkout's diff at top from the merge base of HEAD and origin/<b> to the working
// tree, then a new-file diff of each untracked file git does not ignore whose path is a test file's
// (faillines.Kind), so a test not yet added counts. The second value is why a read failed, "" for none.
func failLinesOwn(repo iface.Repo, top, b string) (string, string) {
	mb, why := failLinesGit(repo, top, "merge-base", failLinesOrigin+b, "HEAD")
	if why != "" {
		return "", why
	}
	diff, why := failLinesGit(repo, top, append(failLinesDiff, strings.TrimRight(mb, "\n"), "--")...)
	if why != "" {
		return "", why
	}
	list, why := failLinesGit(repo, top, "ls-files", "--others", "--exclude-standard", "-z")
	if why != "" {
		return "", why
	}
	var all strings.Builder
	all.WriteString(diff)
	for _, p := range strings.Split(list, "\x00") {
		if p == "" || faillines.Kind(p) == faillines.KindNone {
			continue
		}
		// git diff --no-index exits 1 when the two sides differ, which a non-empty new file always does.
		got, err := repo.Run(iface.GitCall{Dir: top, Bound: failLinesGitBound,
			Args: append(failLinesDiff, failLinesNoIndex, "--", failLinesNoFile, p)})
		if why := failLinesWhy(got, err, 1); why != "" {
			return "", "the new file " + p + ": " + why
		}
		all.WriteString(got.Stdout)
	}
	return all.String(), ""
}

// failLinesParent is the diff of the stacked parent at url from its base to the merge base of its
// head and the checkout's HEAD: the newest parent commit the branch holds, as findings reads it with
// the PR's head. It asks gh for the parent's base and head, fetches the base into origin's refs, and
// reads the rest with git, so it needs no push of this branch. A head this clone lacks is fetched
// from the PR's own ref (refs/pull/<n>/head), which stays once the parent's branch is deleted, as
// GitHub deletes it after a merge. The second value names the read that failed, "" for none.
func failLinesParent(host iface.CodeHost, repo iface.Repo, top, url string) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), failLinesGhBound)
	defer cancel()
	got := host.Run(ctx, "pr", "view", url, "--json", "baseRefName,headRefOid")
	var pr struct {
		Base string `json:"baseRefName"`
		OID  string `json:"headRefOid"`
	}
	if got.Exit != 0 || json.Unmarshal(got.Stdout, &pr) != nil || pr.Base == "" || !failLinesSHA.MatchString(pr.OID) {
		return "", "gh pr view"
	}
	fetch := []string{"fetch", "-q", "origin", "+" + failLinesHeads + pr.Base + ":" + failLinesOrigin + pr.Base}
	if _, why := failLinesGit(repo, top, "cat-file", "-e", pr.OID+failLinesCommit); why != "" {
		fetch = append(fetch, failLinesPullRef+url[strings.LastIndex(url, "/")+1:]+failLinesPullHead)
	}
	if _, why := failLinesGit(repo, top, fetch...); why != "" {
		return "", "git fetch"
	}
	mb, why := failLinesGit(repo, top, "merge-base", pr.OID, "HEAD")
	if why != "" {
		return "", "git merge-base"
	}
	d, why := failLinesGit(repo, top, append(failLinesDiff, failLinesOrigin+pr.Base+"..."+strings.TrimRight(mb, "\n"), "--")...)
	if why != "" {
		return "", "git diff"
	}
	return strings.TrimRight(d, "\n"), ""
}

// failLinesGit runs git -C dir with args under failLinesGitBound, and gives its stdout, or why it
// failed ("" when it exited 0).
func failLinesGit(repo iface.Repo, dir string, args ...string) (string, string) {
	got, err := repo.Run(iface.GitCall{Dir: dir, Bound: failLinesGitBound, Args: args})
	return got.Stdout, failLinesWhy(got, err, 0)
}

// failLinesWhy is why a git run failed: it did not start, ran past its bound, or exited past ok (the
// highest exit that still counts as done), with the first line of its stderr. "" when it did not fail.
func failLinesWhy(got iface.GitResult, err error, ok int) string {
	switch {
	case err != nil:
		return "git did not start: " + err.Error()
	case got.TimedOut:
		return "git ran past " + failLinesGitBound.String()
	case got.Code < 0 || got.Code > ok:
		first, _, _ := strings.Cut(strings.TrimSpace(got.Stderr), "\n")
		return "git exited " + strconv.Itoa(got.Code) + ": " + first
	}
	return ""
}
