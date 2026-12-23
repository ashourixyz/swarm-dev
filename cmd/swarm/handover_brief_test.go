package main

import (
	"strings"
	"testing"
)

// If _handover-brief took a short or long argument list, or a frame AGENT_NAME_MAX that is no whole
// number, and printed a brief or exited other than exitUsage with a line, a row goes red.
func TestHandoverBriefUsage(t *testing.T) {
	env := handoff("", "")
	args := []string{"s1", "/src", "main", "stalled", "sonnet", "opus", ""}
	var bad []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, frameEnvAgentNameMax+"=") {
			bad = append(bad, kv)
		}
	}
	bad = append(bad, frameEnvAgentNameMax+"=x")
	for _, c := range []struct {
		name string
		env  []string
		args []string
	}{
		{"six arguments", env, args[:6]},
		{"nine arguments", env, append(append([]string{}, args...), "f", "x")},
		{"AGENT_NAME_MAX no number", bad, args},
	} {
		got := runFixture(t, c.env, "", append([]string{handoverBriefEntry}, c.args...)...)
		if got.code != exitUsage || got.stdout != "" || !strings.Contains(got.stderr, "swarm: "+handoverBriefEntry) {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d and a line on stderr", c.name, got.code, got.stdout, got.stderr, exitUsage)
		}
	}
}

// If a builder's brief _brief cannot write (no project brief in the frame) went on to a handover
// brief, or a worktree whose HEAD git cannot read printed one or exited 0, a rung would start on a
// brief that lacks its rules or names no branch head: each exits with one line and prints nothing,
// _brief's exitUsage and exitHandoverBrief, as set -e stopped bash's handover_brief.
func TestHandoverBriefStops(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no git: every git call fails
	args := []string{handoverBriefEntry, "s1", t.TempDir(), "main", "stalled", "sonnet", "opus", ""}
	withBrief := append(handoff("", ""), frameEnvProjectBrief+"="+t.TempDir()+"/brief.md")
	for _, c := range []struct {
		name, line string
		env        []string
		code       int
	}{
		{"no project brief", frameEnvProjectBrief + " is unset", handoff("", ""), exitUsage},
		{"no HEAD", "git cannot read HEAD", withBrief, exitHandoverBrief},
	} {
		got := runFixture(t, c.env, "", args...)
		if got.code != c.code || got.stdout != "" || !strings.Contains(got.stderr, c.line) {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d and %q", c.name, got.code, got.stdout, got.stderr, c.code, c.line)
		}
	}
}
