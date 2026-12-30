package hld

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The fixture's paths, under a temp project.
const (
	planTestBoard  = "board"
	planTestHLD    = "board/hld/h.md"
	planTestEpic   = "board/epics/e1.md"
	planTestMarker = ".swarm/h/writing-epics"
	planTestEvents = ".swarm/events.tsv"
)

// The fixture's file bodies.
const (
	planTestAgreed  = "---\nstatus: agreed\n---\n# H\n\n## Epics\n"
	planTestPlanned = "---\nstatus: agreed\nplanned: 2026-12-01\n---\n# H\n\n## Epics\n"
	planTestDraft   = "---\nstatus: draft\n---\n# H\n\n## Epics\n"
	planTestEpicH   = "---\nstatus: draft\nhld: h\n---\n# E1\n"
)

// planTestProject writes files (a path under the project to its body) into a temp project and
// returns the board over it.
func planTestProject(t *testing.T, inRepo bool, files map[string]string) PlanBoard {
	t.Helper()
	root := t.TempDir()
	for p, body := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return PlanBoard{
		Reader: frontmatter.Reader{Store: store.Files{}, Board: root + "/" + planTestBoard, ProjectDir: root},
		InRepo: inRepo,
	}
}

// planTestWith is the resumable fixture (an agreed HLD, an epic naming it, a marker listing it) with
// extra over it.
func planTestWith(extra map[string]string) map[string]string {
	files := map[string]string{
		planTestHLD:    planTestAgreed,
		planTestEpic:   planTestEpicH,
		planTestMarker: "e1\n",
	}
	for p, body := range extra {
		files[p] = body
	}
	return files
}

// TestPlanDue goes red if hld_due's port stops telling plan, finish and nothing apart: a planned:
// HLD planned again, a draft planned, an epic counted for an HLD whose name only starts its hld:, an
// interrupted run outside the repo never resumed, or a run whose epics have work on them overwritten.
func TestPlanDue(t *testing.T) {
	cases := []struct {
		name   string
		inRepo bool
		files  map[string]string
		want   string
	}{
		{"agreed with no epics plans", true, map[string]string{planTestHLD: planTestAgreed}, DuePlan},
		{"agreed with planned: finishes", true, map[string]string{planTestHLD: planTestPlanned}, DueFinish},
		{"draft is not due", true, map[string]string{planTestHLD: planTestDraft}, ""},
		{"an epic naming it in the repo is not due", true, planTestWith(nil), ""},
		{"an epic of h-2 does not make h planned", true,
			map[string]string{planTestHLD: planTestAgreed, planTestEpic: "---\nstatus: later\nhld: h-2\n---\n# E1\n"}, DuePlan},
		{"an epic of h-2 does not hold up h's finish", true,
			map[string]string{planTestHLD: planTestPlanned, planTestEpic: "---\nstatus: later\nhld: h-2\n---\n# E1\n"}, DueFinish},
		{"outside the repo a resumable marker plans", false, planTestWith(nil), DuePlan},
		{"outside the repo with planned: an epic naming it is not due", false,
			planTestWith(map[string]string{planTestHLD: planTestPlanned}), ""},
		{"outside the repo with no marker is not due", false,
			map[string]string{planTestHLD: planTestAgreed, planTestEpic: planTestEpicH}, ""},
		{"an epic the marker does not list is not due", false,
			planTestWith(map[string]string{"board/epics/e2.md": planTestEpicH}), ""},
		{"a started conductor is not due", false,
			planTestWith(map[string]string{planTestEvents: "2026-12-10T10:00:00Z\tconduct\te1\n"}), ""},
		{"a finished epic is not due", false,
			planTestWith(map[string]string{planTestEvents: "2026-12-10T10:00:00Z\tfinish\te1\n"}), ""},
		{"a finished epic the marker lists but the board lost is not due", false,
			planTestWith(map[string]string{planTestMarker: "e1\ngone\n", planTestEvents: "t\tfinish\tgone\n"}), ""},
		{"another epic's conductor still plans", false,
			planTestWith(map[string]string{planTestEvents: "t\tconduct\tother\nt\tmerge\te1\n"}), DuePlan},
		{"a story under an epic it wrote is not due", false,
			planTestWith(map[string]string{"board/stories/s.md": "---\nepic: e1\n---\n"}), ""},
		{"an epic under an epic it wrote is not due", false,
			planTestWith(map[string]string{"board/epics/c.md": "---\nparent: e1\n---\n"}), ""},
		{"the README is no epic", true,
			map[string]string{planTestHLD: planTestAgreed, "board/epics/README.md": planTestEpicH}, DuePlan},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := planTestProject(t, c.inRepo, c.files)
			got, err := b.Due(b.Reader.Board + "/hld/h.md")
			if err != nil {
				t.Fatalf("Due: %v", err)
			}
			if got != c.want {
				t.Errorf("Due = %q, want %q", got, c.want)
			}
		})
	}
}

// TestPlanResuming goes red if hld_resuming's port stops leaving an epic to the rerun that will
// overwrite it, or claims one on a board in the repo, where no run overwrites epics. The last case
// is the one where only the in-repo check says no: the epic is not on the board, so no board epic
// names the HLD and Due says plan.
func TestPlanResuming(t *testing.T) {
	const viewEpic = "view/epics/e1.md"
	for _, c := range []struct {
		name   string
		inRepo bool
		files  map[string]string
		epic   string
		want   bool
	}{
		{"outside the repo", false, planTestWith(nil), planTestEpic, true},
		{"in the repo", true, planTestWith(nil), planTestEpic, false},
		{"in the repo with an HLD due a plan", true,
			map[string]string{planTestHLD: planTestAgreed, viewEpic: planTestEpicH}, viewEpic, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := planTestProject(t, c.inRepo, c.files)
			got, err := b.Resuming(b.Reader.ProjectDir + "/" + c.epic)
			if err != nil || got != c.want {
				t.Errorf("Resuming = %v, %v; want %v", got, err, c.want)
			}
		})
	}
}

// TestPlanEpicsLast goes red if epics_last's port accepts an HLD with a section, text or a link of
// its own after ## Epics, or refuses one that ends on links to the board's epics.
func TestPlanEpicsLast(t *testing.T) {
	const head = "---\nstatus: agreed\n---\n# H\n\n## Epics\n"
	cases := []struct {
		name, body string
		want       bool
	}{
		{"links and blanks after the epics", head + "\n- [e1](../epics/e1.md)\n \t\n", true},
		{"nothing after the epics", head, true},
		{"a line after the epics list", head + "- [e1](../epics/e1.md)\nmore text\n", false},
		{"a section after the epics", head + "\n## Later\n", false},
		{"a link to an epic not on the board", head + "- [e9](../epics/e9.md)\n", false},
		{"a link whose text is another slug", head + "- [e2](../epics/e1.md)\n", false},
		{"a CR is no blank", head + "\r\n", false},
		{"no ## Epics", "---\nstatus: agreed\n---\n# H\n", false},
		{"## Epics only in the front matter", "---\n## Epics\n---\n# H\n", false},
		{"## Epics with no front matter", "# H\n## Epics\n", false},
		{"a later ## Epics decides", head + "## Other\n## Epics\n- [e1](../epics/e1.md)\n", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := planTestProject(t, true, map[string]string{planTestHLD: c.body, planTestEpic: planTestEpicH})
			got, err := b.EpicsLast(b.Reader.Board + "/hld/h.md")
			if err != nil || got != c.want {
				t.Errorf("EpicsLast = %v, %v; want %v", got, err, c.want)
			}
		})
	}
}

// TestPlanTop goes red if hld_top's or hld_lines' port keeps the front matter's planned: line, which
// a plan PR adds, or stops hld_top at another line than the last ## Epics.
func TestPlanTop(t *testing.T) {
	body := []byte("---\nstatus: agreed\nplanned: 2026-12-01\nplanned:x\n---\n# H\nplanned: in the body\n## Epics\n- [e1](../epics/e1.md)")
	wantTop := []string{"---", "status: agreed", "---", "# H", "planned: in the body", "## Epics"}
	if got := PlanTop(body); !slices.Equal(got, wantTop) {
		t.Errorf("PlanTop = %q, want %q", got, wantTop)
	}
	wantLines := append(slices.Clone(wantTop), "- [e1](../epics/e1.md)")
	if got := PlanLines(body); !slices.Equal(got, wantLines) {
		t.Errorf("PlanLines = %q, want %q", got, wantLines)
	}
	if got := PlanTop([]byte("---\n---\n# H\n")); len(got) != 0 {
		t.Errorf("PlanTop with no ## Epics = %q, want none", got)
	}
}
