package watch

// epic-done's rules for watch's loop: bin/lib/merge.sh's epic_pr, epic_unlisted and epic_say, rule for
// rule.

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// The keys epicSay says each failure once under, until a read of that kind succeeds: the epic's repo
// names, then a name's resolve and a repo's list, each followed by a space and the name or repo.
const (
	epicNamesKey   = "names"
	epicResolveKey = "resolve "
	epicListKey    = "list "
)

// epicState is what epic_unlisted keeps from one poll to the next: watch_prs' epic_known, epic_extra
// and epic_said.
type epicState struct {
	known map[string]bool // the repo names resolved so far, the watch's own from the start
	extra []string        // the owner/names resolved since the start that the watch did not poll
	said  map[string]bool // the failures said, by key
}

// EpicList is a repo's REST list with the poll cache off, as epic_unlisted reads it: a shared list can
// be up to a poll old.
func (r Reads) EpicList(repo string) ([]Row, error) {
	r.Share = 0
	return r.REST(repo)
}

// epicPR is epic_pr: branch is a PR of the epic's stories, one of the watch's heads or one whose story
// names the epic now (a story added since the watch started). A fix-main story's PR is no epic's.
func (l *Loop) epicPR(branch string) bool {
	if strings.HasPrefix(branch, mergedFixMainPrefix) {
		return false
	}
	return slices.Contains(l.Heads, branch) || l.StoryEpic(strings.TrimPrefix(branch, mergedBranchPrefix)) == l.Epic
}

// epicUnlisted is epic_unlisted: true when an uncached list of each repo succeeds and shows no PR of the
// epic. The repos are the watch's and those the epic's stories name now, each name resolved once a
// watch. A names read, a resolve or a list that fails gives false, said once until that read next
// succeeds; so does a ctx that ended before or during a list, with nothing said.
func (l *Loop) epicUnlisted(ctx context.Context, s *loopState) bool {
	names, err := l.EpicNames(l.Epic)
	if err != nil {
		l.epicSay(s, epicNamesKey, fmt.Sprintf("the repos epic %s's stories name cannot be read", l.Epic))
		return false
	}
	delete(s.epic.said, epicNamesKey)
	for _, name := range names {
		if s.epic.known[name] {
			continue
		}
		r, err := l.Resolve(name)
		if err != nil {
			l.epicSay(s, epicResolveKey+name, fmt.Sprintf("repo %s, which a story of epic %s names, cannot be resolved (%s)", name, l.Epic, err))
			return false
		}
		delete(s.epic.said, epicResolveKey+name)
		s.epic.known[name] = true
		if !slices.Contains(l.Repos, r) && !slices.Contains(s.epic.extra, r) {
			s.epic.extra = append(s.epic.extra, r)
		}
	}
	for _, r := range append(slices.Clone(l.Repos), s.epic.extra...) {
		if ctx.Err() != nil {
			return false
		}
		rows, err := l.Reads.EpicList(r)
		if ctx.Err() != nil {
			return false
		}
		if err != nil {
			l.epicSay(s, epicListKey+r, fmt.Sprintf("gh cannot list %s's open PRs past the poll cache: %s", r, err))
			return false
		}
		delete(s.epic.said, epicListKey+r)
		for _, row := range rows {
			if l.epicPR(row.Branch) {
				return false
			}
		}
	}
	return true
}

// epicSay is epic_say: it says on stderr, once per key until the key is cleared, that the watch cannot
// tell whether its epic is done, and why.
func (l *Loop) epicSay(s *loopState, key, why string) {
	if s.epic.said[key] {
		return
	}
	s.epic.said[key] = true
	l.loopWarn("%s, so whether epic %s has no agent work left is unknown; polling on", why, l.Epic)
}
