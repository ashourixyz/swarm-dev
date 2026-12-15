package reviewwait

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// The story, its PR and the release its lines name in these tests.
const (
	evidenceTestSlug = "alpha"
	evidenceTestPR   = "https://github.com/o/r/pull/7"
	evidenceTestVer  = "0.47.3"
	evidenceTestOld  = "0.29.0"
)

// evidenceTestT0 is the first minute of every test's log.
var evidenceTestT0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// evidenceTestAt is the time m minutes after evidenceTestT0.
func evidenceTestAt(m int) time.Time { return evidenceTestT0.Add(time.Duration(m) * time.Minute) }

// evidenceTestLine is an events.tsv line m minutes in, logged by evidenceTestVer.
func evidenceTestLine(m int, cmd, target, outcome string) string {
	return evidenceTestLineAt(m, cmd, target, outcome, evidenceTestVer)
}

// evidenceTestLineAt is an events.tsv line m minutes in, logged by the release ver.
func evidenceTestLineAt(m int, cmd, target, outcome, ver string) string {
	return fmt.Sprintf("%s\t%s\t%s\tw1:p1\t%s ~~ version=%s", evidenceTestAt(m).Format(time.RFC3339), cmd, target, outcome, ver)
}

// evidenceTestRun is Evidence over the lines for alpha's PR, with the merge-ins at the minutes given.
func evidenceTestRun(lines []string, mergeIns ...int) Result {
	in := Input{Events: []byte(strings.Join(lines, "\n") + "\n"), Slug: evidenceTestSlug, PR: evidenceTestPR}
	for _, m := range mergeIns {
		in.MergeIns = append(in.MergeIns, evidenceTestAt(m))
	}
	return Evidence(in)
}

// evidenceTestSpan is a closed stretch from minute a to minute b.
func evidenceTestSpan(c Cause, a, b int) Stretch {
	return Stretch{Cause: c, From: evidenceTestAt(a), To: evidenceTestAt(b)}
}

// evidenceTestWant fails t unless got's stretches are want, in order.
func evidenceTestWant(t *testing.T, got Result, want ...Stretch) {
	t.Helper()
	if !slices.Equal(got.Stretches, want) {
		t.Errorf("stretches:\n got  %v\n want %v", got.Stretches, want)
	}
}

// evidenceTestHand is alpha's hand-off of its PR at minute m: review-finished, then the review line.
func evidenceTestHand(m int) []string {
	return []string{
		evidenceTestLine(m, "review-finished", evidenceTestSlug, "ok"),
		evidenceTestLine(m, "review", evidenceTestSlug, "ok ("+evidenceTestPR+")"),
	}
}

// If the stacked stretch stopped at anything but the parent's own merge line (another story's merge,
// or no end at all), this goes red.
func TestEvidenceStackedRunsToParentMerge(t *testing.T) {
	got := evidenceTestRun([]string{
		evidenceTestLine(0, "stacked", evidenceTestSlug, "ok (on parent-story)"),
		evidenceTestLine(10, "merge", "other-story", "ok"),
		evidenceTestLine(25, "merge", "parent-story", "ok"),
	})
	evidenceTestWant(t, got, evidenceTestSpan(Stacked, 0, 25))
}

// If a parent merged by hand (merge <parent> merged elsewhere) left the stretch open, this goes red.
func TestEvidenceStackedEndsAtAMergeElsewhere(t *testing.T) {
	got := evidenceTestRun([]string{
		evidenceTestLine(0, "stacked", evidenceTestSlug, "ok (on parent-story)"),
		evidenceTestLine(1, "story", evidenceTestSlug, "ok"),
		evidenceTestLine(25, "merge", "parent-story", "merged elsewhere"),
	})
	evidenceTestWant(t, got, evidenceTestSpan(Stacked, 0, 25))
}

// If a stacked start that failed or was abandoned still gave a stretch, it would leak into the
// slug's later build from main, and this goes red. If a later build did not end a stretch whose start
// went through, the last case goes red.
func TestEvidenceStackedDropsAFailedStart(t *testing.T) {
	for _, end := range []string{
		evidenceTestLine(1, "story", evidenceTestSlug, "die: the branch would not merge"),
		evidenceTestLine(1, "close", evidenceTestSlug, "ok"),
		evidenceTestLine(1, "reset:hard", evidenceTestSlug, "ok"),
	} {
		got := evidenceTestRun([]string{
			evidenceTestLine(0, "stacked", evidenceTestSlug, "ok (on parent-story)"),
			end,
			evidenceTestLine(5, "story", evidenceTestSlug, "ok"),
			evidenceTestLine(40, "merge", "parent-story", "ok"),
		})
		evidenceTestWant(t, got)
	}
	rebuilt := evidenceTestRun([]string{
		evidenceTestLine(0, "stacked", evidenceTestSlug, "ok (on parent-story)"),
		evidenceTestLine(1, "story", evidenceTestSlug, "ok"),
		evidenceTestLine(20, "story", evidenceTestSlug, "ok"),
		evidenceTestLine(40, "merge", "parent-story", "ok"),
	})
	evidenceTestWant(t, rebuilt, evidenceTestSpan(Stacked, 0, 20))
}

// If a parent that merged while stack_start ran (its merge line just before the child's stacked
// line) still held the stretch open, this goes red. A parent whose merge came before its rebuild (an
// ok story line after the merge) has not merged, so the second case keeps its wait.
func TestEvidenceStackedParentMergedBeforeTheLine(t *testing.T) {
	got := evidenceTestRun([]string{
		evidenceTestLine(0, "story", "p-one", "ok"),
		evidenceTestLine(9, "merge", "p-one", "ok"),
		evidenceTestLine(10, "stacked", evidenceTestSlug, "ok (on p-one p-two)"),
		evidenceTestLine(30, "merge", "p-two", "ok"),
	})
	evidenceTestWant(t, got, evidenceTestSpan(Stacked, 10, 30))
	rebuilt := evidenceTestRun([]string{
		evidenceTestLine(0, "merge", "p-one", "ok"),
		evidenceTestLine(5, "story", "p-one", "ok"),
		evidenceTestLine(10, "stacked", evidenceTestSlug, "ok (on p-one p-two)"),
		evidenceTestLine(30, "merge", "p-two", "ok"),
		evidenceTestLine(45, "merge", "p-one", "ok"),
	})
	evidenceTestWant(t, rebuilt, evidenceTestSpan(Stacked, 10, 45))
}

// If a stacked line on two parents, or one with a parent left out, gave no stretch, or one that ended
// at the first parent's merge or at the left-out parent's, this goes red.
func TestEvidenceStackedOnTwoParentsRunsToTheLastMerge(t *testing.T) {
	got := evidenceTestRun([]string{
		evidenceTestLine(0, "stacked", evidenceTestSlug, "ok (on p-one p-two; left p-three: conflicts with p-one in scripts/test-map.tsv (row 3))"),
		evidenceTestLine(5, "merge", "p-three", "ok"),
		evidenceTestLine(10, "merge", "p-one", "ok"),
		evidenceTestLine(20, "merge", "p-two", "ok"),
	})
	evidenceTestWant(t, got, evidenceTestSpan(Stacked, 0, 20))
	open := evidenceTestRun([]string{
		evidenceTestLine(0, "stacked", evidenceTestSlug, "ok (on p-one p-two)"),
		evidenceTestLine(10, "merge", "p-two", "ok"),
	})
	evidenceTestWant(t, open, Stretch{Cause: Stacked, From: evidenceTestAt(0), Open: true})
}

// If a round ran to anything but its own review-finished line, this goes red.
func TestEvidenceRoundRunsStartToFinish(t *testing.T) {
	got := evidenceTestRun(append([]string{
		evidenceTestLine(5, "review-agent", evidenceTestSlug, "ok"),
	}, evidenceTestHand(20)...))
	evidenceTestWant(t, got, evidenceTestSpan(Rounds, 5, 20))
}

// If a review pane's close in an open round stopped counting as a stop, or the stopped stretch ran
// past the next review agent start, this goes red.
func TestEvidencePaneCloseStartsStoppedToNextStart(t *testing.T) {
	got := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(10, "pane-closed", "review-"+evidenceTestSlug, "ok ~~ pane=w1:p2 slug="+evidenceTestSlug+" role=review"),
		evidenceTestLine(30, "review-agent:next", evidenceTestSlug, "ok (round 1)"),
	}, evidenceTestHand(45)...))
	evidenceTestWant(t, got,
		evidenceTestSpan(Rounds, 0, 10), evidenceTestSpan(Stopped, 10, 30), evidenceTestSpan(Rounds, 30, 45))
}

// If a merge of main ran to anything but the next review agent start, this goes red.
func TestEvidenceMergeInRunsToNextStart(t *testing.T) {
	got := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(10, "tell:findings", evidenceTestSlug, "ok"),
		evidenceTestLine(40, "review-agent", evidenceTestSlug, "ok"),
	}, evidenceTestHand(50)...), 20)
	evidenceTestWant(t, got,
		evidenceTestSpan(Rounds, 0, 10), evidenceTestSpan(Merges, 20, 40), evidenceTestSpan(Rounds, 40, 50))
}

// If silence were read as a stop, a review agent quiet for 40 minutes before its finish would show
// stopped minutes, and this goes red.
func TestEvidenceQuietAgentThatFinishesIsOneRound(t *testing.T) {
	got := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
	}, evidenceTestHand(40)...))
	evidenceTestWant(t, got, evidenceTestSpan(Rounds, 0, 40))
}

// If a start with no finish and no stop evidence were counted as stopped or as rounds, this goes red.
func TestEvidenceStartWithNoFinishIsQuiet(t *testing.T) {
	got := evidenceTestRun([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(30, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(35, "review", evidenceTestSlug, "ok ("+evidenceTestPR+")"),
	})
	evidenceTestWant(t, got, evidenceTestSpan(Quiet, 0, 30), evidenceTestSpan(Quiet, 30, 35))
	open := evidenceTestRun([]string{evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok")})
	evidenceTestWant(t, open, Stretch{Cause: Quiet, From: evidenceTestAt(0), Open: true})
}

// If the not-logged mark were dropped, or set for every PR, this goes red: one log holds a PR from
// before v0.30.1 and one after it. If the slug's lines before Since (an earlier build's PR) were read,
// a rebuild after v0.30.1 of a slug first built before it would be not logged, and this goes red too.
// Since is the first PR's merge itself, whose line is that build's: if it counted, the rebuild would
// be not logged.
func TestEvidenceStopsLoggedFromV0301(t *testing.T) {
	events := []byte(strings.Join([]string{
		evidenceTestLineAt(0, "review-agent", "old-story", "ok", evidenceTestOld),
		evidenceTestLineAt(10, "review-agent", "old-story", "ok", evidenceTestOld),
		evidenceTestLineAt(20, "review-agent", "new-story", "ok", "0.30.1"),
		evidenceTestLineAt(30, "review-finished", "new-story", "ok", evidenceTestVer),
	}, "\n"))
	old := Evidence(Input{Events: events, Slug: "old-story", PR: "https://github.com/o/r/pull/1"})
	fresh := Evidence(Input{Events: events, Slug: "new-story", PR: "https://github.com/o/r/pull/2"})
	if old.StopsLogged {
		t.Error("a PR whose lines are from v0.29.0: StopsLogged is true, want false (not logged)")
	}
	if !fresh.StopsLogged {
		t.Error("a PR whose lines are from v0.30.1 on: StopsLogged is false, want true")
	}
	rebuilt := []byte(strings.Join([]string{
		evidenceTestLineAt(0, "review-agent", evidenceTestSlug, "ok", evidenceTestOld),
		evidenceTestLineAt(10, "merge", evidenceTestSlug, "ok", evidenceTestOld),
		evidenceTestLine(100, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(120, "review-finished", evidenceTestSlug, "ok"),
	}, "\n"))
	second := Evidence(Input{Events: rebuilt, Slug: evidenceTestSlug, PR: evidenceTestPR, Since: evidenceTestAt(10)})
	if !second.StopsLogged {
		t.Error("a rebuild from v0.30.1 on, after its slug's first PR from v0.29.0: StopsLogged is false, want true")
	}
	evidenceTestWant(t, second, evidenceTestSpan(Rounds, 100, 120))
}

// If a tell to a name that is also a story's slug counted as stop evidence, this goes red. The second
// case, with no such story, shows the same nudge does count.
func TestEvidenceNudgeToAStorySlugIsNoStop(t *testing.T) {
	lines := append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(10, "tell:nudge", "review-"+evidenceTestSlug, "ok"),
	}, evidenceTestHand(30)...)
	withStory := append([]string{evidenceTestLine(0, "story", "review-"+evidenceTestSlug, "ok")}, lines...)
	evidenceTestWant(t, evidenceTestRun(withStory), evidenceTestSpan(Rounds, 0, 30))
	onBoard := Evidence(Input{Events: []byte(strings.Join(lines, "\n")), Slug: evidenceTestSlug, PR: evidenceTestPR,
		Stories: []string{"review-" + evidenceTestSlug}})
	evidenceTestWant(t, onBoard, evidenceTestSpan(Rounds, 0, 30))
	evidenceTestWant(t, evidenceTestRun(lines), evidenceTestSpan(Rounds, 0, 10), evidenceTestSpan(Stopped, 10, 30))
}

// If the match on a review agent's lines were loosened to a prefix of the slug, the lines of
// alpha-two (its start, pane close and nudge) would count for alpha, and this goes red.
func TestEvidenceMatchesTheExactSlug(t *testing.T) {
	got := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(5, "review-agent", evidenceTestSlug+"-two", "ok"),
		evidenceTestLine(10, "pane-closed", "review-alpha-two", "ok ~~ pane=w1:p2 slug=alpha-two role=review"),
		evidenceTestLine(12, "tell:resume", "review-alpha-two", "ok"),
		evidenceTestLine(14, "tell:nudge", "review-alph", "ok"),
	}, evidenceTestHand(30)...))
	evidenceTestWant(t, got, evidenceTestSpan(Rounds, 0, 30))
}

// If a tell:findings line stopped ending a round, the first round would run on to the second start
// as quiet, and this goes red.
func TestEvidenceFindingsTellEndsARound(t *testing.T) {
	got := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(15, "tell:findings", evidenceTestSlug, "ok"),
		evidenceTestLine(40, "review-agent", evidenceTestSlug, "ok"),
	}, evidenceTestHand(60)...))
	evidenceTestWant(t, got, evidenceTestSpan(Rounds, 0, 15), evidenceTestSpan(Rounds, 40, 60))
	for _, s := range got.Stretches {
		if s.Cause == Quiet {
			t.Errorf("a quiet stretch %v in two rounds that both ended", s)
		}
	}
}

// If a findings tell that herdr sent but did not see taken up, which findings_told counts as a
// delivered round, did not end the round, it would run on as quiet, and this goes red.
func TestEvidenceSentFindingsTellEndsARound(t *testing.T) {
	got := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(15, "tell:findings", evidenceTestSlug,
			"tell: alpha: herdr sent it the brief once; the findings count as delivered, a findings round of its build, so do not send them again"),
		evidenceTestLine(40, "review-agent", evidenceTestSlug, "ok"),
	}, evidenceTestHand(60)...))
	evidenceTestWant(t, got, evidenceTestSpan(Rounds, 0, 15), evidenceTestSpan(Rounds, 40, 60))
}

// If a findings step-up (escalate's ok (findings-<n>: ...), which takes the findings tell's place)
// stopped ending a round, the first round would run on to the next start as quiet, and this goes red.
func TestEvidenceFindingsStepUpEndsARound(t *testing.T) {
	got := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(15, "escalate", evidenceTestSlug, "ok (findings-3: sonnet -> opus)"),
		evidenceTestLine(15, "tell:findings", evidenceTestSlug, "tell: alpha was not told: these were findings round 3 of its build, so it was stepped up"),
		evidenceTestLine(40, "review-agent", evidenceTestSlug, "ok"),
	}, evidenceTestHand(60)...))
	evidenceTestWant(t, got, evidenceTestSpan(Rounds, 0, 15), evidenceTestSpan(Rounds, 40, 60))
}

// If the close of a retired review pane (review-<slug>-done, tidied while the next review agent runs)
// counted as a stop, a healthy round would split into rounds and stopped, and this goes red. The live
// pane's close in the same round still counts.
func TestEvidenceRetiredPaneCloseIsNoStop(t *testing.T) {
	retired := evidenceTestLine(10, "pane-closed", "review-alpha-done", "ok ~~ pane=w1:p2 slug=alpha role=review")
	got := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		retired,
		evidenceTestLine(15, "pane-closed", "review-alpha-done2", "ok ~~ pane=w1:p3 slug=alpha role=review"),
	}, evidenceTestHand(30)...))
	evidenceTestWant(t, got, evidenceTestSpan(Rounds, 0, 30))
	live := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		retired,
		evidenceTestLine(20, "pane-closed", "review-alpha", "ok ~~ pane=w1:p4 slug=alpha role=review"),
	}, evidenceTestHand(30)...))
	evidenceTestWant(t, live, evidenceTestSpan(Rounds, 0, 20), evidenceTestSpan(Stopped, 20, 30))
}

// If a pane close were taken as retired by its -done ending alone, the live pane of a story whose slug
// ends in -done would never count as a stop, and this goes red. Its own retired name still counts as
// none. A 25-character slug ending in -done runs under a 32-character name its retired form, cut to
// 27 characters, would equal; if that live name were taken as retired, the second case goes red.
func TestEvidenceLivePaneOfADoneSlugIsAStop(t *testing.T) {
	evidenceTestLiveDone(t, "alpha-done2", "review-alpha-done2-done")
	evidenceTestLiveDone(t, "abcdefghijklmnopqrst-done", "review-abcdefghijklmnopqrs-done2")
}

// evidenceTestLiveDone checks slug's live pane close is a stop and its retired one is none.
func evidenceTestLiveDone(t *testing.T, slug, retired string) {
	t.Helper()
	lines := []string{
		evidenceTestLine(0, "review-agent", slug, "ok"),
		evidenceTestLine(5, "pane-closed", retired, "ok ~~ pane=w1:p2 slug="+slug+" role=review"),
		evidenceTestLine(10, "pane-closed", "review-"+slug, "ok ~~ pane=w1:p3 slug="+slug+" role=review"),
		evidenceTestLine(30, "review-agent", slug, "ok"),
		evidenceTestLine(40, "review-finished", slug, "ok"),
	}
	got := Evidence(Input{Events: []byte(strings.Join(lines, "\n")), Slug: slug, PR: evidenceTestPR})
	evidenceTestWant(t, got,
		evidenceTestSpan(Rounds, 0, 10), evidenceTestSpan(Stopped, 10, 30), evidenceTestSpan(Rounds, 30, 40))
}

// If a tell to the name a long slug's review agent runs under (review-<slug> cut to 32 characters)
// were not matched, its stop would be lost, and this goes red. If the cut name counted while another
// story's review agent cuts to it too, the second case goes red, and while another story's builder
// runs under it (a slug that is the cut name and more), the third. tell_agent cuts the full name to
// the same agent, so if a tell by the full name still counted then, the last case goes red.
func TestEvidenceTellToACutNameIsAStop(t *testing.T) {
	const slug = "a-story-slug-that-runs-past-the-cut"
	cut := ("review-" + slug)[:32]
	lines := []string{
		evidenceTestLine(0, "review-agent", slug, "ok"),
		evidenceTestLine(10, "tell:resume", cut, "ok"),
		evidenceTestLine(30, "review-finished", slug, "ok"),
	}
	in := Input{Events: []byte(strings.Join(lines, "\n")), Slug: slug, PR: evidenceTestPR}
	evidenceTestWant(t, Evidence(in), evidenceTestSpan(Rounds, 0, 10), evidenceTestSpan(Stopped, 10, 30))
	in.Stories = []string{slug, "a-story-slug-that-runs-past-another-end"}
	evidenceTestWant(t, Evidence(in), evidenceTestSpan(Rounds, 0, 30))
	in.Stories = []string{slug, cut + "-builder"}
	evidenceTestWant(t, Evidence(in), evidenceTestSpan(Rounds, 0, 30))
	full := append([]string{evidenceTestLine(10, "tell:resume", "review-"+slug, "ok")}, lines[0], lines[2])
	in.Events = []byte(strings.Join(full, "\n"))
	evidenceTestWant(t, Evidence(in), evidenceTestSpan(Rounds, 0, 30))
}

// If a nudge to the review agent between rounds (after its findings, before its next start) were
// dropped for want of an open round, this goes red.
func TestEvidenceNudgeBetweenRoundsIsAStop(t *testing.T) {
	got := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(10, "tell:findings", evidenceTestSlug, "ok"),
		evidenceTestLine(30, "tell:nudge", "review-"+evidenceTestSlug, "ok"),
		evidenceTestLine(45, "review-agent", evidenceTestSlug, "ok"),
	}, evidenceTestHand(55)...))
	evidenceTestWant(t, got,
		evidenceTestSpan(Rounds, 0, 10), evidenceTestSpan(Stopped, 30, 45), evidenceTestSpan(Rounds, 45, 55))
}

// If a merge-in logged in the same second as the next review agent start ran on past that start, its
// minutes would go to merges, and this goes red.
func TestEvidenceMergeInAtAStartHasNoLength(t *testing.T) {
	got := evidenceTestRun(append([]string{
		evidenceTestLine(0, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(10, "tell:findings", evidenceTestSlug, "ok"),
		evidenceTestLine(20, "review-agent", evidenceTestSlug, "ok"),
		evidenceTestLine(30, "tell:findings", evidenceTestSlug, "ok"),
		evidenceTestLine(50, "review-agent", evidenceTestSlug, "ok"),
	}, evidenceTestHand(60)...), 20)
	evidenceTestWant(t, got,
		evidenceTestSpan(Rounds, 0, 10), evidenceTestSpan(Rounds, 20, 30), evidenceTestSpan(Rounds, 50, 60))
}

// If the order the section passes to the allocator changed, overlapping minutes would go to another
// cause, and this goes red.
func TestEvidenceOrder(t *testing.T) {
	want := []Cause{Stopped, Rounds, Stacked, Merges, Quiet}
	if got := Order(); !slices.Equal(got, want) {
		t.Errorf("Order() = %v, want %v", got, want)
	}
}
