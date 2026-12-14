package unblock

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The gh words and values ParentBranch reads a PR with.
const (
	parentBranchFields = "url,state,headRefName,createdAt"
	parentBranchOpen   = "OPEN"
	parentBranchKey    = "prs" // the parent's front-matter key that lists its PRs
)

// parentBranchURL is a whole prs: word that is a PR URL; the line's other words are no PR.
var parentBranchURL = regexp.MustCompile(`^https://github\.com/[^/]+/[^/]+/pull/[0-9]+$`)

// parentBranchName is a head branch name git can fetch as a plain refspec: no spaces, colons or
// other characters a refspec or a shell word would read, and no leading dash.
var parentBranchName = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_./-]*$`)

// ErrNoOpenPR is ParentBranch's error when none of the parent's PRs is open, or when the PR list on
// story/<slug> fails and the parent's prs: names no other PR: open_pr's failure, which says nothing.
var ErrNoOpenPR = errors.New("unblock: the parent has no open PR")

// Parent is the PR a stacked story starts on for one parent, and that PR's head branch.
type Parent struct {
	URL, Branch string
}

// parentBranchPR is one PR ParentBranch has read.
type parentBranchPR struct {
	url, branch string
	created     time.Time
}

// ParentBranch is the PR a stacked story starts on for parent slug, in the repo at dir, and its head
// branch. The PRs it weighs are the open one on story/<slug> (OpenPR's) and every PR the parent's
// prs: line names. With only the one on story/<slug>, that is the answer, read no further. Otherwise
// each is read with gh pr view: the open ones count, each once by the URL gh gives for it (a URL from
// before a repo move and the current one are the same PR), and the newest of them wins. It fails with
// ErrNoOpenPR when none is open. It fails with an error naming every PR found when a read fails or
// gives a head that cannot be fetched, or when the newest two were opened in the same second, as it
// cannot then tell which is the parent's current PR; it never falls back to the oldest branch.
func (b Board) ParentBranch(dir, slug string) (Parent, error) {
	onBranch, listErr := b.openPR(dir, slug)
	urls, err := b.parentBranchListed(slug)
	if err != nil {
		return Parent{}, err
	}
	if onBranch != "" {
		urls = append([]string{onBranch}, urls...)
	}
	urls = parentBranchUnique(urls)
	switch {
	case len(urls) == 0:
		return Parent{}, ErrNoOpenPR
	case listErr != nil:
		return Parent{}, errors.New("cannot list the open PR on " + storyBranch + slug + ", so which of " + slug + "'s PRs is current cannot be told: " + strings.Join(urls, ", "))
	case len(urls) == 1 && urls[0] == onBranch:
		return Parent{URL: onBranch, Branch: storyBranch + slug}, nil
	}
	var open []parentBranchPR
	seen := map[string]bool{}
	for _, u := range urls {
		pr, ok, why := b.parentBranchRead(u)
		if why != "" {
			return Parent{}, errors.New("cannot read " + u + " (" + why + "), so which of " + slug + "'s PRs is current cannot be told: " + strings.Join(urls, ", "))
		}
		if ok && !seen[pr.url] {
			seen[pr.url] = true
			open = append(open, pr)
		}
	}
	return parentBranchNewest(slug, open)
}

// parentBranchNewest is the newest of the open PRs; ErrNoOpenPR for none, and an error naming them all
// when the newest two were opened in the same second.
func parentBranchNewest(slug string, open []parentBranchPR) (Parent, error) {
	if len(open) == 0 {
		return Parent{}, ErrNoOpenPR
	}
	sort.SliceStable(open, func(i, j int) bool { return open[i].created.After(open[j].created) })
	if len(open) > 1 && open[0].created.Equal(open[1].created) {
		named := make([]string, 0, len(open))
		for _, pr := range open {
			named = append(named, pr.url+" ("+pr.branch+")")
		}
		return Parent{}, errors.New(slug + "'s open PRs " + open[0].url + " and " + open[1].url + " were opened in the same second, so which is current cannot be told: " + strings.Join(named, ", "))
	}
	return Parent{URL: open[0].url, Branch: open[0].branch}, nil
}

// parentBranchListed is the PR URLs the parent's prs: line names (frontmatter.PRWords' words that are
// PR URLs), in its order; none for a parent whose file is gone. A read that fails is its error.
func (b Board) parentBranchListed(slug string) ([]string, error) {
	prs, err := b.getFM(b.storyFile(slug), parentBranchKey)
	if err != nil {
		return nil, errors.New("cannot read " + slug + "'s prs: line (" + err.Error() + ")")
	}
	var urls []string
	for _, w := range frontmatter.PRWords(prs) {
		if parentBranchURL.MatchString(w) {
			urls = append(urls, w)
		}
	}
	return urls, nil
}

// parentBranchRead is gh pr view <url>: the PR, named by the URL gh gives (url itself when gh gives
// none), with its head branch and when it opened, and whether it is open; why says what went wrong
// when the read failed, or gave a head or a time it cannot use.
func (b Board) parentBranchRead(url string) (pr parentBranchPR, open bool, why string) {
	ctx, cancel := context.WithTimeout(b.ctx(), b.Wait)
	defer cancel()
	res := b.Host.Run(ctx, "pr", "view", url, "--json", parentBranchFields)
	if why := parentBranchFailed(res); why != "" {
		return pr, false, why
	}
	var got struct{ URL, State, HeadRefName, CreatedAt string }
	if err := json.Unmarshal(res.Stdout, &got); err != nil {
		return pr, false, "gh printed no JSON: " + err.Error()
	}
	if got.State != parentBranchOpen {
		return pr, false, ""
	}
	if !parentBranchName.MatchString(got.HeadRefName) {
		return pr, false, "its head branch '" + got.HeadRefName + "' cannot be fetched"
	}
	created, err := time.Parse(time.RFC3339, got.CreatedAt)
	if err != nil {
		return pr, false, "its createdAt '" + got.CreatedAt + "' is no time"
	}
	if got.URL != "" {
		url = got.URL
	}
	return parentBranchPR{url: url, branch: got.HeadRefName, created: created}, true, ""
}

// parentBranchFailed says how a gh run failed, or "" when it exited 0.
func parentBranchFailed(res iface.GhResult) string {
	switch {
	case res.NoStart != nil:
		return "gh did not start: " + res.NoStart.Error()
	case res.CutShort:
		return "gh ran past its bound"
	case res.Exit != 0:
		if msg := strings.TrimSpace(string(res.Stderr)); msg != "" {
			return "gh failed: " + msg[strings.LastIndexByte(msg, '\n')+1:]
		}
		return "gh failed"
	}
	return ""
}

// parentBranchUnique is urls with each later copy dropped.
func parentBranchUnique(urls []string) []string {
	seen := map[string]bool{}
	out := urls[:0:0]
	for _, u := range urls {
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	return out
}
