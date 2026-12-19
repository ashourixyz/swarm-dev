package main

import (
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/brief"
)

// _rule prints the named rule's text on stdout and its warning on stderr, exits 0 and writes nothing;
// with no name, a name the table lacks or the wrong number of arguments it exits exitUsage with one
// line. If the entry reads home or project from anywhere but the frame, drops the warning or takes
// another arity, a row goes red.
func TestRuleEntry(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/brief.md", []byte("B"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/AGENTS.md", []byte("x <!-- lesson: k -->\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"SWARMDEV_HOME=" + root + "/plugin", "SWARMDEV_PROJECT=" + root, "SWARMDEV_BOARD=" + root + "/docs"}
	// names is the table's list as the usage lines give it, read from the table, so a rule another
	// file registers changes no row here.
	names := strings.Join(brief.Names(), ", ")
	missing := "swarm: " + root + "/plugin/rules.md is missing, so this brief carries none of swarm-dev's rules\n"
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
		if got.code != c.code || got.stdout != c.stdout || got.stderr != c.stderr || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want %d, %q, %q and no write",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.code, c.stdout, c.stderr)
		}
	}
}
