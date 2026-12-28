package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/codexreview"
)

// TestCodexReviewEnd checks how the entry ends on Review's end: its stdout printed, its fields kept for
// its events.tsv line with an empty findings= written as findings=- (not counted, never a clean
// round, as event_fields wrote it), a die said after "swarm: " with its line kept, and any
// other line said bare and not kept, each with the end's exit.
func TestCodexReviewEnd(t *testing.T) {
	for _, c := range []struct {
		name, out, err, fields, die string
		end                         codexreview.ReviewEnd
	}{
		{name: "reviewed, its log unread", end: codexreview.ReviewEnd{Fields: []string{"role=code", "codex=reviewed", "findings="}, Out: "codex's review\n"},
			out: "codex's review\n", fields: "role=code codex=reviewed findings=-"},
		{name: "prompted", end: codexreview.ReviewEnd{Fields: []string{"codex=prompted"}, Message: "codex did not review: it asked", Die: true, Exit: 1},
			err: "swarm: codex did not review: it asked\n", fields: "codex=prompted", die: "codex did not review: it asked"},
		{name: "failed", end: codexreview.ReviewEnd{Fields: []string{"codex=failed"}, Message: "codex did not review: codex exited 3", Exit: 3},
			err: "codex did not review: codex exited 3\n", fields: "codex=failed"},
		{name: "stopped", end: codexreview.ReviewEnd{Exit: codexreview.FallbackStopped}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			call := &call{stdout: &out, stderr: &errb, store: store.Files{}, kept: &frameKept{}}
			if got := codexReviewEnd(call, c.end); got != c.end.Exit {
				t.Errorf("exit %d, want %d", got, c.end.Exit)
			}
			if out.String() != c.out || errb.String() != c.err {
				t.Errorf("stdout %q and stderr %q, want %q and %q", out.String(), errb.String(), c.out, c.err)
			}
			if got := strings.Join(call.kept.fields, " "); got != c.fields || call.kept.die != c.die {
				t.Errorf("it kept fields %q and die %q, want %q and %q", got, call.kept.die, c.fields, c.die)
			}
		})
	}
}

// If codex-review does not say its stop ends codex's tree itself, frameStop's TERM breaks up the tree that
// stop reads codex's processes off, and this goes red.
func TestCodexReviewStopsItsOwnTree(t *testing.T) {
	frameStopOwn.tree = false
	codexReviewRun(&call{stderr: io.Discard}) // no frame, so it ends there
	if frameStopTakeTree() {
		t.Error("codex-review leaves its processes to frameStop")
	}
	frameStopOwn.tree = false
}
