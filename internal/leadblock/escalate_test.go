package leadblock

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// escalateRun is one Escalate of s1 in a blockProject with the kind: line given, agents.tsv and
// events.tsv holding agents and events: the events it recorded, one a line, what it printed and its
// error.
func escalateRun(t *testing.T, kindLine, agents, events string) (dir, recorded, out string, err error) {
	t.Helper()
	w, dir := blockProject(t, kindLine, nil)
	if err := os.MkdirAll(filepath.Join(dir, ".swarm"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"agents.tsv": agents, "events.tsv": events} {
		if err := os.WriteFile(filepath.Join(dir, ".swarm", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var rec []string
	var stdout bytes.Buffer
	d := Escalation{Writer: w, AgentsLog: filepath.Join(dir, ".swarm/agents.tsv"), EventsLog: filepath.Join(dir, ".swarm/events.tsv"),
		Record: func(command, target, outcome string) { rec = append(rec, command+"|"+target+"|"+outcome) }, Out: &stdout}
	err = Escalate(d, "s1", "2", `[{"url":"https://x/1"}]`)
	return dir, strings.Join(rec, "\n"), stdout.String(), err
}

const (
	escalateAgents  = "2026-11-01T00:00:00Z\tescalate\ts1\tclaude\tfable\te\tsid-1\n"
	escalateHead    = "**Escalated.** Attempt 2, built on Fable, failed, so no agent builds this story until the lead decides, then tells the user what it chose and why:\n\n"
	escalatePRs     = "\n\nThe attempts' PRs:\n\n- https://x/1\n"
	escalateRescope = "- Re-scope the story, then run `swarm.sh reset s1 <reason>`, which %s while it still says `kind: lead` (a kind you set yourself stays), and clears `attempts:`. When the board is in the story's repo, a builder reads the story from the branch it starts from: merge the re-scope as a board PR first, then reset and pull the board in one go. At most one reset per story: after a second failed escalate build, drop it.\n" +
		"- Or drop it: run `swarm.sh drop s1 <reason>`, which takes this story off the board, and commit the change in a board PR."
	escalateLine = "escalated: s1 is kind: lead now, for the lead to reset or drop\n"
	escalateRec  = "escalated|s1|ok (attempts 2, 1 PRs)"
)

// Each case is one recorded run of bash's escalate_story: the block it wrote, escalated_from:, its
// escalated event and its line. If the role read took the oldest line, the put-back text missed
// NoKindLine, the drop-only text missed a reset, or a word moved, a case goes red on its field.
func TestEscalate(t *testing.T) {
	for _, tc := range []struct {
		name, kind, agents, events, block, from string
	}{
		{name: "a kind put back", kind: "kind: code", agents: escalateAgents,
			block: escalateHead + strings.Replace(escalateRescope, "%s", "puts back `kind: code`", 1) + escalatePRs, from: "code"},
		{name: "no kind: line", agents: escalateAgents,
			block: escalateHead + strings.Replace(escalateRescope, "%s", "takes the `kind:` line out again (it had none, so it builds as code)", 1) + escalatePRs,
			from:  "code (default)"}, // bash's NO_KIND_LINE, as escalate_story wrote it
		{name: "reset once, so only the drop", kind: "kind: code", agents: escalateAgents,
			events: "2026-11-02T00:00:00Z\treset\ts1\t-\tok (re-scoped)\n2026-11-03T00:00:00Z\treset\ts1\t-\tok (again)\n",
			block:  escalateHead + "- It was reset once already (2026-11-02T00:00:00Z), and `swarm.sh reset` refuses a second, so drop it: run `swarm.sh drop s1 <reason>`, which takes this story off the board, and commit the change in a board PR." + escalatePRs,
			from:   "code"},
		{name: "the newest line is the escalate build", kind: "kind: code",
			agents: "2026-10-01T00:00:00Z\tcode\ts1\tclaude\topus\te\tsid-0\n" + escalateAgents,
			block:  escalateHead + strings.Replace(escalateRescope, "%s", "puts back `kind: code`", 1) + escalatePRs, from: "code"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, rec, out, err := escalateRun(t, tc.kind, tc.agents, tc.events)
			if err != nil {
				t.Fatalf("Escalate: %v", err)
			}
			if got := blockRead(t, dir, blockFile); got != tc.block {
				t.Errorf("block = %q, want %q", got, tc.block)
			}
			if got := blockRead(t, dir, stateFile); !strings.Contains(got, "kind: lead\n") || !strings.Contains(got, "\nescalated_from: "+tc.from+"\n") {
				t.Errorf("state file = %q, want kind: lead and escalated_from: %s", got, tc.from)
			}
			if rec != escalateRec || out != escalateLine {
				t.Errorf("recorded %q and printed %q, want %q and %q", rec, out, escalateRec, escalateLine)
			}
		})
	}
}

// The close of a build whose newest agents.tsv line is another role's, or with no line or no
// agents.tsv, changes nothing: no block, no state, no event, no line. If Escalate read the oldest
// line, or acted on no line, a case goes red.
func TestEscalateOtherRoles(t *testing.T) {
	for _, tc := range []struct{ name, agents string }{
		{name: "a code build after an escalate one", agents: escalateAgents + "2026-11-02T00:00:00Z\tcode\ts1\tclaude\topus\te\tsid-2\n"},
		{name: "another agent's escalate line", agents: "2026-11-01T00:00:00Z\tescalate\ts10\tclaude\tfable\te\tsid-1\n"},
		{name: "no line"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, rec, out, err := escalateRun(t, "kind: code", tc.agents, "")
			if err != nil || rec != "" || out != "" {
				t.Errorf("Escalate gave %v, recorded %q and printed %q; want nothing", err, rec, out)
			}
			if b, s := blockRead(t, dir, blockFile), blockRead(t, dir, stateFile); b != "(none)" || s != "(none)" {
				t.Errorf("block %q, state %q; want neither", b, s)
			}
		})
	}
}

// A block that fails is Escalate's error, with nothing recorded or printed, as lead_block's exit 1
// ended escalate_story before its record_event. If Escalate logged or said it anyway, this goes red.
func TestEscalateBlockFails(t *testing.T) {
	w, dir := blockProject(t, "kind: code", nil)
	if err := os.MkdirAll(filepath.Join(dir, ".swarm"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".swarm/agents.tsv"), []byte(escalateAgents), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".swarm/escalated"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	recorded := false
	d := Escalation{Writer: w, AgentsLog: filepath.Join(dir, ".swarm/agents.tsv"), EventsLog: filepath.Join(dir, ".swarm/events.tsv"),
		Record: func(string, string, string) { recorded = true }, Out: &stdout}
	err := Escalate(d, "s1", "2", "[]")
	want := "s1: could not create " + filepath.Join(dir, ".swarm/escalated") + " for its block, so the story is left as it was"
	if err == nil || err.Error() != want {
		t.Errorf("Escalate gave %v, want %q", err, want)
	}
	if recorded || stdout.Len() != 0 {
		t.Errorf("recorded %v and printed %q; want neither", recorded, stdout.String())
	}
}
