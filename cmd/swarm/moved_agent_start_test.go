package main

// The tests of `swarm.sh agent` starting a planner that were bash until this file, over movedAgentsRig. The
// start line is read out of the command files themselves, so what they tell the lead to run is what runs here.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// movedAgentStartDoc is a file of commands/, its words joined by one space each.
func movedAgentStartDoc(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(tellRepo(t), "commands", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(text)), " ")
}

// movedAgentStartArgs is the `swarm.sh agent <tab>-$1 ...` line doc gives the lead, without swarm.sh, for agent
// name of plan slug in proj, run as a critic.
func movedAgentStartArgs(t *testing.T, doc, tab, slug, name, proj string) []string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(tellRepo(t), "commands", doc))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(text)) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "swarm.sh agent "+tab+"-$1 ") {
			line = strings.NewReplacer("$1", slug, "<name>", name, "<role>", "critic", `"$PWD"`, proj, `"<project>"`, proj).Replace(line)
			return strings.Fields(line)[1:]
		}
	}
	t.Fatalf("commands/%s gives no `swarm.sh agent %s-$1` line", doc, tab)
	return nil
}

// movedAgentStartCalls is what r's herdr log holds after its first skip bytes: each pane open, agent start,
// report and prompt, in order, a prompt with its brief's text.
func movedAgentStartCalls(r *movedAgentsRig, skip int) string {
	var calls []string
	for line := range strings.Lines(r.read("herdr.log")[skip:]) {
		f := strings.Fields(line)
		switch strings.Join(f[:min(2, len(f))], " ") {
		case "tab create", "pane split":
			calls = append(calls, "open")
		case "agent start":
			calls = append(calls, "start "+f[2])
		case "pane report-agent":
			calls = append(calls, "report")
		case "agent prompt":
			brief, _, _ := strings.Cut(strings.Join(f[3:], " "), " --")
			calls = append(calls, "prompt "+brief)
		}
	}
	return strings.Join(calls, ", ")
}

// The start lines of commands/plan-epic.md and commands/plan-hld.md start two agents of one plan, and
// another plan's beside them, each with its own brief and a critic's row in agents.tsv. If a line went back to
// bare names, or gave two agents one brief path, a start would clash or get another's brief; if a start changed its order, or
// lost its record, or let a name through that a live agent's cut holds, this goes red.
func TestMovedAgentStartPlans(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), "", "sonnet")
	type plan struct{ doc, tab, slug, name string }
	plans := []plan{
		{"plan-epic.md", "scope", "a", "split-critic"},
		{"plan-epic.md", "scope", "a", "lead"},
		{"plan-epic.md", "scope", "b", "split-critic"},
		{"plan-hld.md", "plan", "2026-12-05-alpha", "critic"},
		{"plan-hld.md", "plan", "2026-12-05-alpha", "hld-lead"},
		{"plan-hld.md", "plan", "2026-12-05-beta", "critic"},
		{"plan-epic.md", "scope", "port-board-readers-alpha", "survey-constraints"},
	}
	clash := plan{"plan-epic.md", "scope", "port-board-readers-beta", "survey-constraints"}
	args := func(p plan) []string { return movedAgentStartArgs(t, p.doc, p.tab, p.slug, p.name, r.proj) }
	// Every brief is written before the first start, as two plans at once write theirs.
	for _, p := range append(plans, clash) {
		a := args(p)
		brief := filepath.Join("proj", a[len(a)-1])
		if err := os.MkdirAll(filepath.Join(r.root, filepath.Dir(brief)), 0o755); err != nil {
			t.Fatal(err)
		}
		r.write(brief, "brief of "+p.name+" for "+p.slug+"\n")
	}
	for _, p := range plans {
		skip := len(r.read("herdr.log"))
		code, out := r.run(nil, args(p)...)
		agent := p.name + "-" + p.slug
		agent = agent[:min(32, len(agent))]
		r.is(agent+"'s calls", movedAgentStartCalls(r, skip), "open, start "+agent+", report, prompt brief of "+p.name+" for "+p.slug)
		if row := "\tcritic\t" + agent + "\tclaude\t"; code != 0 || strings.Count(r.read("proj/.swarm/agents.tsv"), row) != 1 {
			t.Errorf("%s: exit %d, want 0 and one row with %q:\n%s\n%s", agent, code, row, r.read("proj/.swarm/agents.tsv"), out)
		}
	}
	skip := len(r.read("herdr.log"))
	code, out := r.run(nil, args(clash)...)
	r.is("the clash's calls", movedAgentStartCalls(r, skip), "")
	r.says(out, "would run as survey-constraints-port-board-re, its first 32 characters")
	if code == 0 {
		t.Error("a name that shares a live agent's first 32 characters was started")
	}
}

// The rules a planning lead reads that no command enforces. If one is reworded out of its file, or out of
// the large epic's paragraph, its row goes red.
func TestMovedAgentStartRules(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, doc, from, to, rule string }{
		{"the split critic flags a child's bare-file Areas entry", "plan-epic.md", "A large epic", "A medium epic",
			"no child's **Areas:** line names a bare file where only part of it will change (the finding names the `file:part` entries to write instead)"},
		{"each child of a split writes an Areas line", "plan-epic.md", "A large epic", "A medium epic",
			"and an **Areas:** line naming the `file:part` areas it will change"},
		{"the plans at once are plan_parallel's", "swarm.md", "", "", "fewer plans run than `swarm.sh config plan_parallel` prints"},
	} {
		text := movedAgentStartDoc(t, c.doc)
		from, to := strings.Index(text, c.from), strings.LastIndex(text, c.to)
		if from < 0 || to < from || !strings.Contains(text[from:to], c.rule) {
			t.Errorf("%s: commands/%s does not say %q between %q and %q", c.name, c.doc, c.rule, c.from, c.to)
		}
	}
}
