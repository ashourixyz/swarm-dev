package redscan

import (
	"context"
	"testing"
)

// reviewPR is the PR every review case reads.
const reviewPR = "https://github.com/o/r/pull/7"

// reviewCases is review_red_scan's gates, each failing in turn, then all passing (gate-repo-case),
// on a build whose head h2 is its second red head and whose builder is idle.
var reviewCases = []struct {
	name, branch string
	c            redscanCase
}{
	{"gate-ladder-off", "story/s", redscanCase{noLadder: true}},
	{"gate-branch", "feature/s", redscanCase{}},
	{"gate-slug-form", "story/S", redscanCase{}},
	{"gate-story-file", "story/s", redscanCase{noStory: true}},
	{"gate-pane-id", "story/s", redscanCase{paneID: redscanStr("")}},
	{"gate-base-merged", "story/s", redscanCase{baseMerged: true}},
	{"gate-review-pane", "story/s", redscanCase{reviewPane: redscanStr("other")}},
	{"gate-pr-head", "story/s", redscanCase{prHead: redscanStr("h9")}},
	{"gate-story-env", "story/s", redscanCase{envFails: true}},
	{"gate-repo-unread", "story/s", redscanCase{slugOut: redscanStr("no GitHub origin for /x"), slugFails: true}},
	{"gate-repo-other", "story/s", redscanCase{slugOut: redscanStr("o/other")}},
	{"gate-repo-case", "story/s", redscanCase{slugOut: redscanStr("O/R")}},
}

// Each gate's red-heads.tsv, stderr, calls and result are bash review_red_scan's.
func TestReviewMatchesBash(t *testing.T) {
	recorded := redscanRecorded(t)
	for _, tc := range reviewCases {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.c
			c.pre = redscanTwo
			c.gate = map[string]string{"h2": "1:x (failure)"}
			d, files, calls, stderr := redscanDeps(c)
			got := Review(context.Background(), d, "o/r", "h2", tc.branch, reviewPR)
			redscanCheck(t, recorded, tc.name, redscanRecord(got, files, *calls, stderr.String()))
		})
	}
}

// Every case testdata/bash.txt records is replayed by one of the two tests above.
func TestReviewEveryBashCaseReplayed(t *testing.T) {
	ran := map[string]bool{}
	for _, tc := range redscanCases {
		ran[tc.name] = true
	}
	for _, tc := range reviewCases {
		ran[tc.name] = true
	}
	for name := range redscanRecorded(t) {
		if !ran[name] {
			t.Errorf("testdata/bash.txt records %s, which no test replays", name)
		}
	}
}
