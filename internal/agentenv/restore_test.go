package agentenv

import (
	"strings"
	"testing"
)

// TestKeep: the names a restore keeps are HERDR_ENV, the pane's, AGENT_ENV's and the story's, sorted,
// each once, and its prefixes AGENT_PREFIXES'.
func TestKeep(t *testing.T) {
	l := Lists{AgentEnv: []string{"PATH", "HOME"}, AgentPrefixes: []string{"LC_", "SWARM_"}, HerdrPaneEnv: []string{"HERDR_PANE_ID"}}
	keep, prefixes := l.Keep(" FX_TOKEN  PATH A_B ")
	if want := "A_B FX_TOKEN HERDR_ENV HERDR_PANE_ID HOME PATH"; strings.Join(keep, " ") != want {
		t.Errorf("Keep = %q, want %q", keep, want)
	}
	if strings.Join(prefixes, " ") != "LC_ SWARM_" {
		t.Errorf("Keep's prefixes = %q, want LC_ SWARM_", prefixes)
	}
}

// TestResumeRefusal: herdr's limits, each at its edge, and the argument each refusal names, as bash's
// resume_refusal named it: the last --option at or before the argument, else the first argument.
func TestResumeRefusal(t *testing.T) {
	many := func(n int) []string { return strings.Fields(strings.Repeat("x ", n)) }
	// joined is a command of n bytes joined: python3 and a second argument of n - 8 bytes.
	joined := func(n int) []string { return []string{"python3", strings.Repeat("b", n-len("python3 "))} }
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"64 arguments", many(64), ""},
		{"65 arguments", many(65), "65 arguments, more than 64"},
		{"8192 bytes joined", joined(8192), ""},
		{"8193 bytes joined", joined(8193), "8193 bytes, more than 8 KiB"},
		{"an apostrophe before any option", []string{"python3", "-I", "/r/it's/s.py", "claude"}, "python3 /r/it's/s.py has an apostrophe"},
		{"an apostrophe in an option's value", []string{"python3", "--settings", "{'a'}"}, "--settings {'a'} has an apostrophe"},
		{"an apostrophe in the option itself", []string{"python3", "--it's"}, "--it's --it's has an apostrophe"},
		{"a carriage return", []string{"python3", "/r/c\rr/s.py"}, "python3 has a control character"},
		{"a DEL after an option", []string{"python3", "--model", "a\x7f"}, "--model has a control character"},
		{"a C1 control", []string{"python3", "--x", "a\u0085"}, "--x has a control character"},
		{"the first rule broken wins", []string{"python3", "--a", "b\x01", "c'"}, "--a has a control character"},
		{"a path first", []string{"/plug/swarm", "_restore"}, "/plug/swarm is a path, and the first word must be a plain command name"},
		{"a relative path first", []string{"./swarm"}, "./swarm is a path, and the first word must be a plain command name"},
		{"a path second", []string{"env", "/plug/swarm"}, ""},
		{"printable non-ASCII is taken", []string{"python3", "/r/é 日本/s.py", "--model", "opus"}, ""},
	} {
		if got := ResumeRefusal(c.args); got != c.want {
			t.Errorf("%s: ResumeRefusal = %q, want %q", c.name, got, c.want)
		}
	}
}
