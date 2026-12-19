package main

import (
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/brief"
)

// _rule prints the named rule's text on stdout and its warning on stderr, exits 0 and writes nothing;
// with no name, a name the table lacks or the wrong number of arguments it exits exitUsage with one
// line, and with a frame whose CAP_ROUND is unset it exits exitUsage too. If the entry reads home,
// project, the round cap or the findings log from anywhere but the frame, drops the warning or takes
// another arity, a row goes red.
func TestRuleEntry(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/brief.md", []byte("B"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/AGENTS.md", []byte("x <!-- lesson: k -->\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"SWARMDEV_HOME=" + root + "/plugin", "SWARMDEV_PROJECT=" + root, "SWARMDEV_BOARD=" + root + "/docs",
		"SWARMDEV_CAP_ROUND=5", "SWARMDEV_FINDINGS_LOG=" + root + "/.swarm/f.tsv"}
	missing := "swarm: " + root + "/plugin/rules.md is missing, so this brief carries none of swarm-dev's rules\n"
	names := strings.Join(brief.Names(), ", ")
	for _, c := range []struct {
		name           string
		args           []string
		code           int
		stdout, stderr string
	}{
		{"project-rules", []string{"_rule", "project-rules", root + "/brief.md"}, 0, "B\nx <!-- lesson: k -->\n", missing},
		{"no rule", []string{"_rule"}, exitUsage, "", "swarm: _rule takes a rule (" + names + "), and was given none\n"},
		{"an unknown rule", []string{"_rule", "nope"}, exitUsage, "", "swarm: _rule has no rule 'nope' (rules: " + names + ")\n"},
		{"no brief path", []string{"_rule", "project-rules"}, exitUsage, "",
			"swarm: usage: _rule project-rules <brief path> (takes 1, was given 0)\n"},
		{"two brief paths", []string{"_rule", "project-rules", root + "/brief.md", root + "/brief.md"}, exitUsage, "",
			"swarm: usage: _rule project-rules <brief path> (takes 1, was given 2)\n"},
	} {
		got := runFixture(t, env, "", c.args...)
		ruleTestCheck(t, c.name, got, c.code, c.stdout, c.stderr)
	}
	// finding-rule takes the round cap and the findings log from the frame.
	got := runFixture(t, env, "", "_rule", "finding-rule")
	for _, want := range []string{"(from review round 5)", root + "/.swarm/f.tsv 2>/dev/null"} {
		if got.code != 0 || !strings.Contains(got.stdout, want) {
			t.Errorf("finding-rule: code %d, stdout lacks %q:\n%s", got.code, want, got.stdout)
		}
	}
	got = runFixture(t, env[:3], "", "_rule", "project-rules", root+"/brief.md")
	ruleTestCheck(t, "CAP_ROUND unset", got, exitUsage, "",
		"swarm: _rule: SWARMDEV_CAP_ROUND is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh\n")
}

// ruleTestCheck fails the test when a _rule run's exit code, stdout or stderr is not the one wanted, or it wrote.
func ruleTestCheck(t *testing.T, name string, got result, code int, stdout, stderr string) {
	t.Helper()
	if got.code != code || got.stdout != stdout || got.stderr != stderr || len(got.writes) != 0 {
		t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want %d, %q, %q and no write",
			name, got.code, got.stdout, got.stderr, got.writes, code, stdout, stderr)
	}
}
