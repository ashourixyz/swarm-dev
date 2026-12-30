package watch

import (
	"slices"
	"strings"
	"testing"
)

// The refusals merge logs, each word for word RedBase's (internal/merge's TestRedBaseRefused holds the
// reader to them), and what a merge that went through and one that must run again log.
const (
	baseGreenTestRed   = "main is red at ddddddd: lint (failure); nothing but a fix-main story's PR merges into main until CI there is green; run swarm.sh merge again then"
	baseGreenTestFix   = "fix-main-ddddddd is open, as main of o/svc went red: nothing but a fix-main story's PR merges into main until that fix lands and CI there is green; run swarm.sh merge again then"
	baseGreenTestOther = "fix-main-ddddddd is open, as main of o/web went red: nothing but a fix-main story's PR merges into main until that fix lands and CI there is green; run swarm.sh merge again then"
	baseGreenTestURL   = "https://github.com/o/svc/pull/2"
	baseGreenTestSaid  = "base-green: o/svc main takes merges again: y (swarm.sh merge " + baseGreenTestURL + ")\n"
)

// baseGreenTestEvent is one merge line of events.tsv for a story, at a minute past nine.
func baseGreenTestEvent(minute, slug, outcome string) string {
	return "2026-12-30T09:" + minute + ":00Z\tmerge\t" + slug + "\tw:1\t" + outcome + " ~~ version=0.51.1\n"
}

// baseGreenTestNew is `watch --epic fin` over story y's PR #2, whose checks have finished and whose head
// has passed review, with events as events.tsv. shut gives each poll's answer of merge's rule, the last
// one for every poll after, and asked logs each question.
func baseGreenTestNew(t *testing.T, events string, shut ...string) (g *loopTestRig, asked *[]string) {
	t.Helper()
	g = loopTestNew(t)
	g.epic()
	g.workFor = true
	g.seen("opened o/svc#2", "done "+loopTestSha, "queued "+loopTestSha[:headsShortSha], "open o/svc#2 y fin")
	g.reads.gql = []GraphQLList{loopTestGQL(loopTestRow(Mergeable, 1, 0))}
	asked = &[]string{}
	g.l.BaseRefusals = func() map[string]BaseRefusal { return BaseRefusals(events) }
	g.l.BaseShut = func(repo, base string) string {
		*asked = append(*asked, repo+" "+base)
		return shut[min(len(*asked), len(shut))-1]
	}
	g.l.StoryPRs = func(string) []string { return []string{baseGreenTestURL} }
	g.l.ReviewPassed = func(slug, sha string) bool { return slug == "y" && sha == loopTestSha }
	return g, asked
}

// A passed PR merge refused for a red base, or for an open fix-main story, wakes the watch on the poll
// where merge's rule lets the base go, and not before: with no such check the watch polls on for ever, as
// on 2026-12-30, and with one that skips the rule it wakes while merge still refuses. The same watch run
// again says nothing for that refusal, and once more for a refusal of a later red.
func TestBaseGreenWakesOnceMergesAreAllowed(t *testing.T) {
	for name, refusal := range map[string]string{"a red head": baseGreenTestRed, "an open fix-main story": baseGreenTestFix} {
		t.Run(name, func(t *testing.T) {
			first := baseGreenTestEvent("01", "y", refusal)
			g, asked := baseGreenTestNew(t, first, refusal, refusal, "")
			g.stop = 4
			loopTestOK(t, g.run())
			loopTestIs(t, baseGreenTestSaid, g.out.String())
			loopTestIs(t, 2, len(g.sleeps), "pauses before the line, one for each poll the base was shut")
			loopTestIs(t, []string{"o/svc main", "o/svc main", "o/svc main"}, *asked)
			loopTestIs(t, 1, strings.Count(g.err.String(), refusal), "times a shut base's reason is said on stderr")

			seen := strings.Split(strings.TrimSpace(g.seenNow()), "\n")
			g, asked = baseGreenTestNew(t, first, "")
			g.seen(seen...)
			loopTestCanceled(t, g.run())
			loopTestNone(t, g.out.String(), "said again for one refusal")
			loopTestNone(t, *asked, "asked for a refusal said already")

			g, _ = baseGreenTestNew(t, first+baseGreenTestEvent("30", "y", refusal), "")
			g.seen(seen...)
			loopTestOK(t, g.run())
			loopTestIs(t, baseGreenTestSaid, g.out.String(), "a refusal of a later red")
		})
	}
}

// A PR that does not wait on the base gives no line and has the rule asked nothing, so the poll reads
// GitHub as it did before: only the list. Were one of these taken for a waiting PR, the watch would name a
// merge that is refused, done or another PR's.
func TestBaseGreenAsksNothingWithNoPRWaiting(t *testing.T) {
	red := baseGreenTestEvent("01", "y", baseGreenTestRed)
	for _, c := range []struct {
		name, events string
		set          func(*Loop)
	}{
		{name: "never refused"},
		{name: "refused, then merged", events: red + baseGreenTestEvent("02", "y", "ok")},
		{name: "refused, then refused for another reason", events: red + baseGreenTestEvent("02", "y", "the head 1234567 is not green: lint (failure)")},
		{name: "a base that could not be read", events: baseGreenTestEvent("01", "y", "cannot tell whether main is green at ddddddd: gh: HTTP 502; run swarm.sh merge again")},
		{name: "another story refused", events: baseGreenTestEvent("01", "z", baseGreenTestRed)},
		{name: "refused in another repo", events: baseGreenTestEvent("01", "y", baseGreenTestOther)},
		{name: "a head no review passed", events: red, set: func(l *Loop) { l.ReviewPassed = func(string, string) bool { return false } }},
		{name: "a PR its story does not list", events: red, set: func(l *Loop) { l.StoryPRs = func(string) []string { return nil } }},
		{name: "one of two PRs, the refusal naming neither", events: red, set: func(l *Loop) {
			l.StoryPRs = func(string) []string { return []string{baseGreenTestURL, "https://github.com/o/web/pull/2"} }
		}},
		{name: "out of the watch's scope", events: red, set: func(l *Loop) { l.Heads = []string{"-"} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			g, asked := baseGreenTestNew(t, c.events, "")
			if c.set != nil {
				c.set(g.l)
			}
			loopTestCanceled(t, g.run())
			loopTestNone(t, g.out.String())
			loopTestNone(t, *asked)
			// The PR out of the scope has left it, which watch's merged read asks after, as before.
			reads := slices.DeleteFunc(slices.Clone(g.reads.calls), func(s string) bool { return s == "graphql o/svc" })
			loopTestNone(t, reads)
		})
	}
}

// One line names every PR that waits on the base, each with its merge, and a base still shut holds back
// neither another base's line nor its own PRs' later one.
func TestBaseGreenNamesEachPROfTheBase(t *testing.T) {
	dev := strings.ReplaceAll(baseGreenTestRed, "main is red", "dev is red")
	g, _ := baseGreenTestNew(t, baseGreenTestEvent("01", "a", dev)+baseGreenTestEvent("02", "y", baseGreenTestRed)+baseGreenTestEvent("03", "z", baseGreenTestFix))
	g.l.Heads, g.l.Epic = nil, ""
	g.l.Scope = ""
	rows := []Row{loopTestRow(Mergeable, 1, 0), loopTestRow(Mergeable, 1, 0), loopTestRow(Mergeable, 1, 0)}
	rows[0].Number, rows[0].Branch = 1, "story/a"
	rows[2].Number, rows[2].Branch = 3, "story/z"
	g.reads.gql = []GraphQLList{loopTestGQL(rows...)}
	g.l.StoryPRs = func(slug string) []string {
		return []string{"https://github.com/o/svc/pull/" + map[string]string{"a": "1", "y": "2", "z": "3"}[slug]}
	}
	g.l.ReviewPassed = func(string, string) bool { return true }
	g.l.BaseShut = func(_, base string) string {
		if base == "dev" {
			return dev
		}
		return ""
	}
	loopTestOK(t, g.run())
	loopTestIs(t, "base-green: o/svc main takes merges again: y (swarm.sh merge https://github.com/o/svc/pull/2), z (swarm.sh merge https://github.com/o/svc/pull/3)\n", g.out.String())
	loopTestNone(t, slices.DeleteFunc(strings.Split(g.seenNow(), "\n"), func(s string) bool { return !strings.Contains(s, "o/svc#1 2026") }), "dev's PR recorded as said")
}
