package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// planlessRun runs the entry with changes on stdin and args, and gives its exit code, stdout and stderr.
func planlessRun(changes string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(changes), stdout: &out, stderr: &errs, store: store.Files{}}
	return planlessStories(c), out.String(), errs.String()
}

// planlessWarning is the warning for slug, written out here so a change to boardpr.Warning goes red.
func planlessWarning(slug string) string {
	return "board-pr: warning: " + slug + " is a kind: code story that no /plan-epic or /plan-hld run wrote; " +
		"plan its work with /plan-epic <epic>, or, for a fix, give it fix: true or the link to the GitHub issue it was filed from\n"
}

// If the entry warned for a lead story, a fix: true story, a story linking its issue, one its epic's
// lead.json names or one in its own epic's scope PR, or stopped warning for a plain code story, or
// exited non-zero (which would read as a refusal), a row goes red.
func TestPlanlessStoriesWarnings(t *testing.T) {
	wt, swarm := t.TempDir(), t.TempDir()
	stories := filepath.Join(wt, "board", "stories")
	if err := os.MkdirAll(stories, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(swarm, "pe-w"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(swarm, "pe-w", "lead.json"), []byte(`{"stories":[{"slug":"planned"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for slug, text := range map[string]string{
		"plain":   "---\nkind: code\nepic: pe-w\n---\n\n# plain\n",
		"lead":    "---\nkind: lead\n---\n\n# lead\n",
		"fix":     "---\nkind: code\nfix: true\n---\n\n# fix\n",
		"issue":   "---\nkind: code\n---\n\n# issue\n\nhttps://github.com/o/r/issues/1702, ask 3.\n",
		"planned": "---\nkind: code\nepic: pe-w\n---\n\n# planned\n",
		"loose":   "---\nkind: code\n---\n\n# loose\n",
		"dotted":  "---\nkind: code\nepic: Pe.Dot\n---\n\n# dotted\n",
	} {
		if err := os.WriteFile(filepath.Join(stories, slug+".md"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	add := func(slugs ...string) string {
		var b strings.Builder
		for _, s := range slugs {
			b.WriteString("A\tboard/stories/" + s + ".md\n")
		}
		return b.String()
	}
	for _, tc := range []struct {
		name, changes, scope, want string
	}{
		{"a plain code story", add("plain"), "-", planlessWarning("plain")},
		{"a plain code story with no epic:", add("loose"), "-", planlessWarning("loose")},
		{"a lead story", add("lead"), "-", ""},
		{"a fix: true story", add("fix"), "-", ""},
		{"a story linking its issue", add("issue"), "-", ""},
		{"a story its epic's lead.json names", add("planned"), "-", ""},
		{"a plain story in its own epic's scope PR", add("plain"), "pe-w", ""},
		{"a plain story in another epic's scope PR", add("plain"), "pe-x", planlessWarning("plain")},
		{"a Pe.Dot story in scope-pe-dot, its epic's name made clean", add("dotted"), "pe-dot", ""},
		{"a Pe.Dot story in any other PR", add("dotted"), "-", planlessWarning("dotted")},
		{"a plain story only modified", "M\tboard/stories/plain.md\n", "-", ""},
		{"all of them", add("fix", "issue", "lead", "loose", "plain", "planned"), "-", planlessWarning("loose") + planlessWarning("plain")},
		{"a new story it cannot read", add("gone"), "-", "board-pr: warning: cannot read board/stories/gone.md, so whether a plan wrote it is unknown\n"},
	} {
		code, out, errs := planlessRun(tc.changes, wt, "board/", swarm, tc.scope)
		if code != 0 || out != "" || errs != tc.want {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, nothing, %q", tc.name, code, out, errs, tc.want)
		}
	}
}

// With a wrong number of arguments the entry stops in one line with exitUsage.
func TestPlanlessStoriesArgumentCount(t *testing.T) {
	for _, args := range [][]string{{}, {"wt", "board/", "swarm"}, {"wt", "board/", "swarm", "-", "extra"}} {
		code, out, errs := planlessRun("", args...)
		want := "swarm: _planless-stories takes <worktree> <board rel> <swarm dir> <scope epic|->, and was given " +
			strconv.Itoa(len(args)) + " argument(s)\n"
		if code != exitUsage || out != "" || errs != want {
			t.Errorf("_planless-stories %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, code, out, errs, exitUsage, want)
		}
	}
}
