package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// fixMainSlugRun runs the entry with args and gives its exit code, stdout and stderr.
func fixMainSlugRun(args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	return fixMainSlug(c), out.String(), errs.String()
}

// If the entry turned the exit codes round, dropped the why line for a slug fix_main wrote (which
// board-pr still refuses), printed one for a plain slug, or failed on a missing log, a row goes red:
// fix_main_wrote reads only the exit code, and fix_main_slug_why only stdout.
func TestFixMainSlugExitAndLine(t *testing.T) {
	dir := t.TempDir()
	events := filepath.Join(dir, "events.tsv")
	if err := os.WriteFile(events, []byte("2026-12-01T09:01:00Z\tmain-red\tabc1234fff\tw:p1\tok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	why := func(slug string) string {
		return slug + " starts with fix-main-, which swarm.sh keeps for its own fix-main-<short sha> stories: " +
			"git ignores the board's stories/fix-main-*.md, so git add skips it; give the story another slug\n"
	}
	for _, tc := range []struct {
		name, slug, log, out string
		code                 int
	}{
		{"a fix-main slug fix_main wrote", "fix-main-abc1234", events, why("fix-main-abc1234"), 0},
		{"a planner's fix-main slug", "fix-main-go", events, why("fix-main-go"), 1},
		{"a fix-main-<short sha> no main-red line names", "fix-main-abc1235", events, why("fix-main-abc1235"), 1},
		{"a plain slug", "plain-story", events, "", 1},
		{"a missing log", "fix-main-abc1234", filepath.Join(dir, "none.tsv"), why("fix-main-abc1234"), 1},
	} {
		code, out, errs := fixMainSlugRun(tc.slug, tc.log)
		if code != tc.code || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.out)
		}
	}
}

// With a wrong number of arguments the entry stops in one line with exitUsage and prints no why line.
func TestFixMainSlugArgumentCount(t *testing.T) {
	for _, args := range [][]string{{}, {"fix-main-go"}, {"fix-main-go", "events.tsv", "extra"}} {
		code, out, errs := fixMainSlugRun(args...)
		// Written out here, not taken from fix_main_slug.go, so a change there goes red.
		want := "swarm: _fix-main-slug takes <slug> <events.tsv>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if code != exitUsage || out != "" || errs != want {
			t.Errorf("_fix-main-slug %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, code, out, errs, exitUsage, want)
		}
	}
}
