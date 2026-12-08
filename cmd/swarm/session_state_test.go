package main

import (
	"os"
	"path/filepath"
	"testing"
)

// sessionStateLog writes an agents.tsv with a claude agent a (its newer line's session s2), a codex
// agent c and a claude agent n with no session, and returns its path.
func sessionStateLog(t *testing.T) string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "agents.tsv")
	lines := "2026-12-01\tcode\ta\tclaude\topus\thigh\ts1\n" +
		"2026-12-01\tcode\tc\tcodex\tgpt\thigh\t-\n" +
		"2026-12-01\tcode\tn\tclaude\topus\thigh\t-\n" +
		"2026-12-02\tcode\ta\tclaude\topus\thigh\ts2\n"
	if err := os.WriteFile(log, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	return log
}

// If _session-id stops passing <agents.tsv> or <name> to SessionID, takes the older line, or prints
// the id without its line end, a row goes red. Each run exits 0 and writes no file.
func TestSessionIDPrintsTheID(t *testing.T) {
	log := sessionStateLog(t)
	for _, c := range []struct{ name, log, agent, want string }{
		{"the newer line's session", log, "a", "s2"},
		{"a codex agent", log, "c", ""},
		{"a claude agent with no session", log, "n", ""},
		{"a name no line holds", log, "x", ""},
		{"an agents.tsv that is not there", log + ".none", "a", ""},
	} {
		got := runFixture(t, handoff("", ""), "", "_session-id", c.log, c.agent)
		if got.code != 0 || got.stdout != c.want+"\n" || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: _session-id %s: code %d, stdout %q, stderr %q, writes %v; want 0 and %q",
				c.name, c.agent, got.code, got.stdout, got.stderr, got.writes, c.want+"\n")
		}
	}
}

// If _session-state stops reading the listing from stdin, reads it when <read> is failed, drops the
// ": <waitingFor>" after a waiting state (or adds one to another state), prints a state where no
// session is recorded in place of herdr, or prints without the line end, a row goes red.
func TestSessionStatePrintsTheState(t *testing.T) {
	log := sessionStateLog(t)
	long := "a question whose text runs on well past the sixty characters a state line keeps of it"
	for _, c := range []struct{ name, agent, read, listing, want string }{
		{"busy", "a", "ok", `[{"sessionId":"s2","status":"busy"}]`, "busy"},
		{"idle, the newer line's session", "a", "ok", `[{"sessionId":"s1","status":"busy"},{"sessionId":"s2","status":"idle"}]`, "idle"},
		{"waiting, its waitingFor cut", "a", "ok", `[{"sessionId":"s2","status":"waiting","waitingFor":"` + long + `"}]`,
			"waiting: a question whose text runs on well past the sixty character…"},
		{"waiting with no waitingFor", "a", "ok", `[{"sessionId":"s2","status":"waiting"}]`, "waiting"},
		{"gone", "a", "ok", `[]`, "gone"},
		{"a listing that is no JSON", "a", "ok", `not json`, "unknown"},
		{"an empty listing", "a", "ok", ``, "unknown"},
		{"a failed read, its stdin not read", "a", "failed", `[{"sessionId":"s2","status":"busy"}]`, "unknown"},
		{"a codex agent", "c", "ok", `[{"sessionId":"s2","status":"busy"}]`, "herdr"},
		{"a codex agent, the read failed", "c", "failed", ``, "herdr"},
	} {
		got := runFixture(t, handoff("", ""), c.listing, "_session-state", log, c.agent, c.read)
		if got.code != 0 || got.stdout != c.want+"\n" || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: _session-state %s %s: code %d, stdout %q, stderr %q, writes %v; want 0 and %q",
				c.name, c.agent, c.read, got.code, got.stdout, got.stderr, got.writes, c.want+"\n")
		}
	}
}

// If either entry runs with a wrong number of arguments, or _session-state with a <read> that is
// neither ok nor failed, it must stop in one line with exitUsage rather than guess: dropping a check,
// or printing an answer in its place, goes red.
func TestSessionEntriesRefuseBadArguments(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"_session-id"}, "_session-id takes <agents.tsv> <name>, and was given 0 argument(s)"},
		{[]string{"_session-id", "/l", "a", "x"}, "_session-id takes <agents.tsv> <name>, and was given 3 argument(s)"},
		{[]string{"_session-state", "/l", "a"}, "_session-state takes <agents.tsv> <name> <read>, and was given 2 argument(s)"},
		{[]string{"_session-state", "/l", "a", "ok", "x"}, "_session-state takes <agents.tsv> <name> <read>, and was given 4 argument(s)"},
		{[]string{"_session-state", "/l", "a", ""}, "_session-state: <read> is ok or failed, not ''"},
		{[]string{"_session-state", "/l", "a", "1"}, "_session-state: <read> is ok or failed, not '1'"},
	} {
		got := runFixture(t, handoff("", ""), "[]", c.args...)
		// Written out here, not taken from session_state.go, so a change there goes red.
		if want := "swarm: " + c.want + "\n"; got.code != exitUsage || got.stdout != "" || got.stderr != want {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				c.args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
}
