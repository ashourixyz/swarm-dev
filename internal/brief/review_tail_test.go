package brief

import (
	"os"
	"strings"
	"testing"
)

// reviewTailFrame is the frame bash's runs below had: a project and a plugin root with a space in each,
// so the quoting shows, CAP_ROUND 2 (build.sh's) and the findings log under the project's .swarm.
var reviewTailFrame = Input{Home: "/plug in", Project: "/p r/proj", CapRound: 2, FindingsLog: "/p r/proj/.swarm/findings.tsv"}

// reviewTailCase is one recorded run: the file under testdata/review_tail holding the slice, the
// round, and the settings the run's config had.
type reviewTailCase struct {
	file         string
	round        int
	codex, bcode string
	demote       string
}

// reviewTailCases are `swarm.sh _review-brief s1 https://github.com/o/r/pull/7 main
// "/p r/proj/.swarm/reviews/s1.md" abc1234 <round>` runs of the bash review_brief, recorded at 6fe4206a
// in a stand-in project "/p r/proj" with the plugin copied to "/plug in", each config holding only the
// case's settings. Each file is the brief from its `Otherwise, fix or decline each finding.` line to the
// last line of finding_rule's text, the scratch root's prefix cut from each path.
var reviewTailCases = []reviewTailCase{
	{file: "r1.txt", round: 1},
	{file: "r2.txt", round: 2},
	{file: "demote-r1.txt", round: 1, demote: "duplicate-code,efficiency"},
	{file: "demote-r2.txt", round: 2, demote: "duplicate-code,efficiency"},
	{file: "codex-off.txt", round: 1, codex: rulesOff},
	{file: "builder-codex-off.txt", round: 1, bcode: rulesOff},
}

// The hand-off text sits between these two in each slice: review_handoff's, which ReviewTail is given.
const (
	reviewTailHandoffFrom = "`## Out of scope` heading: you have logged and rebutted those already.\n\n"
	reviewTailHandoffTo   = "\n\nWith findings to fix, write it to "
)

func TestReviewTail(t *testing.T) {
	for _, c := range reviewTailCases {
		t.Run(c.file, func(t *testing.T) {
			data, err := os.ReadFile("testdata/review_tail/" + c.file)
			if err != nil {
				t.Fatal(err)
			}
			want := string(data)
			_, rest, ok := strings.Cut(want, reviewTailHandoffFrom)
			handoff, _, ok2 := strings.Cut(rest, reviewTailHandoffTo)
			if !ok || !ok2 {
				t.Fatalf("%s lacks the lines around the hand-off text", c.file)
			}
			got := ReviewTail(ReviewTailIn{
				Frame: reviewTailFrame, Codex: Rules{Codex: c.codex, BuilderCodex: c.bcode},
				Slug: "s1", PR: "https://github.com/o/r/pull/7", Findings: "/p r/proj/.swarm/reviews/s1.md",
				Head: "abc1234", Round: c.round, DemoteKinds: c.demote, Agent: "s1", Handoff: handoff + "\n",
			})
			if got != want {
				t.Errorf("ReviewTail for %s:\ngot  %q\nwant %q", c.file, got, want)
			}
		})
	}
}
