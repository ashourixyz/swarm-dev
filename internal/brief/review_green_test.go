package brief

import (
	"os"
	"strings"
	"testing"
)

// reviewGreenIn is the brief bash's runs below had: story s1 in a project "/proj/p r" (a space, so the
// quoting shows), the plugin at /plug, PR 7 on main at a full head.
var reviewGreenIn = ReviewGreenInput{
	Home: "/plug", Project: "/proj/p r", Slug: "s1", PR: "https://github.com/o/r/pull/7", Base: "main",
	Findings: "/proj/p r/.swarm/reviews/s1.md", Head: "0123456789abcdef0123456789abcdef01234567",
}

// reviewGreenCase is one recorded run: testdata/review_green/<file>.txt holds bash's slice, and
// <file>.gate.txt and <file>.follow.txt the gate and follow text ReviewGreen is given.
type reviewGreenCase struct {
	file string
	edit func(*ReviewGreenInput)
}

// reviewGreenCases are bash's `swarm.sh _review-brief s1 <PR> main <findings> <head> 1` runs, recorded at
// 6fe4206a by testdata/review_green/record.sh, case for case: the default story, one with a repo: line,
// codex = off, builder_codex = off (each with its reread word) and escalate_ladder set.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/brief/testdata/review_green/record.sh
var reviewGreenCases = []reviewGreenCase{
	{file: "default"},
	{file: "repo", edit: func(in *ReviewGreenInput) { in.Repo = "other-repo" }},
	{file: "codex-off", edit: func(in *ReviewGreenInput) { in.Codex = "off" }},
	{file: "builder-off", edit: func(in *ReviewGreenInput) { in.Codex, in.BuilderCodex = "on", "off" }},
	{file: "ladder", edit: func(in *ReviewGreenInput) { in.EscalateLadder = "sonnet,opus" }},
}

func reviewGreenRead(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/review_green/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestReviewGreen(t *testing.T) {
	for _, c := range reviewGreenCases {
		t.Run(c.file, func(t *testing.T) {
			in := reviewGreenIn
			if c.edit != nil {
				c.edit(&in)
			}
			gate := strings.TrimSuffix(reviewGreenRead(t, c.file+".gate.txt"), "\n")
			got := ReviewGreen(in, reviewGreenRead(t, c.file+".follow.txt"), gate)
			if want := reviewGreenRead(t, c.file+".txt"); got != want {
				t.Errorf("ReviewGreen for %s:\ngot  %q\nwant %q", c.file, got, want)
			}
		})
	}
}
