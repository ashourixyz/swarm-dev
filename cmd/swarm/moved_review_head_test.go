package main

// The test of `review --head` on a head past the reviewed one that was bash until this file: the one run
// of reviewHeads and reviewCIHead through the real command, over movedMergeGatesFix's gh.

import (
	"strings"
	"testing"
)

// A head that adds only git's own clean merges of the base takes the review's pass, once its CI has
// finished as wait-pr reads it: a green check with no run of a workflow every pull_request starts has
// not. If review asked neither its CI nor its commits, a head nobody reviewed, or one CI never tested,
// would go to the user as passed; if it stopped taking a clean merge, or recording the pass on it, each
// merge of the base would cost another review: red here.
func TestMovedReviewHead(t *testing.T) {
	t.Parallel()
	const none = `{"total_count":0,"workflow_runs":[]}`
	for _, c := range []struct {
		name string
		own  bool   // the head is a commit of the PR's own, not a merge of the base
		runs string // the head's workflow runs, ci's green one unless given
		says string // the refusal, HEAD and REVIEWED for each sha's first 7; "": the head is taken
	}{
		{name: "a clean base merge"},
		{name: "a clean base merge with no pull_request run", runs: none,
			says: "'s head HEAD adds only clean merges of main (HEAD) to REVIEWED, but CI on it is not finished: .github/workflows/ci.yml (no run on HEAD)"},
		{name: "a commit of the PR's own", own: true, says: "'s head HEAD is not REVIEWED plus clean merges of main: HEAD, after REVIEWED, is a commit of its own, not a merge of main"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t)
			f.story("s", "status: ready", "kind: code", "touches: [f]")
			w, bare := f.root+"/w", f.root+"/o/r.git"
			f.git(f.root, "init", "-q", "--bare", "-b", "main", bare)
			f.git(f.root, "init", "-q", "-b", "main", w)
			f.commitFiles("w", "f", "one\n")
			f.git(w, "checkout", "-q", "-b", "story/s")
			reviewed := f.commitFiles("w", "own", "one\n")
			f.git(w, "checkout", "-q", "main")
			f.commitFiles("w", "gained", "g\n")
			f.git(w, "push", "-q", bare, "main")
			f.git(f.root, "clone", "-q", bare, f.root+"/r")
			f.git(w, "checkout", "-q", "story/s")
			var head string
			if c.own {
				head = f.commitFiles("w", "own", "two\n")
			} else {
				f.git(w, "merge", "-q", "--no-ff", "--no-edit", "main")
				head = f.git(w, "rev-parse", "HEAD")
			}
			f.prHead("w", bare, head)
			if c.runs == "" {
				c.runs = movedMergeGatesRun("ci", "pull_request", head, "completed", `"success"`)
			}
			f.set("workflows."+head, movedMergeGatesListing("ci"), "wf.ci.yml", "name: ci\non:\n  pull_request:\n", head+".runs", c.runs)
			f.write("proj/.swarm/reviews/s.md", "head: "+reviewed+"\n## Findings\nnone\n")
			files := func() string { return f.read("proj/docs/stories/s.md") + f.read(movedMergeGatesState) }
			was := files()

			code, out := f.run("review", "s", "--head", reviewed, movedMergeGatesURL)
			says := []string{"accepted: " + movedMergeGatesURL + "'s head HEAD adds only clean merges of main (HEAD) to REVIEWED, the reviewed head; its pass counts for HEAD"}
			wantCode, wantPass, accepted := 0, 0, "base-accepted s "+head+" from "+reviewed
			if c.says != "" {
				wantCode, wantPass, accepted = 1, 1, ""
				says = []string{"review: the head of " + movedMergeGatesURL + " is HEAD, not REVIEWED, the head that passed review; s is unchanged", "review: " + movedMergeGatesURL + c.says}
			}
			for _, s := range says {
				if s = strings.NewReplacer("HEAD", head[:7], "REVIEWED", reviewed[:7]).Replace(s); !strings.Contains(out, s) {
					t.Errorf("review does not say %q:\n%s", s, out)
				}
			}
			if code != wantCode || strings.Contains(f.events(), "base-accepted ") != (accepted != "") || !strings.Contains(f.events(), accepted) {
				t.Errorf("review: exit %d, events %q; want %d and the line %q:\n%s", code, f.events(), wantCode, accepted, out)
			}
			if c.says != "" && files() != was {
				t.Errorf("a refused review changed the story from %q to %q", was, files())
			}
			if c.says == "" && !strings.Contains(f.read(movedMergeGatesState), "status: review\n") {
				t.Errorf("s is not in review: its state is %q", f.read(movedMergeGatesState))
			}
			if code, out := f.run("_review-pass", "s", head); code != wantPass || out != "" {
				t.Errorf("_review-pass s %s: exit %d, %q; want %d and nothing", head[:7], code, out, wantPass)
			}
		})
	}
}
