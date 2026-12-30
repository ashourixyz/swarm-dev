package conductor

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// Each want below is what bash's conductor_name or conduct_epic (bin/lib/build.sh at 6fe4206a) printed,
// through `swarm.sh _conductor` and `swarm.sh _conduct-epic` run in the project at the same path, with
// LC_ALL=C: tr then works per byte, as GNU tr does in any locale, so a two-byte character gives two dashes.

func TestName(t *testing.T) {
	for _, c := range []struct{ project, epic, want string }{
		{"/private/tmp/cn-rec/e", "an-epic-with-a-slug-long-enough-to-cut", "conduct-an-epic-with-a-slug-long"},
		{"/private/tmp/cn-rec/e", "Ünïcode-Epic", "conduct---n--code-epic"},
		{"/private/tmp/cn-rec/proj-é-ü", Backlog, "conduct-backlog-proj------5a9cbd"},
		{"/private/tmp/cn-rec/zoë-prøjects", Backlog, "conduct-backlog-zo---pr---dcb038"},
		{"/private/tmp/cn-rec/a-very-long-project-name", Backlog, "conduct-backlog-a-very-lo-c42796"},
		// Two dirs of one name: the hash of the path tells them apart.
		{"/private/tmp/cn-rec/a/app", Backlog, "conduct-backlog-app-c4361f"},
		{"/private/tmp/cn-rec/b/app", Backlog, "conduct-backlog-app-bc2197"},
		// A folder named like a retired agent: the hash still ends the name, so nothing reads it as retired.
		{"/private/tmp/cn-rec/work-done", Backlog, "conduct-backlog-work-done-68b238"},
	} {
		if got := Name(c.project, c.epic); got != c.want {
			t.Errorf("Name(%q, %q) = %q, want %q", c.project, c.epic, got, c.want)
		}
	}
}

// epicTestProject is a project at a fixed path's stand-in: a temp dir with a board at docs/.
func epicTestProject(t *testing.T) (project, board string) {
	t.Helper()
	project = t.TempDir()
	board = filepath.Join(project, "docs")
	for _, d := range []string{filepath.Join(project, ".swarm", "briefs"), filepath.Join(board, "epics")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return project, board
}

// epicTestFile writes an empty file at path with its mtime at.
func epicTestFile(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestEpic(t *testing.T) {
	project, board := epicTestProject(t)
	briefs := filepath.Join(project, ".swarm", "briefs")
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	one := filepath.Join(briefs, "conduct-an-epic-with-a-slug-long-enough-one.md")
	two := filepath.Join(briefs, "conduct-an-epic-with-a-slug-long-enough-two.md")
	epicTestFile(t, one, at)
	epicTestFile(t, two, at.Add(time.Hour))
	cut := "conduct-an-epic-with-a-slug-long-e"
	st := store.Files{}
	check := func(what, name, want string) {
		t.Helper()
		if got := Epic(st, project, board, name); got != want {
			t.Errorf("%s: Epic(%q) = %q, want %q", what, name, got, want)
		}
	}
	// Two briefs share the cut name: the newest is the one running.
	check("two briefs, two newer", cut, "an-epic-with-a-slug-long-enough-two")
	epicTestFile(t, one, at.Add(2*time.Hour))
	check("two briefs, one newer", cut, "an-epic-with-a-slug-long-enough-one")
	// A longer name is cut first, so it finds the same brief.
	check("a name past 32", "conduct-an-epic-with-a-slug-long-enough-two-and-more", "an-epic-with-a-slug-long-enough-one")
	// No brief of its name: the one board epic whose conductor's name it is.
	epicTestFile(t, filepath.Join(board, "epics", "a-board-epic-whose-slug-is-long-to-cut.md"), at)
	check("no brief of its name, the board's epic", "conduct-a-board-epic-whose-slug-is", "a-board-epic-whose-slug-is-long-to-cut")
	// Neither: the name, as agent_name makes it, less conduct-.
	check("neither", "conduct-nothing-here", "nothing-here")
	check("neither, made a name", "Conduct-Nothing.Here", "nothing-here")
	// The backlog's conductor is backlog with no brief.
	check("the backlog's", Name(project, Backlog), Backlog)
}

// TestEpicNoBoard is Epic with no board and no .swarm: the name less conduct-.
func TestEpicNoBoard(t *testing.T) {
	if got := Epic(store.Files{}, filepath.Join(t.TempDir(), "gone"), "", "conduct-x"); got != "x" {
		t.Errorf("Epic with nothing to read = %q, want x", got)
	}
}
