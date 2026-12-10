package policy

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// policyDefaults are the settings as bin/settings/ ships them: min_model sonnet, risky_effort xhigh,
// fallback_reviewer empty.
var policyDefaults = Settings{MinModel: "sonnet", RiskyEffort: "xhigh"}

// policyBashTimeout bounds the one bash run TestRolesMatchBash makes.
const policyBashTimeout = 30 * time.Second

// If a role's program, model or effort changes, or a role is dropped or added without its line here,
// this goes red. The lines are written out here, not read from the table, so a change there shows.
func TestLineEveryRole(t *testing.T) {
	want := map[string]string{
		"epic": "claude fable high", "epic-review": "claude fable xhigh", "hld": "claude fable high",
		"hld-review": "claude fable xhigh", "hld-lead": "claude fable xhigh", "survey": "claude sonnet high",
		"lead": "claude opus xhigh", "skeptic": "claude opus high", "critic": "claude opus high",
		"codex": "codex default high", "code": "claude opus high", "code-risky": "claude opus xhigh",
		"code-sonnet": "claude sonnet high", "docs": "claude sonnet medium",
		// chore's own model is haiku: the default min_model raises it to sonnet, at its own effort.
		"chore": "claude sonnet medium", "escalate": "claude fable xhigh", "conduct": "claude opus high",
		"review": "claude opus high", "review-fallback": "claude sonnet high",
	}
	if got := len(Roles()); got != len(want) {
		t.Errorf("Roles() has %d roles, want %d: %q", got, len(want), Roles())
	}
	for _, r := range Roles() {
		got, err := Line(r, policyDefaults)
		if err != nil || got != want[r] {
			t.Errorf("Line(%q) = %q, %v; want %q", r, got, err, want[r])
		}
	}
}

// If a setting stops reaching its role, reaches another, or the min_model floor raises a model at or
// above it, lowers one, or touches a model off the ladder (codex's, a full model name), this goes red.
func TestLineSettings(t *testing.T) {
	for _, c := range []struct {
		name, role, want string
		s                Settings
	}{
		{"risky_effort high reaches code-risky", "code-risky", "claude opus high",
			Settings{MinModel: "sonnet", RiskyEffort: "high"}},
		{"risky_effort leaves code alone", "code", "claude opus high",
			Settings{MinModel: "sonnet", RiskyEffort: "high"}},
		{"fallback_reviewer names review-fallback's model", "review-fallback", "claude opus high",
			Settings{MinModel: "sonnet", RiskyEffort: "xhigh", FallbackReviewer: "opus"}},
		{"fallback_reviewer leaves review alone", "review", "claude opus high",
			Settings{MinModel: "sonnet", RiskyEffort: "xhigh", FallbackReviewer: "haiku"}},
		{"a fallback_reviewer below min_model is raised", "review-fallback", "claude sonnet high",
			Settings{MinModel: "sonnet", RiskyEffort: "xhigh", FallbackReviewer: "haiku"}},
		{"a full model name in fallback_reviewer is left as set", "review-fallback", "claude claude-opus-4-1 high",
			Settings{MinModel: "fable", RiskyEffort: "xhigh", FallbackReviewer: "claude-opus-4-1"}},
		{"a 1M fallback_reviewer is left as set", "review-fallback", "claude opus[1m] high",
			Settings{MinModel: "fable", RiskyEffort: "xhigh", FallbackReviewer: "opus[1m]"}},
		{"min_model haiku keeps chore on haiku", "chore", "claude haiku medium",
			Settings{MinModel: "haiku", RiskyEffort: "xhigh"}},
		{"min_model opus raises docs", "docs", "claude opus medium", Settings{MinModel: "opus", RiskyEffort: "xhigh"}},
		{"min_model opus leaves escalate on fable", "escalate", "claude fable xhigh",
			Settings{MinModel: "opus", RiskyEffort: "xhigh"}},
		{"min_model fable raises code", "code", "claude fable high", Settings{MinModel: "fable", RiskyEffort: "xhigh"}},
		{"min_model fable leaves codex as it is", "codex", "codex default high",
			Settings{MinModel: "fable", RiskyEffort: "xhigh"}},
	} {
		if got, err := Line(c.role, c.s); err != nil || got != c.want {
			t.Errorf("%s: Line(%q, %+v) = %q, %v; want %q", c.name, c.role, c.s, got, err, c.want)
		}
	}
}

// If an unknown role stops failing, or its error stops naming it and every role in order, or a
// min_model off the ladder gives a line, this goes red.
func TestLineRefusals(t *testing.T) {
	_, err := Line("no-such-role", policyDefaults)
	want := "unknown role 'no-such-role' (epic epic-review hld hld-review hld-lead survey lead skeptic critic codex " +
		"code code-risky code-sonnet docs chore escalate conduct review review-fallback)"
	var unknown UnknownRoleError
	if !errors.As(err, &unknown) || err.Error() != want {
		t.Errorf("Line(no-such-role) error = %v; want %q", err, want)
	}
	for _, m := range []string{"", "gpt-5", "Sonnet"} {
		line, err := Line("code", Settings{MinModel: m, RiskyEffort: "xhigh"})
		var floor MinModelError
		if !errors.As(err, &floor) || line != "" ||
			err.Error() != "min_model is '"+m+"', not one of haiku sonnet opus fable" {
			t.Errorf("Line(code) with min_model %q = %q, %v; want no line and the min_model error", m, line, err)
		}
	}
}

// If the Go role list and bin/swarm.sh's ROLE_GROUPS (which BUILDER_ROLES comes from) part, in name
// or order, or the Go ladder and LADDER_MODELS do, this goes red. bash itself evaluates the two lines
// and drops each group's name, so the lists compared are the values bash holds.
func TestRolesMatchBash(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "bin", "swarm.sh"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), policyBashTimeout)
	defer cancel()
	// Each is one line of bin/swarm.sh: a split one fails the eval or leaves its variable unset.
	cmd := exec.CommandContext(ctx, "bash", "-c", `set -eu
eval "$(grep -E '^(ROLE_GROUPS|LADDER_MODELS)=' "$1")"
r=""; for g in ${ROLE_GROUPS}; do r+=" ${g#*:}"; done; echo "${r//,/ }"; echo "${LADDER_MODELS}"`, "_", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bash over %s: %v\n%s", script, err, out)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("bash printed %d lines, want the roles and LADDER_MODELS: %q", len(lines), out)
	}
	if bash := strings.Fields(lines[0]); !slices.Equal(Roles(), bash) {
		t.Errorf("the Go roles:\n%q\nbin/swarm.sh's ROLE_GROUPS:\n%q", Roles(), bash)
	}
	if bash := strings.Fields(lines[1]); !slices.Equal(ladder, bash) {
		t.Errorf("the Go ladder:\n%q\nbin/swarm.sh's LADDER_MODELS:\n%q", ladder, bash)
	}
}
