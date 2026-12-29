package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/stacktext"
)

// conductRulesProjects is the CLAUDE_PROJECTS record.sh recorded goal_rule under.
const conductRulesProjects = "/claude/projects"

// conductRulesCases are bash's runs, recorded at 0822c6d9 into testdata/conduct_rules/<name>.txt, name for
// name: goal off and 3, escalate_after 0 and 2, escalate_ladder empty and sonnet,opus, an epic (e) and the
// backlog.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/brief/testdata/conduct_rules/record.sh
var conductRulesCases = []struct {
	name string
	text func() string
}{
	{"auth", conductRulesAuth},
	{"goal", func() string { return conductRulesGoal(conductRulesIn("3", 2, "")) }},
	{"goal-ladder", func() string { return conductRulesGoal(conductRulesIn("3", 2, "sonnet,opus")) }},
	{"goal-if-on-off", func() string { return conductRulesGoalIfOn(conductRulesIn("off", 2, "")) }},
	{"goal-if-on-off-ladder", func() string { return conductRulesGoalIfOn(conductRulesIn("off", 2, "sonnet,opus")) }},
	{"goal-if-on", func() string { return conductRulesGoalIfOn(conductRulesIn("3", 2, "")) }},
	{"goal-if-on-ladder", func() string { return conductRulesGoalIfOn(conductRulesIn("3", 2, "sonnet,opus")) }},
	{"give-up-off-0", func() string { return conductRulesGiveUp(conductRulesIn("off", 0, "")) }},
	{"give-up-off-2", func() string { return conductRulesGiveUp(conductRulesIn("off", 2, "")) }},
	{"give-up-goal-0", func() string { return conductRulesGiveUp(conductRulesIn("3", 0, "")) }},
	{"give-up-goal-2", func() string { return conductRulesGiveUp(conductRulesIn("3", 2, "")) }},
	{"stacked-e", func() string { return conductRulesStacked("e") }},
	{"stacked-backlog", func() string { return conductRulesStacked("backlog") }},
	{"clash", conductRulesClash},
}

// conductRulesIn is the input for goal, escalate_after and escalate_ladder, with record.sh's projects folder.
func conductRulesIn(goal string, after int, ladder string) conductRulesInput {
	return conductRulesInput{Goal: goal, EscalateAfter: after, Ladder: ladder, Projects: conductRulesProjects}
}

// conductRulesRecorded is the bash's recorded text for case name.
func conductRulesRecorded(t *testing.T, name string) string {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("testdata", "conduct_rules", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(want)
}

// TestConductRulesRecorded wants each rule's text to be bash's bytes for each recorded case.
func TestConductRulesRecorded(t *testing.T) {
	for _, c := range conductRulesCases {
		t.Run(c.name, func(t *testing.T) {
			if got, want := c.text(), conductRulesRecorded(t, c.name); got != want {
				t.Errorf("%s:\ngot  %q\nwant %q", c.name, got, want)
			}
		})
	}
}

// TestConductRulesPushLine wants stacktext.BaseMergePush("<base>")'s line in the stacked and clash
// rules' text, as it stands in the bash's recorded output, and clash_rule's part sentence as bash prints it.
func TestConductRulesPushLine(t *testing.T) {
	push := stacktext.BaseMergePush("<base>")
	for _, c := range []struct {
		name, text string
		line       string // the recorded line the push line stands in
	}{
		{"stacked-e", conductRulesStacked("e"), "  " + push},
		{"stacked-backlog", conductRulesStacked("backlog"), "  " + push},
		{"clash", conductRulesClash(), push + " Send it with"},
	} {
		if !strings.Contains("\n"+conductRulesRecorded(t, c.name), "\n"+c.line+"\n") {
			t.Fatalf("%s: the recorded output has no line %q", c.name, c.line)
		}
		if !strings.Contains(c.text, "\n"+c.line+"\n") {
			t.Errorf("%s: the Go text lacks stacktext's push line %q", c.name, c.line)
		}
	}
	part := "A part's words are compared past a leading `§`, `#`, \"the\", \"a\" or \"an\", so `x.md:merge queue` and `x.md:merge base` do not clash.\n"
	if !strings.Contains(conductRulesRecorded(t, "clash"), part) {
		t.Fatalf("the recorded clash rule has no part sentence %q", part)
	}
	if !strings.Contains(conductRulesClash(), part) {
		t.Errorf("clash rule lacks the part sentence %q", part)
	}
}
