package drive

// collect.go is whether a tick may collect a reported conductor: close it only once nothing of its
// epic is still open, so a conductor that reported with work in flight keeps watching that work.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The head branches the rule looks for: a story's PR is on story/<slug>, and swarm.sh finish's board
// PR for an epic on board/finish-<epic>.
const (
	StoryBranch  = "story/"
	FinishBranch = "board/finish-"
)

// Backlog is the backlog conductor's word in place of an epic. Its stories are those with no epic:,
// and it has no finish PR.
const Backlog = "backlog"

// collectIdle are herdr's statuses of an agent whose turn has ended, as stalls reads them.
var collectIdle = []string{"idle", "done"}

// Reported is a reported conductor's epic as the tick read it.
type Reported struct {
	Epic    string                       // the epic's slug, or Backlog
	Stories []StoryPRs                   // the board's stories of the epic: for Backlog, those with no epic:
	Board   string                       // the owner/repo that holds the board, "" when no repo holds it
	Open    map[string]map[string]string // by owner/repo, each open PR's head branch to its URL
	Status  string                       // herdr's status for the conductor, "" when herdr lists it in none of the project's panes
}

// StoryPRs is a story's slug, the owner/repo its repo: names, and the PR URLs its prs: names.
// reconcile points prs: at the PR a story's PR was combined into, which can be on any branch.
type StoryPRs struct {
	Slug, Repo string
	PRs        []string
}

// Collectable reports whether the tick may close the reported conductor: no story of its epic has an
// open PR on its branch in its own repo, or an open PR its prs: names; the board's repo has no open
// finish PR for its epic; and its pane runs no turn. A status herdr gives that is not idle or done
// counts as a running turn, blocked on a prompt too.
func Collectable(r Reported) bool {
	open := map[string]bool{}
	for _, heads := range r.Open {
		for _, url := range heads {
			open[url] = true
		}
	}
	for _, s := range r.Stories {
		if _, ok := r.Open[s.Repo][StoryBranch+s.Slug]; ok || slices.ContainsFunc(s.PRs, func(u string) bool { return open[u] }) {
			return false
		}
	}
	if _, ok := r.Open[r.Board][FinishBranch+r.Epic]; ok && r.Board != "" && r.Epic != Backlog {
		return false
	}
	return r.Status == "" || slices.Contains(collectIdle, r.Status)
}

// collectPRURL is a GitHub PR's URL, its owner/repo in the group.
var collectPRURL = regexp.MustCompile(`^https://github\.com/([^/\s]+/[^/\s]+)/pull/[0-9]+$`)

// PRRepo is the owner/repo of the GitHub PR at url, and false for a word that is no such URL.
func PRRepo(url string) (string, bool) {
	m := collectPRURL.FindStringSubmatch(url)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// PRWords is a prs: value's URLs, as bin/lib/lifecycle.sh's pr_words splits them: YAML's [ ] and
// quotes gone, then split on spaces, tabs and commas, empty words dropped.
func PRWords(v string) []string {
	v = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]"'`, r) {
			return -1
		}
		return r
	}, v)
	return strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
}

// OpenHeads is the head branch of each PR in list, gh pr list's JSON with headRefName, url and
// isCrossRepository, to its URL. A fork's PR is left out: its branch is not the swarm's. Its error is
// for a list that does not parse.
func OpenHeads(list []byte) (map[string]string, error) {
	var prs []struct {
		URL  string `json:"url"`
		Ref  string `json:"headRefName"`
		Fork bool   `json:"isCrossRepository"`
	}
	if err := json.Unmarshal(list, &prs); err != nil {
		return nil, fmt.Errorf("gh pr list gave no PR list: %w", err)
	}
	out := map[string]string{}
	for _, p := range prs {
		if p.Ref != "" && !p.Fork {
			out[p.Ref] = p.URL
		}
	}
	return out, nil
}
