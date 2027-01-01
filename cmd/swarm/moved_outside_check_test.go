package main

// The miss _outside-check is for, through the whole command: the lead's loop has lapsed, no wait --lead runs and 12 PRs
// wait on the user. outside_check_test.go holds its reads and its records.

import (
	"fmt"
	"testing"
	"time"
)

// One notification names both the lead and the 12 PRs, within two runs: in the first when the lead is quiet, and in the
// second when its session is gone. If the first run that finds it gone sent the list, the two would come apart: this
// goes red.
func TestMovedOutsideCheckMiss(t *testing.T) {
	t.Parallel()
	const waits = ". 12 waiting on you, 12 new: 12 merge. See swarm.sh waits\n"
	for _, c := range []struct {
		name string
		gone bool
		runs []string // what each posts
	}{
		{"a quiet lead", false, []string{"proj: the lead has been quiet for 20 min: in its session, run swarm.sh wait --lead" + waits, "", ""}},
		{"a lead that is gone", true, []string{"", "proj: the lead's session has ended: open it again and run /swarm-dev:swarm" + waits, ""}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := outsideCheckTestFix(t)
			for i := range 12 {
				slug := fmt.Sprintf("s%02d", i)
				waitsReadyTestStory(f, slug, 20+i)
				f.write("proj/.swarm/board-state/stories/"+slug, "protected: "+waitsReadyTestURL(20+i)+" "+movedMergeGatesHead+" 1 .github/x\n")
			}
			end := outsideCheckTestLead(f)
			outsideCheckTestPolled(f, 20*time.Minute)
			if c.gone {
				end()
			}
			for i, want := range c.runs {
				if got := outsideCheckTestRun(f); got != want {
					t.Errorf("run %d posted %q, want %q", i+1, got, want)
				}
			}
		})
	}
}
