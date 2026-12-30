package layers

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// tidyDocsRetroArm is the `retro v<x.y.z>` arm of the lead's step list, up to the next arm.
var tidyDocsRetroArm = regexp.MustCompile("(?ms)^   - `retro v<x\\.y\\.z>`:.*?^   - `")

// If the retro arm did not name swarm.sh tidy --board, no retro would go through the stale stories and
// epics with the user: this goes red.
func TestTidyDocsPhrases(t *testing.T) {
	root, _ := moduleRoot(t)
	text, err := os.ReadFile(filepath.Join(root, "commands", "swarm.md"))
	if err != nil {
		t.Fatal(err)
	}
	arm := tidyDocsRetroArm.FindString(string(text))
	if want := "`swarm.sh tidy --board`"; !strings.Contains(arm, want) {
		t.Errorf("commands/swarm.md's `retro v<x.y.z>` arm does not name %s; the arm is %q", want, arm)
	}
}
