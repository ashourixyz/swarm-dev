package watch

// base_green.go is watch's base-green line: the base a red closed takes merges again, and the reviewed
// PRs merge refused for that red can merge.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

const (
	// baseGreenKind starts watch-seen's record of a refusal the line was said for.
	baseGreenKind = "base-green"
	// baseGreenLine is the line: the repo, the base, then each PR as baseGreenPR gives it.
	baseGreenLine = "base-green: %s %s takes merges again: %s"
	baseGreenPR   = "%s (swarm.sh merge %s)"
	// baseGreenMerge is the events.tsv command of merge's lines, and baseGreenColumns how many columns a
	// line with an outcome has.
	baseGreenMerge   = "merge"
	baseGreenColumns = 5
)

// BaseRefusal is a merge that merge.RedBase refused, as events.tsv holds it: when, into which base, and
// the base's repo, "" for a refusal that names none.
type BaseRefusal struct{ Time, Base, Repo string }

// BaseRefusals is each story whose last merge line in text, events.tsv's, is RedBase's refusal. A later
// merge line of any other kind, a merge that went through or another refusal, takes the story out.
func BaseRefusals(text string) map[string]BaseRefusal {
	last := map[string]BaseRefusal{}
	for line := range strings.SplitSeq(text, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < baseGreenColumns || f[1] != baseGreenMerge {
			continue
		}
		delete(last, f[2])
		if base, repo, ok := merge.RedBaseRefused(eventsoutcome.Outcome(f)); ok {
			last[f[2]] = BaseRefusal{Time: f[0], Base: base, Repo: repo}
		}
	}
	return last
}

// baseGreenWait is what the line says of one base: its PRs, and the record of each one's refusal.
type baseGreenWait struct {
	base       string
	prs, seens []string
}

// baseGreen says the first base of repo that takes merges again while PRs of rows wait on it, once for
// each refusal, and is then done. It asks BaseShut only for a base a PR waits on, so a watch with none
// reads events.tsv and no more. A base still shut is said on stderr, once for each reason, so a read that
// keeps failing shows. A ctx that ended during a read ends the watch with its error, nothing written.
func (l *Loop) baseGreen(ctx context.Context, s *loopState, repo string, rows []Row) (bool, error) {
	if l.BaseRefusals == nil || len(rows) == 0 {
		return false, nil
	}
	for _, w := range l.baseGreenWaits(repo, rows) {
		s.rest = true
		why := l.BaseShut(repo, w.base)
		if err := ctx.Err(); err != nil {
			return true, err
		}
		if why != "" {
			if key := repo + " " + w.base; s.shut[key] != why {
				s.shut[key] = why
				l.loopWarn("%d reviewed PR(s) wait on %s: %s", len(w.prs), key, why)
			}
			continue
		}
		if !l.loopAdd(w.seens) {
			continue
		}
		l.loopPrint(fmt.Sprintf(baseGreenLine, repo, w.base, strings.Join(w.prs, ", ")))
		return true, nil
	}
	return false, nil
}

// baseGreenWaits is the bases of repo that PRs of rows wait on, in the rows' order: each PR of the
// watch's scope whose story's last merge was refused for a red base, whose head has passed review, and
// whose refusal the line was not said for yet.
func (l *Loop) baseGreenWaits(repo string, rows []Row) []*baseGreenWait {
	var waits []*baseGreenWait
	refused, seen := l.BaseRefusals(), l.loopSeen()
	for _, row := range rows {
		slug := strings.TrimPrefix(row.Branch, mergedBranchPrefix)
		r, ok := refused[slug]
		if !ok || l.loopScoped() && !slices.Contains(l.Heads, row.Branch) {
			continue
		}
		// A scope's record is its own, as merged records are, so the lead's bare watch never takes a
		// conductor's line.
		rec := strings.TrimSpace(fmt.Sprintf("%s %s#%d %s %s", baseGreenKind, repo, row.Number, r.Time, l.Scope))
		url := fmt.Sprintf("%s%s/pull/%d", mergedPullPrefix, repo, row.Number)
		if slices.Contains(seen, rec) || !baseGreenOwn(r, repo, url, l.StoryPRs(slug)) || !l.ReviewPassed(slug, row.Head) {
			continue
		}
		i := slices.IndexFunc(waits, func(w *baseGreenWait) bool { return w.base == r.Base })
		if i < 0 {
			i, waits = len(waits), append(waits, &baseGreenWait{base: r.Base})
		}
		waits[i].prs = append(waits[i].prs, fmt.Sprintf(baseGreenPR, slug, url))
		waits[i].seens = append(waits[i].seens, rec)
	}
	return waits
}

// baseGreenOwn says whether r refused the PR at url, one of its story's prs: a merge line names the story
// and not the PR, so for a story with several PRs only a refusal that names the PR's repo is known to be
// the PR's.
func baseGreenOwn(r BaseRefusal, repo, url string, prs []string) bool {
	return slices.Contains(prs, url) && (r.Repo == repo || r.Repo == "" && len(prs) == 1)
}
