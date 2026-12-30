package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The dialog entry prints the logged: line for a story on the frame's board and exits 0, or dies with
// exit 1 on a result it does not know. It writes nothing. If it printed nothing, exited another way or
// took its two arguments the other way round, this goes red.
func TestDialogEntry(t *testing.T) {
	board := t.TempDir()
	if err := os.MkdirAll(filepath.Join(board, "stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(board, "stories", "s1.md"), []byte("---\nstatus: ready\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		result, stdout, stderr string
		code                   int
	}{
		{result: "accepted", stdout: "logged: dialog s1 accepted\n"},
		{result: "maybe", stderr: "swarm: dialog: the result must be accepted or dismissed, not 'maybe'\n", code: 1},
	} {
		got := runFixture(t, append(handoff(), "SWARMDEV_BOARD="+board), "", dialogEntry, "s1", tc.result)
		if got.code != tc.code || got.stdout != tc.stdout || got.stderr != tc.stderr || len(got.writes) != 0 {
			t.Errorf("dialog s1 %s: exit %d, stdout %q, stderr %q, writes %q; want exit %d, stdout %q, stderr %q and no write",
				tc.result, got.code, got.stdout, got.stderr, got.writes, tc.code, tc.stdout, tc.stderr)
		}
	}
}
