package boardpr

import (
	"os/exec"
	"strings"
	"testing"
)

// checksDecisionsLead is a lead story with one **You:** step, 2, its decisions block where %s is.
const checksDecisionsLead = "---\nkind: lead\nstatus: ready\n%s---\n\n1. Lead: read it.\n2. **You:** say go.\n"

// If open let a decision through that names no **You:** step, or one whose line does not read, next
// would never find the answer and the user's stop would stay; if it refused a good one, the user
// could not record it.
func TestChecksDecisions(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	startGitEnv(t)
	with := func(block string) string { return strings.Replace(checksDecisionsLead, "%s", block, 1) }
	cases := []struct {
		name, file, text, die string
	}{
		{"a decision naming a step", "board/stories/l.md", with("decisions:\n  - 2 2026-12-18 user: go\n"), ""},
		{"a decision naming no step", "board/stories/l.md", with("decisions:\n  - 3 2026-12-18 user: go\n"),
			"board-pr: board/stories/l.md: decisions: step 3 is no **You:** step"},
		{"an epic's", "board/epics/e.md", with("decisions:\n  - you-1 2026-12-18 user: go\n"),
			"board-pr: board/epics/e.md: decisions: step you-1 is no **You:** step"},
		{"an HLD's", "board/hld/h.md", with("decisions:\n  - 9 2026-12-18 user: go\n"),
			"board-pr: board/hld/h.md: decisions: step 9 is no **You:** step"},
		{"one past a blank line naming no step", "board/stories/l.md", with("decisions:\n  - 2 2026-12-18 user: go\n\n  - 99 2026-12-18 user: go\n"),
			"board-pr: board/stories/l.md: decisions: step 99 is no **You:** step"},
		{"a line that does not read", "board/stories/l.md", with("decisions:\n  - 2 user: go\n"),
			"board-pr: board/stories/l.md: decisions: `- 2 user: go` is not `- <step> <YYYY-MM-DD> <who>: <answer>`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cc := checksCase{name: c.name, setup: func(t *testing.T, f checksFx) { f.write(t, c.file, c.text) }}
			got := checksGo(t, checksBuild(t, cc), cc)
			if got.Pass != (c.die == "") || got.Die != c.die {
				t.Errorf("open's checks passed %v with %q; want %q", got.Pass, got.Die, c.die)
			}
		})
	}
}
