package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The _epic-env entry prints the names of the epic's open stories with no newline and exits 0, or prints
// the refusal on stdout and exits 1. Which stories count is internal/conduct's TestEpicEnv. If the entry
// ended its line, put a refusal on stderr or exited 0 on one, this goes red.
func TestEpicEnvEntry(t *testing.T) {
	board := t.TempDir()
	if err := os.MkdirAll(filepath.Join(board, "stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	for slug, fields := range map[string]string{
		"a-ready":  "status: ready\nkind: code\nepic: e\nenv: [FX_READY]",
		"b-done":   "status: done\nkind: code\nepic: e\nenv: [FX_DONE]",
		"c-review": "status: review\nkind: docs\nepic: e\nenv: [FX_REVIEW, FX_TWO]",
		"d-gone":   "status: ready\nkind: code\nepic: gone\nenv: [FX_GONE]",
	} {
		if err := os.WriteFile(filepath.Join(board, "stories", slug+".md"), []byte("---\n"+fields+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"FX_READY", "FX_DONE", "FX_REVIEW", "FX_TWO"} {
		t.Setenv(name, "1")
	}
	frame := append(handoff(), "SWARMDEV_BOARD="+board)
	if got := runFixture(t, frame, "", "_epic-env", "e"); got.code != 0 || got.stdout != "FX_READY FX_REVIEW FX_TWO" || got.stderr != "" {
		t.Errorf("_epic-env e: exit %d, stdout %q, stderr %q; want exit 0 and the open stories' names", got.code, got.stdout, got.stderr)
	}
	want := board + "/stories/d-gone.md: env: FX_GONE is not set here"
	if got := runFixture(t, frame, "", "_epic-env", "gone"); got.code != 1 || len(got.stdout) < len(want) || got.stdout[:len(want)] != want || got.stderr != "" {
		t.Errorf("_epic-env gone: exit %d, stdout %q, stderr %q; want exit 1 and %q on stdout", got.code, got.stdout, got.stderr, want)
	}
}
