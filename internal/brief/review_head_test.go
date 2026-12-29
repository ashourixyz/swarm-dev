package brief

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
)

// reviewHeadScope is build.sh's SCOPE_RULE, the scope text the bash brief gave the recorded runs.
const reviewHeadScope = "A point that only a change to a file outside the touches can fix is out of scope, not a finding. A gap in the PR's own code is a finding, even where the touches and Done when do not name it."

// reviewHeadIn is the input of the runs testdata/review_head/record.sh recorded: story head-story of
// epic e, its PR https://github.com/o/proj/pull/7 on its head, in project proj, the plugin at /plug.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/brief/testdata/review_head/record.sh
func reviewHeadIn(project string) ReviewHeadInput {
	reviews := project + "/.swarm/reviews/head-story"
	return ReviewHeadInput{
		Slug: "head-story", PR: "https://github.com/o/proj/pull/7", Head: "0123456789abcdef0123456789abcdef01234567",
		Project: project, Board: project + "/docs",
		Findings: reviews + ".md", Round: reviews + ".round.md", Nudge: reviews + ".nudge.md", Stop: reviews + ".stop.md",
		Swarm: "SWARM_PROJECT=" + agentenv.Quote(project) + " " + agentenv.Quote("/plug/bin/swarm.sh"),
		Agent: "head-story", Conductor: "conduct-e",
		Touches: "[a.sh, b.go]", DoneWhen: "- a.sh prints `ok`\n- b.go builds", Scope: reviewHeadScope,
	}
}

// reviewHeadRead is testdata/review_head/<name>.
func reviewHeadRead(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/review_head/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// reviewHeadDiff names the first line where got and want part, so a failure shows where.
func reviewHeadDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			return "line " + strconv.Itoa(i+1) + ":\ngot  " + g[i] + "\nwant " + w[i]
		}
	}
	return "the end: got " + strconv.Itoa(len(g)) + " lines, want " + strconv.Itoa(len(w))
}

// TestReviewHead compares ReviewHead with the slice of bash's _review-brief recorded for each case.
func TestReviewHead(t *testing.T) {
	stacked := "\nThis story is stacked on p1 p2: their branches (origin/story/p1, origin/story/p2) are in its diff against origin/main, but their code is not this story's. Leave it out of everything you write: it is neither a finding nor out of scope."
	cases := []struct {
		name string
		edit func(*ReviewHeadInput)
	}{
		{"default", func(*ReviewHeadInput) {}},
		{"ladder", func(in *ReviewHeadInput) { in.Ladder = "sonnet,opus" }},
		{"codex_off", func(in *ReviewHeadInput) { in.Codex = rulesOff }},
		{"builder_codex_off", func(in *ReviewHeadInput) { in.BuilderCodex = rulesOff }},
		{"stacked", func(in *ReviewHeadInput) { in.StackNote = stacked }},
		{"space", func(in *ReviewHeadInput) { *in = reviewHeadIn("/work/my proj") }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := reviewHeadIn("/work/proj")
			c.edit(&in)
			got, want := ReviewHead(in), reviewHeadRead(t, c.name+".txt")
			if got != want {
				t.Errorf("ReviewHead differs from bash's %s slice at %s", c.name, reviewHeadDiff(got, want))
			}
		})
	}
}

// TestReviewHeadLadder compares ReviewHeadLadder with the fragment bash's green step printed with
// escalate_ladder set, and checks it prints nothing with the ladder off.
func TestReviewHeadLadder(t *testing.T) {
	in := reviewHeadIn("/work/proj")
	if got := ReviewHeadLadder(in); got != "" {
		t.Errorf("ReviewHeadLadder with the ladder off printed %q", got)
	}
	in.Ladder = "sonnet,opus"
	want := "\n" + strings.TrimSuffix(reviewHeadRead(t, "ladder-fragment.txt"), "\n")
	if got := ReviewHeadLadder(in); got != want {
		t.Errorf("ReviewHeadLadder differs from bash's fragment at %s", reviewHeadDiff(got, want))
	}
}
