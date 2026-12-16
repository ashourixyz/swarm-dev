package waitagent

import (
	"strings"
	"testing"
)

// builderRoles is BUILDER_ROLES as bin/swarm.sh builds it: the building group, then the legacy roles.
const builderRoles = "code code-risky code-sonnet docs chore escalate verify"

// builderLine is one agents.tsv line, as record_agent writes it, for agent name in role.
func builderLine(role, name string) string {
	return "2026-12-16\t" + role + "\t" + name + "\tclaude\topus\thigh\tsid-" + name + "\n"
}

// If IsBuilder drops a role of BUILDER_ROLES, matches a role by its prefix, or answers for another
// name's line, this goes red.
func TestIsBuilderEachBuilderRole(t *testing.T) {
	for _, role := range strings.Fields(builderRoles) {
		agents := builderLine("critic", "other") + builderLine(role, "wait-a")
		if !IsBuilder(agents, "wait-a", builderRoles) {
			t.Errorf("IsBuilder over a %s line = false, want true", role)
		}
		if IsBuilder(agents, "other", builderRoles) {
			t.Errorf("IsBuilder of a critic beside a %s line = true, want false", role)
		}
	}
	if IsBuilder(builderLine("code-risk", "wait-a"), "wait-a", builderRoles) {
		t.Error("IsBuilder over a code-risk line = true, want false: it is no role of BUILDER_ROLES")
	}
}

// If IsBuilder reads a critic as a builder, this goes red.
func TestIsBuilderCritic(t *testing.T) {
	if IsBuilder(builderLine("critic", "wait-a"), "wait-a", builderRoles) {
		t.Error("IsBuilder over a critic line = true, want false")
	}
}

// If IsBuilder reads the oldest of a name's lines, or any line but its newest, this goes red.
func TestIsBuilderNewestLineWins(t *testing.T) {
	cases := []struct {
		agents string
		want   bool
	}{
		{builderLine("critic", "wait-a") + builderLine("other", "x") + builderLine("code", "wait-a"), true},
		{builderLine("code", "wait-a") + builderLine("code", "x") + builderLine("critic", "wait-a"), false},
	}
	for _, c := range cases {
		if got := IsBuilder(c.agents, "wait-a", builderRoles); got != c.want {
			t.Errorf("IsBuilder(%q) = %v, want %v", c.agents, got, c.want)
		}
	}
}

// If IsBuilder answers true with no line for the name, an empty log or an empty role, this goes red.
func TestIsBuilderNoLine(t *testing.T) {
	for _, agents := range []string{"", builderLine("code", "wait-b"), "2026-12-16\t\twait-a\n", "x\n\n"} {
		if IsBuilder(agents, "wait-a", builderRoles) {
			t.Errorf("IsBuilder(%q) = true, want false", agents)
		}
	}
	// The newest line, though short of its other fields, still holds the role and name.
	if !IsBuilder("2026-12-16\tchore\twait-a", "wait-a", builderRoles) {
		t.Error("IsBuilder over a line with no trailing newline = false, want true")
	}
}
