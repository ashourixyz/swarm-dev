package startretry

import "testing"

// TestRetryable holds bash start_retryable's recorded answers (bin/lib/build.sh before the port): each
// of herdr's texts, a warning on one line and a failure on another, and an unclear start with each
// state and with none. The two-line rows where the first line names agent_not_found and a later one
// pane_not_found hold the line-by-line read: over the whole text, the pane check would win.
func TestRetryable(t *testing.T) {
	cases := []struct {
		err, state, class string
		ok                bool
	}{
		{"pane_not_found", "", "pane not found", true},
		{"herdr: error: pane_not_found", "working", "pane not found", true},
		{"pane w:9 not found", "", "pane not found", true},
		{"herdr: pane w:9 not found", "", "pane not found", true},
		{"(pane 1-2 not found)", "", "pane not found", true},
		{"xpane w:9 not found", "", "", false},
		{"_pane w:9 not found", "", "", false},
		{"pane  w:9 not found", "", "", false},
		{"pane w:9\tnot found", "", "", false},
		{"pane w:9 was not found", "", "", false},
		{"a: the pane's shell did not take the agent's environment; see herdr agent read a", "", "the pane's shell did not take the agent's environment", true},
		{"a: herdr did not send it the brief (agent_not_found); see herdr agent read a", "", "agent_not_found with nothing sent", true},
		{"warning: slow pane read\nherdr: agent_not_found", "", "agent_not_found with nothing sent", true},
		{"herdr: agent_not_found\nherdr: pane_not_found", "", "agent_not_found with nothing sent", true},
		{"a: agent_not_found\nherdr: pane w:9 not found", "", "agent_not_found with nothing sent", true},
		{"warning: the pane's shell\ndid not take the agent's environment", "", "", false},
		{"warning: agent_not\n_found", "", "", false},
		{"u1: its pane could not be read", "", "", false},
		{"", "", "", false},
		{"", "none", "", false},
		{"a: herdr sent it the brief once, and its reply to the other try could not be read, then could not send it again (pane_not_found)", "", "", false},
		{"a: herdr sent it the brief once, and its reply to the other try could not be read, then could not send it again (pane_not_found)", "working", "", false},
		{"a: herdr sent it the brief once, and its reply to the other try could not be read, then could not send it again (pane_not_found)", "none", "an unclear start with no agent running (none)", true},
		{"a: it may or may not have the brief", "", "", false},
		{"a: it may or may not have the brief", "none", "an unclear start with no agent running (none)", true},
		{"a: it may or may not have the brief", "gone", "an unclear start with no agent running (gone)", true},
		{"a: it may or may not have the brief", "herdr:", "an unclear start with no agent running (herdr:)", true},
		{"a: it may or may not have the brief", "idle", "", false},
		{"a: it may or may not have the brief", "herdr: pane_not_found", "", false},
		{"u1: herdr's reply to the brief could not be read once, then could not send it again (agent_not_found)", "", "", false},
	}
	for _, c := range cases {
		class, ok := Retryable(c.err, c.state)
		if class != c.class || ok != c.ok {
			t.Errorf("Retryable(%q, %q) = %q, %v; want %q, %v", c.err, c.state, class, ok, c.class, c.ok)
		}
	}
}
