package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// nextPromptsTestLine is the queue line next_prompts_test's agent has.
const nextPromptsTestLine = "prompt: npb (prompt), exit: the user answers it in pane w:p1"

// nextPromptsTestWire is a next run in a project whose wait --lead queued nextPromptsTestLine for the
// builder npb in pane w:p1 (its own pane), with listing as the herdr list next read.
func nextPromptsTestWire(t *testing.T, listing string) *nextWire {
	t.Helper()
	proj := t.TempDir()
	lead := filepath.Join(proj, ".swarm", "lead")
	if err := os.MkdirAll(lead, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(lead, "seen"):                 "merge: x\n" + nextPromptsTestLine + "\n",
		filepath.Join(lead, "stuck"):                "npb\tw:p1\tblocked:-\tprompt\t1000\t1000\n",
		filepath.Join(proj, ".swarm", "agents.tsv"): "2026-12-12\tcode\tnpb\tclaude\topus\thigh\ts-npb\n",
	}
	for p, data := range files {
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := &call{store: store.Files{}, frame: frame{project: proj, agentsLog: filepath.Join(proj, ".swarm", "agents.tsv"),
		claudeProjects: filepath.Join(proj, "projects")}}
	return &nextWire{c: c, base: store.Files{}, agentsDone: true, listing: listing, listOK: listing != "",
		own: []string{"w:p1"}, ownRead: true}
}

// nextPromptsTestList is herdr's agent list with npb in w:p1 at status.
func nextPromptsTestList(status string) string {
	return `{"result":{"agents":[{"name":"npb","pane_id":"w:p1","agent_status":"` + status + `"}]}}`
}

// TestNextPromptsWiring checks that next reads wait --lead's queue and stuck record from the project's
// .swarm/lead, and herdr's list through the row program: a builder herdr shows blocked in its pane
// keeps its queue line, and one herdr shows working loses it. If someone points the wiring at another
// file, drops the own panes or skips the herdr check, a case goes red. The last check goes red if next does not
// hand the line question_minutes, which says when it names how long the question has waited.
func TestNextPromptsWiring(t *testing.T) {
	for _, c := range []struct {
		name, listing, want string
	}{
		{"blocked", nextPromptsTestList("blocked"), nextPromptsTestLine},
		{"working", nextPromptsTestList("working"), ""},
		{"no-list", "", nextPromptsTestLine},
	} {
		if got := strings.Join(nextPromptsTestWire(t, c.listing).prompts(), "\n"); got != c.want {
			t.Errorf("%s: prompts() = %q, want %q", c.name, got, c.want)
		}
	}
	w := nextPromptsTestWire(t, nextPromptsTestList("blocked"))
	w.c.frame.settings = []setting{{key: nextPromptsMinutesKey, value: "60"}}
	if got := w.prompts(); len(got) != 1 || !strings.HasPrefix(got[0], "prompt: npb (prompt) waiting ") {
		t.Errorf("with question_minutes at 60: prompts() = %q, want the line naming its wait", got)
	}
}
