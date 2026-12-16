package redscan

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// reviewSlug is the form a story slug must have.
var reviewSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// Review is review_red_scan <repo> <head> <branch> <pr>: wait-pr's, on a red head. With
// escalate_ladder set, it runs Scan for <slug> when, in bash's order: the branch is story/<slug>
// with a slug of the right form and a story file, the pane is known; head is not a merge of the
// base in; this pane is review-<slug>'s; the PR's head, read again, is still head; the story's env:
// names are set here; and the PR is in the story's own repo, the two names case-folded. A story
// whose repo cannot be read counts nothing, and says so on stderr.
func Review(ctx context.Context, d Deps, repo, head, branch, pr string) bool {
	slug := strings.TrimPrefix(branch, "story/")
	f := d.Board + "/stories/" + slug + ".md"
	if !d.Ladder || !strings.HasPrefix(branch, "story/") || !reviewSlug.MatchString(slug) || !d.Store.IsFile(f) || d.PaneID == "" {
		return false
	}
	if d.BaseMerged(slug, head) || d.ReviewPane() != slug {
		return false
	}
	r := d.Host.Run(ctx, "pr", "view", pr, "--repo", repo, "--json", "headRefOid", "-q", ".headRefOid")
	if redscanTrim(r.Stdout) != head || !d.StoryEnv(f) {
		return false
	}
	home, ok := d.RepoSlug(d.Field(f, "repo"))
	if !ok {
		_, _ = fmt.Fprintf(d.Stderr, "swarm: wait-pr: %s's repo cannot be read (%s), so this red head is not counted toward the ladder\n", slug, home)
		return false
	}
	if !strings.EqualFold(home, repo) { // GitHub names are ASCII, so this folds as tr does
		return false
	}
	return Scan(ctx, d, repo, head, slug)
}
