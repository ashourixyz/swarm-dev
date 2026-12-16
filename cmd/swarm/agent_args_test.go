package main

import (
	"regexp"
	"strings"
	"testing"
)

// agentArgsFrame is a frame with bin/swarm.sh's BUILDER_ROLES, RESUME_DIR /c/resume (none when
// resumeDir is false) and builder_subagent_model set to model.
func agentArgsFrame(resumeDir bool, model string) []string {
	env := []string{"PATH=/usr/bin", "SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=/p", "SWARMDEV_BOARD=/p/docs",
		"SWARMDEV_DIE_FILE=", "SWARMDEV_FIELDS_FILE=",
		"SWARMDEV_BUILDER_ROLES=code code-risky code-sonnet docs chore escalate verify",
		"SWARMDEV_CFG_builder_subagent_model=" + model, "SWARMDEV_SRC_builder_subagent_model=config"}
	if resumeDir {
		env = append(env, "SWARMDEV_RESUME_DIR=/c/resume")
	}
	return env
}

// agentArgsSessionRE is a version 4 UUID as python3's str(uuid.uuid4()) writes it.
var agentArgsSessionRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// If _agent-args claude stops printing a fresh version 4 session id, the flags or the resume command
// that names it, each in its marked section, stops passing the setting and BUILDER_ROLES on, or writes
// anything, this goes red.
func TestAgentArgsClaude(t *testing.T) {
	sessions := map[string]bool{}
	for range 2 {
		got := runFixture(t, agentArgsFrame(true, "haiku"), "", "_agent-args", "claude", "s", "code", "opus", "high")
		if got.code != 0 || got.stderr != "" || len(got.writes) != 0 {
			t.Fatalf("_agent-args claude: exit %d, stderr %q, writes %q; want exit 0 and nothing else", got.code, got.stderr, got.writes)
		}
		lines := strings.Split(strings.TrimSuffix(got.stdout, "\n"), "\n")
		session, ok := strings.CutPrefix(lines[0], agentArgsSessionMark)
		if !ok || !agentArgsSessionRE.MatchString(session) {
			t.Fatalf("first line %q, want %s and a version 4 UUID", lines[0], agentArgsSessionMark)
		}
		sessions[session] = true
		flags := []string{"--model", "opus", "--effort", "high", "--permission-mode", "auto", "--disallowedTools", "Bash(gh pr merge:*)",
			"--settings", `{"env":{"SWARM_AGENT":"s","CLAUDE_CODE_SUBAGENT_MODEL":"haiku","CLAUDE_CODE_SUBAGENT_MODEL_FORCE":"1"}}`}
		want := []string{lines[0]}
		for _, w := range flags {
			want = append(want, agentArgsFlagMark+w)
		}
		for _, w := range append([]string{"python3", "-I", "/c/resume/" + session + ".py", "claude", "--resume", session}, flags...) {
			want = append(want, agentArgsResumeMark+w)
		}
		if got, want := strings.Join(lines, "\n"), strings.Join(want, "\n"); got != want {
			t.Errorf("_agent-args claude printed\n%s\nwant\n%s", got, want)
		}
	}
	if len(sessions) != 2 {
		t.Errorf("two runs gave one session id: %v", sessions)
	}
}

// If a test's SWARM_SESSION_PIN stops naming the session in the id line and the resume command, this
// goes red.
func TestAgentArgsPin(t *testing.T) {
	pin := "00000000-0000-4000-8000-000000000001"
	got := runFixture(t, append(agentArgsFrame(true, ""), "SWARM_SESSION_PIN="+pin), "", "_agent-args", "claude", "s", "code", "opus", "high")
	if got.code != 0 || !strings.HasPrefix(got.stdout, agentArgsSessionMark+pin+"\n") ||
		!strings.Contains(got.stdout, agentArgsResumeMark+"/c/resume/"+pin+".py\n"+agentArgsResumeMark+"claude\n"+agentArgsResumeMark+"--resume\n"+agentArgsResumeMark+pin+"\n") {
		t.Errorf("_agent-args claude with a pin: exit %d, stdout %q, stderr %q; want the pin as the session", got.code, got.stdout, got.stderr)
	}
}

// If _agent-args codex stops printing CodexArgs' words one a line, or takes a <distrusted> other than
// 0 or 1, this goes red.
func TestAgentArgsCodex(t *testing.T) {
	cases := []struct{ dir, root, distrusted, want string }{
		{"/p/.swarm/e", "/p", "0", "-s\nworkspace-write\n-C\n/p/.swarm/e\n-c\nprojects={\"/p\"={trust_level=\"trusted\"}}\n"},
		{"", "/p", "1", "-s\nread-only\n"},
		{"", "", "0", "-s\nread-only\n"},
	}
	for _, c := range cases {
		got := runFixture(t, agentArgsFrame(true, ""), "", "_agent-args", "codex", c.dir, c.root, c.distrusted)
		if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("_agent-args codex %q %q %s: exit %d, stdout %q, stderr %q, writes %q; want exit 0 and %q",
				c.dir, c.root, c.distrusted, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
}

// If _agent-args prints any line for a word with a newline (which bash would read as two words, the
// second unchecked), runs with no RESUME_DIR, or takes a wrong form, this goes red.
func TestAgentArgsRefusals(t *testing.T) {
	cases := []struct {
		name   string
		frame  []string
		args   []string
		code   int
		stderr string
	}{
		{"an out dir with a newline", agentArgsFrame(true, ""), []string{"codex", "/p/a\nb", "/p", "0"}, 1, "holds a newline"},
		{"a model with a newline", agentArgsFrame(true, ""), []string{"claude", "s", "code", "op\nus", "high"}, 1, "holds a newline"},
		{"no RESUME_DIR", agentArgsFrame(false, ""), []string{"claude", "s", "code", "opus", "high"}, 1, "SWARMDEV_RESUME_DIR is unset"},
		{"a pin that is no UUID", append(agentArgsFrame(true, ""), "SWARM_SESSION_PIN=../x"), []string{"claude", "s", "code", "opus", "high"}, 1, "not a UUID"},
		{"no form", agentArgsFrame(true, ""), nil, exitUsage, "_agent-args takes"},
		{"another form", agentArgsFrame(true, ""), []string{"gemini", "s", "code", "opus", "high"}, exitUsage, "_agent-args takes"},
		{"claude short of an argument", agentArgsFrame(true, ""), []string{"claude", "s", "code", "opus"}, exitUsage, "_agent-args takes"},
		{"codex with a distrusted of yes", agentArgsFrame(true, ""), []string{"codex", "", "/p", "yes"}, exitUsage, "_agent-args takes"},
	}
	for _, c := range cases {
		got := runFixture(t, c.frame, "", append([]string{"_agent-args"}, c.args...)...)
		if got.code != c.code || got.stdout != "" || !strings.Contains(got.stderr, c.stderr) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit %d, no stdout and %q", c.name, got.code, got.stdout, got.stderr, c.code, c.stderr)
		}
	}
}
