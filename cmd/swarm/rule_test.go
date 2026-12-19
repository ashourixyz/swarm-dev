package main

import (
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/brief"
)

// _rule prints the named rule's text on stdout and its warning on stderr, exits 0 and writes nothing;
// with no name, a name the table lacks or the wrong number of arguments it exits exitUsage with one
// line. If the entry reads home, project or a setting from anywhere but the frame, drops the warning or
// takes another arity, a row goes red. The usage lines name the table's rules from brief.Names, so a rule
// a story adds edits no line here.
func TestRuleEntry(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/brief.md", []byte("B"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/AGENTS.md", []byte("x <!-- lesson: k -->\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"SWARMDEV_HOME=" + root + "/plugin", "SWARMDEV_PROJECT=" + root, "SWARMDEV_BOARD=" + root + "/docs"}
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
		if got.code != c.code || got.stdout != c.stdout || got.stderr != c.stderr || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want %d, %q, %q and no write",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.code, c.stdout, c.stderr)
		}
	}
	// A rule reads the frame's settings: costs-wait says its line under merge = agent alone.
	costsWait := " If the refusal ends `(costs money)`, only the user merges the named story, maybe days later: do not wait for it, and report yours as `not started: <slug> (waits on <other>'s merge)`."
	for merge, want := range map[string]string{"agent": costsWait, "human": ""} {
		got := runFixture(t, append(env, "SWARMDEV_CFG_merge="+merge), "", "_rule", "costs-wait")
		if got.code != 0 || got.stdout != want || got.stderr != "" {
			t.Errorf("costs-wait under merge = %s: code %d, stdout %q, stderr %q; want 0, %q and no stderr",
				merge, got.code, got.stdout, got.stderr, want)
		}
	}
}
