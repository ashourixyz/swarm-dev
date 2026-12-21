package review_test

// An external test package: internal/next, whose NoteGroup and GroupConductor the test runs for real,
// imports internal/review.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// conductorTestBacklog is the backlog conductor's name bash's conductor_name backlog gave the recorded
// project, which the frame hands the binary.
const conductorTestBacklog = "conduct-backlog-proj-1f566f"

// conductorTestFiles is the recorded project: epic e; story s1 of epic e; b1 with no epic; two fix-main
// stories with no epic, abc1234 started by conduct-e (pane w:p3, by its tab record) and def5678 by the
// lead (no pane).
var conductorTestFiles = map[string]string{
	"docs/epics/e.md":                  "---\nstatus: active\n---\n# e\n",
	"docs/stories/s1.md":               "---\nstatus: review\nepic: e\n---\n# s1\n",
	"docs/stories/b1.md":               "---\nstatus: review\n---\n# b1\n",
	"docs/stories/fix-main-abc1234.md": "---\nstatus: review\n---\n# f\n",
	"docs/stories/fix-main-def5678.md": "---\nstatus: review\n---\n# f\n",
	".swarm/state/conduct-tab":         "w:p3 conduct-e\n",
	".swarm/events.tsv": "2026-10-28T10:00:00Z\tstory\tfix-main-abc1234\tw:p3\tok\n" +
		"2026-10-28T10:00:00Z\tstory\tfix-main-def5678\t-\tok\n",
}

// conductorTestDeps is Conductor's deps over the project at p, as cmd/swarm/story_conductor.go wires
// them: next's NoteGroup and GroupConductor, run for real, with conduct_epic and conductor_name as
// bash's gave them for this project.
func conductorTestDeps(p string) review.ConductorDeps {
	r := frontmatter.Reader{Store: store.Files{}, Board: p + "/docs", ProjectDir: p}
	h := next.HoldsDeps{Graph: graph.Graph{Reader: r},
		ConductEpic: func(name string) (string, error) { return strings.TrimPrefix(name, "conduct-"), nil }}
	c := next.ConductDeps{ConductorName: func(epic string) string {
		if epic == "backlog" {
			return conductorTestBacklog
		}
		return "conduct-" + epic
	}}
	return review.ConductorDeps{
		Epic: func(slug string) string {
			out, _, _ := r.FM(r.Board+"/stories/"+slug+".md", "epic")
			return strings.TrimRight(string(out), "\n")
		},
		NoteGroup:      h.NoteGroup,
		GroupConductor: c.GroupConductor,
	}
}

// TestConductor checks each story's conductor is the one bash's story_conductor named, recorded at
// 86bd1b98 by sourcing bin/lib with the project above: an epic story's is its epic's, a backlog story's
// the backlog's, a fix-main story's the conductor that started it, and with no conductor on record the
// backlog's. It goes red when a fix-main story's owner is ignored, or a story with no epic or no file
// gets an epic's conductor.
func TestConductor(t *testing.T) {
	p := t.TempDir() + "/proj"
	for name, text := range conductorTestFiles {
		f := filepath.Join(p, name)
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := conductorTestDeps(p)
	for slug, want := range map[string]string{
		"s1":               "conduct-e",
		"b1":               conductorTestBacklog,
		"fix-main-abc1234": "conduct-e",
		"fix-main-def5678": conductorTestBacklog,
		"gone":             conductorTestBacklog,
	} {
		got, err := review.Conductor(d, slug)
		if got != want || err != nil {
			t.Errorf("Conductor(%s) = %q, %v; want %q", slug, got, err, want)
		}
	}
}
