package main

import (
	"io"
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
// no report, whose queued kind gives queued and exits code, and whose step kind's no-agent read gives
// nextGreenLine. Its skip file is skip.
func nextGreenWire(skip, queued string, code int) *nextWire {
	listing := `{"result":{"agents":[{"name":"conduct-e1","pane_id":"w:1","agent_status":"idle"}]}}`
	w := &nextWire{c: &call{store: store.Files{}, frame: frame{project: filepath.Dir(skip)}}, base: store.Files{},
		herdrEnv: true, agentsDone: true, listing: listing, listOK: true, own: []string{"w:1"}, ownRead: true,
		fields: map[string]nextArmsAgent{"conduct-e1": {Name: "conduct-e1", Pane: "w:1", Epic: "e1"}},
		costs:  map[string]string{}, window: reportwindowFor(skip), bounded: true}
	w.run = func(stdout io.Writer, args ...string) int {
		switch args[0] {
		case nextArmsQueuedKind:
			_, _ = io.WriteString(stdout, queued)
			return code
		case nextArmsStepKind:
			_, _ = io.WriteString(stdout, "no-agent\t"+nextGreenLine+"\nno-agent-exit\t0\n")
			return 0
		}
		return 1
	}
	return w
}

// TestNextQueuedKeepsGreenPRsOnACutRead checks next's queued lines when its PR read is cut. In issue
// 2072 a cut read left next naming no green PR: if the whole queued read is cut and next prints
// nothing and names no cut read, or drops the green no-review: line the heads pass gave, this goes
// red. The read cut inside the bash (its not checked: line) keeps that line beside its own, and a
// queued: line naming the same story and head takes the green line's place, so the PR is named once.
func TestNextQueuedKeepsGreenPRsOnACutRead(t *testing.T) {
	for _, c := range []struct {
		name, queued string
		code         int
		want, cut    string
	}{
		{name: "whole read cut", code: bridgeCutExit, want: nextGreenLine, cut: "_next-reads queued\n"},
		{name: "list cut in the bash",
			queued: "name\tconduct-e1\nqueued\tnot checked: o/r's open PRs waiting for a review (gh pr list cut at 30 s)\n",
			want:   "not checked: o/r's open PRs waiting for a review (gh pr list cut at 30 s) (conduct-e1)\n" + nextGreenLine},
		{name: "queued names it",
			queued: "name\tconduct-e1\nqueued\tqueued: o/r #1 story/g1 green 40m with no review on bbbbbbb\n",
			want:   "queued: o/r #1 story/g1 green 40m with no review on bbbbbbb (conduct-e1)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			skip := filepath.Join(t.TempDir(), "skip")
			if got := strings.Join(nextGreenWire(skip, c.queued, c.code).queued(), "\n"); got != c.want {
				t.Errorf("queued():\n got %q\nwant %q", got, c.want)
			}
			got, _ := os.ReadFile(skip)
			if string(got) != c.cut {
				t.Errorf("skip file = %q, want %q", got, c.cut)
			}
		})
	}
}
