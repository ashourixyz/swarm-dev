package boardpull

import (
	"strings"
	"testing"
)

// An edit here to a file the incoming commits leave alone, on the board or off it, stops no pull: the
// checkout reaches the upstream's head and both edits stay. If every tracked edit stopped the pull, or
// the pull dropped one, this goes red.
func TestPullKeepsUntouchedEdits(t *testing.T) {
	pullGitEnv(t)
	f := pullBuild(t, pullCase{})
	epic := "---\nstatus: active\n---\n\n# E\n\na local note\n"
	pullPush(map[string]string{"<board>stories/a.md": pullBody})(t, f)
	pullStep(map[string]string{"README.md": "mine\n", "<board>epics/e.md": epic})(t, f)
	got := pullGo(t, f, pullCase{}, pullRun{BoardRel: f.board})
	if head := strings.TrimSpace(pullGit(t, f.up, "rev-parse", "HEAD")); got.RC != 0 || got.Head != head {
		t.Errorf("the pull gave %d (%s) at %s; want 0 at %s", got.RC, got.Why, got.Head, head)
	}
	if want := " M README.md\n M docs/epics/e.md\n"; got.Status != want || got.Files["README.md"] != "mine\n" || got.Files["docs/epics/e.md"] != epic {
		t.Errorf("status %q, README.md %q, the epic %q; want both edits kept", got.Status, got.Files["README.md"], got.Files["docs/epics/e.md"])
	}
}
