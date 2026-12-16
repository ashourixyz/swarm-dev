package planunasked

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

const planUnaskedToday = "2026-12-16"

// planUnaskedBoard is a temp project, its board in docs/, with a later epic lt and an active epic act,
// and a Writer over it whose lock always takes.
func planUnaskedBoard(t *testing.T) (frontmatter.Writer, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs/epics"), 0o755); err != nil {
		t.Fatal(err)
	}
	for slug, status := range map[string]string{"lt": "later", "act": "active"} {
		text := "---\nstatus: " + status + "\n---\n\n# " + slug + "\n"
		if err := os.WriteFile(filepath.Join(dir, "docs/epics", slug+".md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lock := func(string, time.Duration) (func() error, error) { return func() error { return nil }, nil }
	r := frontmatter.Reader{Store: store.Files{}, Board: filepath.Join(dir, "docs"), ProjectDir: dir}
	return frontmatter.Writer{Reader: r, Lock: lock, CheckKeys: true}, dir
}

// planUnaskedState is epic <slug>'s state file now, "" when there is none.
func planUnaskedState(t *testing.T, dir, slug string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, ".swarm/board-state/epics", slug))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Each case is one plan_unasked path. If --declined counted only first, if a second epic passed, if a
// bad slug or an active epic was written, or if the value lost its declined, a case goes red on its
// line, its error or the state file. {dir} in an error is the project.
func TestPlanUnasked(t *testing.T) {
	for _, tc := range []struct {
		name, line, err, state string
		args                   []string
	}{
		{name: "later", args: []string{"lt"}, line: "plan-unasked: lt, planned unasked on " + planUnaskedToday,
			state: "unasked_plan: " + planUnaskedToday + "\nunasked_plan@base:\n"},
		{name: "declined after the epic", args: []string{"lt", "--declined"}, line: "plan-unasked: lt, declined on " + planUnaskedToday,
			state: "unasked_plan: declined " + planUnaskedToday + "\nunasked_plan@base:\n"},
		{name: "active", args: []string{"act"}, err: "plan-unasked: act is not a later epic"},
		{name: "bad slug", args: []string{"Lt"}, err: "plan-unasked: no epic {dir}/docs/epics/Lt.md: " + Usage},
		{name: "no epic", args: nil, err: "plan-unasked: no epic {dir}/docs/epics/.md: " + Usage},
		{name: "two", args: []string{"lt", "act"}, err: "plan-unasked: one epic only: " + Usage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, dir := planUnaskedBoard(t)
			line, err := PlanUnasked(w, tc.args, planUnaskedToday)
			if tc.err != "" {
				if want := strings.ReplaceAll(tc.err, "{dir}", dir); err == nil || err.Error() != want {
					t.Errorf("error %v, want %q", err, want)
				}
				if st := planUnaskedState(t, dir, "lt") + planUnaskedState(t, dir, "act"); st != "" {
					t.Errorf("a refusal wrote state %q", st)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if line != tc.line {
				t.Errorf("line %q, want %q", line, tc.line)
			}
			if st := planUnaskedState(t, dir, "lt"); st != tc.state {
				t.Errorf("state %q, want %q", st, tc.state)
			}
		})
	}
}
