package main

import (
	"strconv"
	"testing"
)

// If _name-slug stops reading a board file's line as its slug, prints a slug when none or two match,
// or runs with the wrong number of arguments, this goes red. review.NameSlug's own test holds the
// matching rule; next_test-style runs in tests/agent_names_test.sh hold the bash that calls it.
func TestNameSlugEntry(t *testing.T) {
	const cut = "conduct-claude-security-everywhe"
	board := "/proj/docs/epics/other.md\n/proj/docs/epics/claude-security-everywhere.md\n"
	if got := runFixture(t, handoff("", ""), board, "_name-slug", cut, "conduct-"); got.code != 0 ||
		got.stdout != "claude-security-everywhere\n" || got.stderr != "" {
		t.Errorf("_name-slug over board files: code %d, stdout %q, stderr %q; want 0 and the long epic",
			got.code, got.stdout, got.stderr)
	}
	if got := runFixture(t, nil, "e1\ne10\n", "_name-slug", "conduct-e1", "conduct-"); got.code != 0 ||
		got.stdout != "e1\n" {
		t.Errorf("_name-slug over bare slugs, with no frame: code %d, stdout %q; want 0 and e1", got.code, got.stdout)
	}
	for _, stdin := range []string{"", "e10\n", "claude-security-everywhere\nclaude-security-everywhere-two\n"} {
		if got := runFixture(t, handoff("", ""), stdin, "_name-slug", cut, "conduct-"); got.code != nameSlugNone ||
			got.stdout != "" || got.stderr != "" {
			t.Errorf("_name-slug over %q: code %d, stdout %q, stderr %q; want %d and nothing", stdin, got.code,
				got.stdout, got.stderr, nameSlugNone)
		}
	}
	for _, args := range [][]string{{}, {cut}, {cut, "conduct-", "extra"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_name-slug"}, args...)...)
		// Written out here, not taken from names.go, so a change there goes red.
		line := "swarm: _name-slug takes <name> <prefix>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != line {
			t.Errorf("_name-slug %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, got.code, got.stdout,
				got.stderr, exitUsage, line)
		}
	}
}
