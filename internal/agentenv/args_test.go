package agentenv

import (
	"slices"
	"testing"
)

// argsBuilderRoles are bin/swarm.sh's BUILDER_ROLES.
var argsBuilderRoles = []string{"code", "code-risky", "code-sonnet", "docs", "chore", "escalate", "verify"}

// If a role's deny list loses `gh pr merge`, review-fallback loses a file tool or git commit or push, a
// builder gets them, or a flag leaves its place, this goes red.
func TestClaudeFlagsDenyList(t *testing.T) {
	head := []string{"--model", "opus", "--effort", "high", "--permission-mode", "auto", "--disallowedTools"}
	cases := []struct {
		role string
		deny []string
	}{
		{"code", []string{"Bash(gh pr merge:*)"}},
		{"conductor", []string{"Bash(gh pr merge:*)"}},
		{"review-fallback", []string{"Bash(gh pr merge:*)", "Edit", "Write", "NotebookEdit", "Bash(git commit:*)", "Bash(git push:*)"}},
	}
	for _, c := range cases {
		got := ClaudeFlags(Claude{Name: "s", Role: c.role, Model: "opus", Effort: "high", BuilderRoles: argsBuilderRoles})
		want := slices.Concat(head, c.deny, []string{"--settings", `{"env":{"SWARM_AGENT":"s"}}`})
		if !slices.Equal(got, want) {
			t.Errorf("ClaudeFlags for %s =\n %q\nwant\n %q", c.role, got, want)
		}
	}
}

// If the subagent model reaches a role that is no builder, a builder without the setting, or a
// builder with it loses the model or its _FORCE, this goes red.
func TestClaudeFlagsSubagentModel(t *testing.T) {
	plain := `{"env":{"SWARM_AGENT":"s"}}`
	forced := `{"env":{"SWARM_AGENT":"s","CLAUDE_CODE_SUBAGENT_MODEL":"haiku","CLAUDE_CODE_SUBAGENT_MODEL_FORCE":"1"}}`
	cases := []struct{ role, setting, want string }{
		{"code", "haiku", forced},
		{"verify", "haiku", forced},
		{"code", "", plain},
		{"critic", "haiku", plain},
		{"review-fallback", "haiku", plain},
	}
	for _, c := range cases {
		flags := ClaudeFlags(Claude{Name: "s", Role: c.role, Model: "opus", Effort: "high", SubagentModel: c.setting, BuilderRoles: argsBuilderRoles})
		if got := flags[len(flags)-1]; got != c.want {
			t.Errorf("--settings for %s with builder_subagent_model %q = %s, want %s", c.role, c.setting, got, c.want)
		}
	}
}

// The want values are bash's own output, recorded from start_agent's python3 json.dumps line over the
// same pairs: if a byte of argsSettings differs from it (an escape, a separator, the order, the case
// of a hex digit), this goes red.
func TestArgsSettingsMatchesBash(t *testing.T) {
	cases := []struct {
		env  []string
		want string
	}{
		{[]string{SwarmAgent, "s"}, `{"env":{"SWARM_AGENT":"s"}}`},
		{[]string{SwarmAgent, "code-x", argsSubagentModel, "haiku", argsSubagentModelForce, "1"},
			`{"env":{"SWARM_AGENT":"code-x","CLAUDE_CODE_SUBAGENT_MODEL":"haiku","CLAUDE_CODE_SUBAGENT_MODEL_FORCE":"1"}}`},
		{[]string{SwarmAgent, "q\"b\\s\tt\x7fd<>&é😀\x01/"},
			`{"env":{"SWARM_AGENT":"q\"b\\s\tt\u007fd<>&\u00e9\ud83d\ude00\u0001/"}}`},
		{[]string{SwarmAgent, "a\xffb\xed\xa0\x80c"}, `{"env":{"SWARM_AGENT":"a\udcffb\udced\udca0\udc80c"}}`},
		{[]string{SwarmAgent, "n\nl\rr\bb\ff"}, `{"env":{"SWARM_AGENT":"n\nl\rr\bb\ff"}}`},
	}
	for _, c := range cases {
		if got := argsSettings(c.env); got != c.want {
			t.Errorf("argsSettings(%q) = %s, want %s", c.env, got, c.want)
		}
	}
}

// If the resume command starts with a path, which herdr refuses, or loses the binary's _restore, the data file, the session (which a /clear moves off
// the data file's name) or a flag, this goes red.
func TestResumeArgv(t *testing.T) {
	got := ResumeArgv("/plug/swarm", RestoreFile("/c/swarm-dev/resume", "u-1"), "u-2", []string{"--model", "opus"})
	want := []string{"env", "/plug/swarm", "_restore", "/c/swarm-dev/resume/u-1.restore", "claude", "--resume", "u-2", "--model", "opus"}
	if !slices.Equal(got, want) {
		t.Errorf("ResumeArgv = %q, want %q", got, want)
	}
}

// If a planner is left read-only or rooted elsewhere, another codex gets a write sandbox, or the trust
// override reaches an untrusted root, one with a quote, backslash or control character, or one that is
// not UTF-8, or leaves a plain root, this goes red.
func TestCodexArgs(t *testing.T) {
	trust := func(root string) []string { return []string{"-c", `projects={"` + root + `"={trust_level="trusted"}}`} }
	ro := []string{"-s", "read-only"}
	cases := []struct {
		name, dir, root string
		distrusted      bool
		want            []string
	}{
		{"a planner", "/p/.swarm/e", "/p", false, slices.Concat([]string{"-s", "workspace-write", "-C", "/p/.swarm/e"}, trust("/p"))},
		{"a reviewer", "", "/p", false, slices.Concat(ro, trust("/p"))},
		{"a root with a dot and a space", "", "/my p/a.b", false, slices.Concat(ro, trust("/my p/a.b"))},
		{"a root with a letter past ASCII", "", "/p/é", false, slices.Concat(ro, trust("/p/é"))},
		{"no repo", "", "", false, ro},
		{"an untrusted root", "", "/p", true, ro},
		{"a root with a quote", "", `/p"q`, false, ro},
		{"a root with a backslash", "", `/p\q`, false, ro},
		{"a root with a newline", "", "/p\nq", false, ro},
		{"a root with a tab", "", "/p\tq", false, ro},
		{"a root with DEL", "", "/p\x7fq", false, ro},
		{"a root with a C1 control", "", "/p\u0085q", false, ro},
		{"a root that is not UTF-8", "", "/p\xffq", false, ro},
	}
	for _, c := range cases {
		if got := CodexArgs(c.dir, c.root, c.distrusted); !slices.Equal(got, c.want) {
			t.Errorf("%s: CodexArgs(%q, %q, %v) = %q, want %q", c.name, c.dir, c.root, c.distrusted, got, c.want)
		}
	}
}
