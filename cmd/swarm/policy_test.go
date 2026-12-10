package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// policyFrame is handoff's frame with min_model, risky_effort and fallback_reviewer as given, and the
// die file as given.
func policyFrame(dieFile, minModel, risky, fallback string) []string {
	return append(handoff(dieFile, ""),
		"SWARMDEV_CFG_min_model="+minModel, "SWARMDEV_SRC_min_model=config",
		"SWARMDEV_CFG_risky_effort="+risky, "SWARMDEV_SRC_risky_effort=config",
		"SWARMDEV_CFG_fallback_reviewer="+fallback, "SWARMDEV_SRC_fallback_reviewer=config")
}

// If the entry stops reading a setting from the frame, prints anything but the one line, or writes a
// file on success, this goes red. The lines are written out here, not taken from internal/policy.
func TestPolicyEntryReadsTheFrame(t *testing.T) {
	for _, c := range []struct {
		role, minModel, risky, fallback, want string
	}{
		{"code-risky", "sonnet", "high", "", "claude opus high\n"},
		{"review-fallback", "sonnet", "xhigh", "opus", "claude opus high\n"},
		{"review-fallback", "sonnet", "xhigh", "", "claude sonnet high\n"},
		{"chore", "haiku", "xhigh", "", "claude haiku medium\n"},
		{"chore", "opus", "xhigh", "", "claude opus medium\n"},
	} {
		got := runFixture(t, policyFrame("", c.minModel, c.risky, c.fallback), "", "policy", c.role)
		if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("policy %s (min_model %q, risky_effort %q, fallback_reviewer %q): code %d, stdout %q, stderr %q, "+
				"writes %q; want 0, %q, nothing and none", c.role, c.minModel, c.risky, c.fallback, got.code,
				got.stdout, got.stderr, got.writes, c.want)
		}
	}
}

// If an unknown role stops dying with exit 1 and its line, on stderr and as the die file's one line,
// or a missing, empty or extra argument does anything but print the usage and exit exitUsage, or a
// run with no frame gives a line, this goes red.
func TestPolicyEntryRefusals(t *testing.T) {
	die := filepath.Join(t.TempDir(), "die")
	line := "unknown role 'nope' (epic epic-review hld hld-review hld-lead survey lead skeptic critic codex code " +
		"code-risky code-sonnet docs chore escalate conduct review review-fallback)"
	got := runFixture(t, policyFrame(die, "sonnet", "xhigh", ""), "", "policy", "nope")
	if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+line+"\n" || !slices.Equal(got.writes, []string{die}) {
		t.Errorf("policy nope: code %d, stdout %q, stderr %q, writes %q; want 1, nothing, %q and the die file",
			got.code, got.stdout, got.stderr, got.writes, "swarm: "+line+"\n")
	}
	if data, err := os.ReadFile(die); err != nil || string(data) != line+"\n" {
		t.Errorf("policy nope's die file: %q, %v; want %q", data, err, line+"\n")
	}
	for _, args := range [][]string{{}, {""}, {"code", "extra"}} {
		got := runFixture(t, policyFrame("", "sonnet", "xhigh", ""), "", append([]string{"policy"}, args...)...)
		if got.code != exitUsage || got.stdout != "" || got.stderr != "swarm: usage: swarm.sh policy <role>\n" {
			t.Errorf("policy %q: code %d, stdout %q, stderr %q; want %d, nothing and the usage line", args, got.code,
				got.stdout, got.stderr, exitUsage)
		}
	}
	if got := runFixture(t, []string{"PATH=/usr/bin"}, "", "policy", "code"); got.code != exitUsage || got.stdout != "" {
		t.Errorf("policy code with no frame: code %d, stdout %q; want %d and nothing", got.code, got.stdout, exitUsage)
	}
	if got := runFixture(t, policyFrame("", "", "xhigh", ""), "", "policy", "code"); got.code != 1 || got.stdout != "" ||
		got.stderr != "swarm: min_model is '', not one of haiku sonnet opus fable\n" {
		t.Errorf("policy code with no min_model: code %d, stdout %q, stderr %q; want 1, nothing and the min_model line",
			got.code, got.stdout, got.stderr)
	}
}
