package main

import (
	"strings"
	"testing"
)

// If _rung-late took a short or long argument list, or a frame with no usable SLOW_PROMPT_TIMEOUT_MS or
// STATE_DIR, or answered a usage error with rung.Late's unsure (2, a pane start_rung keeps), a row goes
// red; so does an <err> that says the brief did not go out, or was refused, exiting other than 1 with
// nothing said.
func TestRungLateUsageAndClearErr(t *testing.T) {
	env := handoff("", "")
	without := func(drop string) []string {
		var out []string
		for _, kv := range env {
			if !strings.HasPrefix(kv, drop+"=") {
				out = append(out, kv)
			}
		}
		return out
	}
	for _, c := range []struct {
		name string
		env  []string
		args []string
	}{
		{"two arguments", env, []string{"s1", "opus"}},
		{"five arguments", env, []string{"s1", "opus", "e", "step-up", "x"}},
		{"no SLOW_PROMPT_TIMEOUT_MS", without(frameEnvSlowPromptTimeoutMs), []string{"s1", "opus", "e"}},
		{"SLOW_PROMPT_TIMEOUT_MS no number", append(without(frameEnvSlowPromptTimeoutMs), frameEnvSlowPromptTimeoutMs+"=x"), []string{"s1", "opus", "e"}},
		{"no STATE_DIR", without(frameEnvStateDir), []string{"s1", "opus", "e"}},
	} {
		got := runFixture(t, c.env, "", append([]string{"_rung-late"}, c.args...)...)
		if got.code != rungLateUsage || got.stderr == "" || got.stdout != "" {
			t.Errorf("_rung-late, %s: code %d, stdout %q, stderr %q; want %d, a line on stderr", c.name, got.code, got.stdout, got.stderr, rungLateUsage)
		}
	}
	// An err that says the brief did not go out, or that herdr refused it as agent_blocked: 1, no warning.
	for _, e := range []string{"s1: its pane could not be read", "s1: herdr did not send it the brief (agent_blocked); may or may not have the brief"} {
		got := runFixture(t, env, "", "_rung-late", "s1", "opus", e)
		if got.code != 1 || got.stdout != "" || got.stderr != "" {
			t.Errorf("_rung-late over %q: code %d, stdout %q, stderr %q; want 1 and nothing said", e, got.code, got.stdout, got.stderr)
		}
	}
}
