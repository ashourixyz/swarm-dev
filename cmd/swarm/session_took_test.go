package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// tookProject writes an agents.tsv naming agent a with session s1, and s1's log under projects/p
// holding log; it returns the agents.tsv and projects paths, and the log's own path.
func tookProject(t *testing.T, log string) (agents, projects, path string) {
	t.Helper()
	dir := t.TempDir()
	agents, projects = filepath.Join(dir, "agents.tsv"), filepath.Join(dir, "projects")
	path = filepath.Join(projects, "p", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agents, []byte("2026-12-07\tcode\ta\tclaude\topus\thigh\ts1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	return agents, projects, path
}

// If _session-mark stops printing the log's size, prints anything but 0 for an agent with no session
// or a session with no log, or writes a file, a row goes red.
func TestSessionMarkPrintsTheSize(t *testing.T) {
	agents, projects, _ := tookProject(t, "0123456789\n")
	for _, c := range []struct{ name, agent, projects, want string }{
		{"a session with a log", "a", projects, "11\n"},
		{"an agent with no line", "b", projects, "0\n"},
		{"a session with no log", "a", filepath.Join(projects, "none"), "0\n"},
	} {
		got := runFixture(t, handoff("", ""), "", "_session-mark", agents, c.agent, c.projects)
		if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want 0 and %q",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
}

// If _session-took stops taking a busy listing, takes one with logonly set, reads the log from byte
// 0 in place of the mark, takes a prompt with no session on record, or writes or prints anything,
// a row goes red.
func TestSessionTookDecides(t *testing.T) {
	before := `{"type":"user","message":{"content":"From the conductor:"}}` + "\n"
	agents, projects, path := tookProject(t, before)
	mark := strconv.Itoa(len(before))
	busy := `[{"sessionId":"s1","status":"busy"}]`
	idle := `[{"sessionId":"s1","status":"idle"}]`
	for _, c := range []struct {
		name, agent, listing, mark, logonly string
		want                                int
	}{
		{"a busy listing", "a", busy, mark, "", 0},
		{"a busy listing, logonly", "a", busy, mark, "yes", tookNot},
		{"idle, the prompt before the mark", "a", idle, mark, "", tookNot},
		{"idle, the prompt past mark 0", "a", idle, "0", "", 0},
		{"no session on record", "b", busy, "0", "", tookNot},
		{"a mark that is no number", "a", idle, "x", "", tookNot},
		{"a mark below 0", "a", idle, "-1", "", tookNot},
	} {
		got := runFixture(t, handoff("", ""), c.listing, "_session-took", agents, c.agent, projects, c.mark, "From the conductor:", c.logonly)
		if got.code != c.want || got.stdout != "" || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want %d and nothing",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
	if err := os.WriteFile(path, []byte(before+`{"type":"user","message":"x"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := runFixture(t, handoff("", ""), idle, "_session-took", agents, "a", projects, mark, "x", ""); got.code != tookNot {
		t.Errorf("a prompt whose message is no object: code %d, want %d", got.code, tookNot)
	}
}

// If either entry runs with a wrong number of arguments, it must stop in one line with exitUsage
// rather than guess: dropping the check, or printing an answer in its place, goes red.
func TestSessionTookArgumentCount(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"_session-mark", []string{"/a", "n"}, "<agents.tsv> <name> <projects>"},
		{"_session-took", []string{"/a", "n", "/p", "0", "line"}, "<agents.tsv> <name> <projects> <mark> <line> <logonly>"},
	} {
		got := runFixture(t, handoff("", ""), "", append([]string{c.name}, c.args...)...)
		// Written out here, not taken from session_took.go, so a change there goes red.
		want := "swarm: " + c.name + " takes " + c.want + ", and was given " + strconv.Itoa(len(c.args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != want {
			t.Errorf("%s %q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				c.name, c.args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
}
