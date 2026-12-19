package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// conductMergeCase is one recorded run of a bash rule: its _rule name and argument, the three settings
// it was run under, and the testdata file that holds what it printed.
type conductMergeCase struct {
	file, rule, arg     string
	merge, costs, stack string
}

// conductMergeCases are bash's runs, recorded at 972f496d by sourcing bin/lib/board.sh and
// bin/lib/build.sh and running each function with CFG_merge, CFG_merge_costs and CFG_stack_on_clash
// set, its stdout written to testdata/conduct_merge/<file>.txt. They take every branch of the seven
// rules: an epic and backlog, merge = human and agent, merge_costs off and on, stack_on_clash off and on.
var conductMergeCases = []conductMergeCase{
	{"conduct-merge-e-human", conductMergeName, "e", "human", "off", "off"},
	{"conduct-merge-e-human-costs", conductMergeName, "e", "human", "on", "off"},
	{"conduct-merge-e-human-stack", conductMergeName, "e", "human", "off", "on"},
	{"conduct-merge-e-agent", conductMergeName, "e", "agent", "off", "off"},
	{"conduct-merge-e-agent-costs", conductMergeName, "e", "agent", "on", "off"},
	{"conduct-merge-e-agent-costs-stack", conductMergeName, "e", "agent", "on", "on"},
	{"conduct-merge-backlog-human", conductMergeName, "backlog", "human", "off", "off"},
	{"conduct-merge-backlog-human-costs", conductMergeName, "backlog", "human", "on", "off"},
	{"conduct-merge-backlog-human-stack", conductMergeName, "backlog", "human", "off", "on"},
	{"conduct-merge-backlog-agent", conductMergeName, "backlog", "agent", "off", "off"},
	{"conduct-merge-backlog-agent-costs", conductMergeName, "backlog", "agent", "on", "off"},
	{"conduct-merge-backlog-agent-costs-stack", conductMergeName, "backlog", "agent", "on", "on"},
	{"merge-note-e", conductMergeNoteName, "e", "human", "off", "off"},
	{"merge-note-backlog", conductMergeNoteName, "backlog", "human", "off", "off"},
	{"startable-e", conductMergeStartName, "e", "human", "off", "off"},
	{"startable-backlog", conductMergeStartName, "backlog", "human", "off", "off"},
	{"fix-main", conductMergeFixMainName, "", "human", "off", "off"},
	{"costs-wait-human", conductMergeCostsName, "", "human", "off", "off"},
	{"costs-wait-human-costs", conductMergeCostsName, "", "human", "on", "off"},
	{"costs-wait-agent", conductMergeCostsName, "", "agent", "off", "off"},
	{"costs-wait-agent-costs", conductMergeCostsName, "", "agent", "on", "off"},
	{"held-ready", conductMergeHeldName, "", "human", "off", "off"},
	{"stacked-start", conductMergeStackedName, "", "human", "off", "off"},
	{"stacked-start-stack", conductMergeStackedName, "", "human", "off", "on"},
}

// conductMergeInput is an Input whose settings are merge, merge_costs and stack_on_clash.
func conductMergeInput(merge, costs, stack string) Input {
	set := map[string]string{conductMergeKey: merge, conductMergeCostsKey: costs, conductMergeStackKey: stack}
	return Input{Setting: func(key string) string { return set[key] }}
}

// TestConductMergeRecorded runs each recorded case through _rule's table and wants bash's bytes.
func TestConductMergeRecorded(t *testing.T) {
	for _, c := range conductMergeCases {
		t.Run(c.file, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join("testdata", "conduct_merge", c.file+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			r, ok := Lookup(c.rule)
			if !ok {
				t.Fatalf("no rule %s in the table", c.rule)
			}
			var args []string
			if c.arg != "" {
				args = []string{c.arg}
			}
			if len(args) != r.Arity {
				t.Fatalf("%s takes %d arguments, the case gives %d", c.rule, r.Arity, len(args))
			}
			out, warn := r.Text(conductMergeInput(c.merge, c.costs, c.stack), args)
			if out != string(want) || warn != "" {
				t.Errorf("_rule %s %s (merge %s, merge_costs %s, stack_on_clash %s):\ngot  %q\nwant %q\nwarn %q",
					c.rule, c.arg, c.merge, c.costs, c.stack, out, want, warn)
			}
		})
	}
}

// TestConductMergeEpicEnd is tests/pr_removes_story_test.sh's Go check (docs/port/tests.tsv): the
// conductor brief's epic-end lines. Under merge = agent the epic leaves the board with its last story's
// PR, and finish is only for a board outside the repo; under merge = human the conductor hands the
// epic to the user with swarm.sh review; the backlog conductor has no epic to end.
func TestConductMergeEpicEnd(t *testing.T) {
	flat := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	agentEnd := []string{
		"the epic leaves the board with its last story's PR, whose brief deletes the epic file. Run",
		"`swarm.sh finish <epic>` only on a board outside the repo, or when the epic file is still there after",
	}
	humanEnd := "run `swarm.sh review <epic> <every PR URL still waiting>`: the epic leaves the board once they all merge."
	agent := flat(ConductMerge(conductMergeInput("agent", "off", "off"), "e"))
	for _, line := range agentEnd {
		if !strings.Contains(agent, line) {
			t.Errorf("the epic conductor under merge = agent lacks the epic-end line %q", line)
		}
	}
	if human := flat(ConductMerge(conductMergeInput("human", "off", "off"), "e")); !strings.Contains(human, humanEnd) {
		t.Errorf("the epic conductor under merge = human lacks the epic-end line %q", humanEnd)
	}
	for _, merge := range []string{"human", "agent"} {
		backlog := flat(ConductMerge(conductMergeInput(merge, "off", "off"), "backlog"))
		if strings.Contains(backlog, agentEnd[0]) || strings.Contains(backlog, humanEnd) {
			t.Errorf("the backlog conductor under merge = %s has an epic-end line", merge)
		}
	}
}
