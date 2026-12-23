package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/codexreview"
)

// TestCodexReviewEnd checks how the entry ends on Review's end: its stdout printed, its fields kept for
// main's events.tsv line with an empty findings= written as findings=- (not counted, never a clean
// round, as event_fields wrote it), a die said after "swarm: " with its line in the die file, and any
// other line said bare with no die file, each with the end's exit.
func TestCodexReviewEnd(t *testing.T) {
	for _, c := range []struct {
		name, out, err, fields, die string
		end                         codexreview.ReviewEnd
	}{
		{name: "reviewed, its log unread", end: codexreview.ReviewEnd{Fields: []string{"role=code", "codex=reviewed", "findings="}, Out: "codex's review\n"},
			out: "codex's review\n", fields: "role=code\ncodex=reviewed\nfindings=-\n"},
		{name: "prompted", end: codexreview.ReviewEnd{Fields: []string{"codex=prompted"}, Message: "codex did not review: it asked", Die: true, Exit: 1},
			err: "swarm: codex did not review: it asked\n", fields: "codex=prompted\n", die: "codex did not review: it asked\n"},
		{name: "failed", end: codexreview.ReviewEnd{Fields: []string{"codex=failed"}, Message: "codex did not review: codex exited 3", Exit: 3},
			err: "codex did not review: codex exited 3\n", fields: "codex=failed\n"},
		{name: "stopped", end: codexreview.ReviewEnd{Exit: codexreview.FallbackStopped}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			var out, errb bytes.Buffer
			call := &call{stdout: &out, stderr: &errb, store: store.Files{},
				frame: frame{fieldsFile: filepath.Join(dir, "fields"), dieFile: filepath.Join(dir, "die")}}
			if got := codexReviewEnd(call, c.end); got != c.end.Exit {
				t.Errorf("exit %d, want %d", got, c.end.Exit)
			}
			if out.String() != c.out || errb.String() != c.err {
				t.Errorf("stdout %q and stderr %q, want %q and %q", out.String(), errb.String(), c.out, c.err)
			}
			for file, want := range map[string]string{"fields": c.fields, "die": c.die} {
				got, err := os.ReadFile(filepath.Join(dir, file))
				if err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if string(got) != want {
					t.Errorf("the %s file holds %q, want %q", file, got, want)
				}
			}
		})
	}
}
