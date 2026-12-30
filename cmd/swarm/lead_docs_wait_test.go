package main

// What commands/swarm.md tells the lead to do while a conductor works, which wait_lead_lines held as a bash
// test under tests/.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// leadDocsWaitArm is the `wait <agent>` arm of the lead's step list, up to the next arm.
var leadDocsWaitArm = regexp.MustCompile("(?ms)^   - `wait <agent>`.*?(?:^   - `|\\z)")

// If the wait arm did not start wait --lead, or left a held: or escalated: story for next to name, the lead
// would not hear of a held story until the conductor reported: this goes red.
func TestLeadDocsWaitArm(t *testing.T) {
	text, err := os.ReadFile(filepath.Join(tellRepo(t), "commands", "swarm.md"))
	tellMust(t, err)
	arm := leadDocsWaitArm.FindString(string(text))
	for _, want := range []string{"swarm.sh wait --lead", "do the `escalated <slug>` step for that slug at once, without waiting for `next`"} {
		if !strings.Contains(arm, want) {
			t.Errorf("commands/swarm.md's `wait <agent>` arm does not say %q; the arm is %q", want, arm)
		}
	}
}
