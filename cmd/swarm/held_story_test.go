package main

// The _held-story entry's wiring: where its block, its events line and its held line go. The hold's rules are
// internal/leadblock's.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// If the entry kept the held line to itself, or put its events line or its block where next and flow do not
// read them, a paused build would wait on a lead no one told: this goes red.
func TestHeldStory(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "")
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "s.md"), "---\nstatus: ready\nkind: code\n---\n")
	c, out, errs := leadLinesTestCall(root, "", "", "s", "paused", "[]")
	want := "held: s is kind: lead now (paused), for the lead to lift the hold with reset, or drop\n"
	if code := heldStoryRun(c); code != 0 || out.String() != want {
		t.Fatalf("_held-story s paused []: exit %d, stdout %q, stderr %q; want 0 and %q", code, out.String(), errs.String(), want)
	}
	for file, text := range map[string]string{"events.tsv": "\theld\ts\t-\tok (paused)\n", "escalated/s": "\nNo PR was found on story/s.\n"} {
		b, err := os.ReadFile(filepath.Join(root, ".swarm", file))
		if err != nil || !strings.Contains(string(b), text) {
			t.Errorf(".swarm/%s after _held-story holds %q (%v); want %q in it", file, b, err, text)
		}
	}
}
