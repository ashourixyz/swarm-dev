package main

import (
	"strings"
	"testing"
)

// If a form stops printing its text (push its base's line), takes its arguments in another order (bash passes child, parent,
// parent PR, child PR, base), adds or drops a newline, or writes a file, a row goes red.
func TestStackTextForms(t *testing.T) {
	rule := runFixture(t, nil, "", "_stack-text", "rule")
	if rule.code != 0 || !strings.HasPrefix(rule.stdout, "Merge no other story's branch into yours") ||
		strings.Count(rule.stdout, "\n") != 1 || !strings.HasSuffix(rule.stdout, "\n") || rule.stderr != "" || len(rule.writes) != 0 {
		t.Errorf("_stack-text rule: code %d, stdout %q, stderr %q, writes %v", rule.code, rule.stdout, rule.stderr, rule.writes)
	}
	push := runFixture(t, nil, "", "_stack-text", "push", "<base>")
	if push.code != 0 || !strings.HasPrefix(push.stdout, "Once you have merged `origin/<base>` into your branch") ||
		strings.Count(push.stdout, "\n") != 1 || !strings.HasSuffix(push.stdout, "\n") || push.stderr != "" || len(push.writes) != 0 {
		t.Errorf("_stack-text push: code %d, stdout %q, stderr %q, writes %v", push.code, push.stdout, push.stderr, push.writes)
	}
	nudge := runFixture(t, nil, "", "_stack-text", "restack", "c1", "p", "https://x/pull/1", "https://x/pull/11", "dev")
	for _, s := range []string{
		"p's PR https://x/pull/1 has merged, and your PR https://x/pull/11 is stacked on it",
		"`git pull --ff-only origin story/c1`", "`git merge origin/dev`",
	} {
		if !strings.Contains(nudge.stdout, s) {
			t.Errorf("_stack-text restack lacks %q:\n%s", s, nudge.stdout)
		}
	}
	if nudge.code != 0 || strings.HasSuffix(nudge.stdout, "\n\n") || nudge.stderr != "" || len(nudge.writes) != 0 {
		t.Errorf("_stack-text restack: code %d, stdout %q, stderr %q, writes %v", nudge.code, nudge.stdout, nudge.stderr, nudge.writes)
	}
}

// If the entry runs with arguments bash never gives, it must stop in one line with exitUsage rather
// than print a nudge with a name missing: exiting 0 in its place goes red.
func TestStackTextArguments(t *testing.T) {
	use := "swarm: _stack-text takes rule alone, push <base>, or restack <child> <parent> <parent PR URL> <child PR URL> <base>"
	for _, c := range []struct {
		args []string
		line string
	}{
		{nil, use + ", and was given no arguments\n"},
		{[]string{"rule", "x"}, use + ", not 'rule' with 1 more argument(s)\n"},
		{[]string{"push"}, use + ", not 'push' with 0 more argument(s)\n"},
		{[]string{"restack", "c1", "p", "u1", "u2"}, use + ", not 'restack' with 4 more argument(s)\n"},
		{[]string{"bogus"}, use + ", not 'bogus' with 0 more argument(s)\n"},
	} {
		got := runFixture(t, nil, "", append([]string{"_stack-text"}, c.args...)...)
		if got.code != exitUsage || got.stdout != "" || got.stderr != c.line {
			t.Errorf("_stack-text %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", c.args, got.code, got.stdout, got.stderr, exitUsage, c.line)
		}
	}
}
