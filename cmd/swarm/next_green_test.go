package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// nextGreenLine is the green no-review: line the step's no-agent read gives for story g1's PR.
const nextGreenLine = "no-review: g1 https://github.com/o/r/pull/1 green with no review on bbbbbbb, exit: " +
	"swarm.sh review-agent g1 https://github.com/o/r/pull/1, or tell its conductor to start it"

// nextGreenWire is a next run inside herdr with the conductor conduct-e1 running in its own pane and
// no report, whose no-agent read gave nextGreenLine. Its deadline is far off, and its skip file is skip.
func nextGreenWire(skip string) *nextWire {
	listing := `{"result":{"agents":[{"name":"conduct-e1","pane_id":"w:1","agent_status":"idle"}]}}`
	return &nextWire{c: &call{store: store.Files{}, frame: frame{project: filepath.Dir(skip)}}, base: store.Files{},
		herdrEnv: true, agentsDone: true, listing: listing, listOK: true, own: []string{"w:1"}, ownRead: true,
		costs: map[string]string{}, window: reportwindowFor(skip), bounded: true,
		noAgentRead: true, noAgentOK: true, noAgentGot: []string{nextGreenLine}}
}

// If a next whose whole queued read was cut named no cut read, or dropped the green no-review: line the
// heads pass gave (issue 2072), this goes red. So it does if a not checked: line hides that line, or a
// queued: line for the same story and head leaves it in, naming the PR twice.
func TestNextQueuedKeepsGreenPRsOnACutRead(t *testing.T) {
	skip := filepath.Join(t.TempDir(), "skip")
	w := nextGreenWire(skip)
	w.window.End = nextBoardPast
	if got := strings.Join(w.queued(), "\n"); got != nextGreenLine {
		t.Errorf("queued() with the whole read cut = %q, want %q", got, nextGreenLine)
	}
	if got, _ := os.ReadFile(skip); string(got) != "queued: lines\n" {
		t.Errorf("skip file = %q, want the queued: lines' read", got)
	}
	for queued, want := range map[string]string{
		"not checked: o/r's open PRs waiting for a review (gh pr list cut at 30 s) (conduct-e1)": nextGreenLine,
		"queued: o/r #1 story/g1 green 40m with no review on bbbbbbb (conduct-e1)":               "",
	} {
		if got := strings.Join(w.greenNoReview([]string{queued}), "\n"); got != want {
			t.Errorf("greenNoReview beside %q = %q, want %q", queued, got, want)
		}
	}
}
