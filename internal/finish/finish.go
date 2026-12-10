// Package finish holds finish's rule for an epic: it refuses while one of the epic's story PRs is
// open. The lead once finished an epic on the word that its last PR had merged, when the merge queue
// had in fact dropped that PR, and the story's work was left out of main. bash's finish_item
// (bin/lib/board.sh) runs it through the binary's _finish-open entry before it opens the board PR.
package finish

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ReadBound bounds each gh read of a story's open PR.
const ReadBound = 30 * time.Second

// storyBranch is the prefix of every story's branch, story/<slug>.
const storyBranch = "story/"

// Story is one story that counts in the epic (bash's epic_stories), the owner/repo its PR opens in,
// and the PR URLs its prs: names. reconcile points prs: at the PR a story's PR was combined into, which
// can be on any branch, so its branch alone does not find every PR the story waits on.
type Story struct {
	Slug, Repo string
	PRs        []string
}

// OpenPR is a story's PR that is still open.
type OpenPR struct {
	Slug, URL string
}

// listed is one PR of gh pr list's JSON.
type listed struct {
	URL               string `json:"url"`
	HeadRefName       string `json:"headRefName"`
	IsCrossRepository bool   `json:"isCrossRepository"`
}

// Open reads, for each story, the open PRs on its branch story/<slug> in its repo, then the state of
// each PR its prs: names, and gives every open one once, in the stories' order. A fork's PR on a branch
// of that name is not the story's. A read that fails, runs past ReadBound or gives JSON it cannot read
// is an error naming the story, so finish refuses rather than finish an epic it could not check.
func Open(ctx context.Context, host iface.CodeHost, stories []Story) ([]OpenPR, error) {
	var open []OpenPR
	seen := map[string]bool{}
	add := func(slug, url string) {
		if !seen[url] {
			seen[url] = true
			open = append(open, OpenPR{Slug: slug, URL: url})
		}
	}
	for _, s := range stories {
		var prs []listed
		if err := read(ctx, host, s, &prs, "pr", "list", "-R", s.Repo, "--head", storyBranch+s.Slug, "--state", "open",
			"--json", "url,headRefName,isCrossRepository"); err != nil {
			return nil, err
		}
		for _, p := range prs {
			if p.HeadRefName == storyBranch+s.Slug && !p.IsCrossRepository {
				add(s.Slug, p.URL)
			}
		}
		for _, url := range s.PRs {
			var pr struct {
				State string `json:"state"`
			}
			if err := read(ctx, host, s, &pr, "pr", "view", url, "--json", "state"); err != nil {
				return nil, err
			}
			if pr.State == prOpen {
				add(s.Slug, url)
			}
		}
	}
	return open, nil
}

// prOpen is gh's state of an open PR.
const prOpen = "OPEN"

// read is one gh read for story s, its JSON answer decoded into into.
func read(ctx context.Context, host iface.CodeHost, s Story, into any, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, ReadBound)
	defer cancel()
	run := host.Run(ctx, args...)
	why := ""
	switch {
	case run.NoStart != nil:
		why = run.NoStart.Error()
	case run.CutShort:
		why = "gh ran past " + ReadBound.String()
	case run.Exit != 0 || run.Signal != 0:
		why = strings.TrimSpace(string(run.Stderr))
		if i := strings.LastIndexByte(why, '\n'); i >= 0 {
			why = why[i+1:]
		}
		if why == "" {
			why = fmt.Sprintf("gh exited %d", run.Exit)
		}
	}
	if why == "" {
		if err := json.Unmarshal(run.Stdout, into); err != nil {
			why = "gh's answer is not what " + args[0] + " " + args[1] + " gives: " + err.Error()
		}
	}
	if why != "" {
		return fmt.Errorf("could not read the open PRs of story %s in %s (%s), so whether one is open is not known; run it again", s.Slug, s.Repo, why)
	}
	return nil
}

// Refusal is finish's line for an epic with open story PRs: each PR, with its story, and what
// clears it.
func Refusal(epic string, open []OpenPR) string {
	names := make([]string, len(open))
	for i, p := range open {
		names[i] = p.URL + " (" + p.Slug + ")"
	}
	has := "an open story PR: "
	if len(open) > 1 {
		has = "open story PRs: "
	}
	return "finish: epic " + epic + " has " + has + strings.Join(names, ", ") +
		"; finish it once each has merged, or once the user closes one the epic no longer needs"
}
