package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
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

// If sessionTookMark gives other than the log's size, or other than 0 for an agent with no session
// or a session with no log, a row goes red.
func TestSessionTookMark(t *testing.T) {
	agents, projects, _ := tookProject(t, "0123456789\n")
	for _, c := range []struct {
		name, agent, projects string
		want                  int64
	}{
		{"a session with a log", "a", projects, 11},
		{"an agent with no line", "b", projects, 0},
		{"a session with no log", "a", filepath.Join(projects, "none"), 0},
	} {
		if got, err := sessionTookMark(&call{store: store.Files{}}, agents, c.agent, c.projects); err != nil || got != c.want {
			t.Errorf("%s: %d, %v; want %d", c.name, got, err, c.want)
		}
	}
}

// If sessionTookFor stops taking a busy listing, takes one with none to read (logonly), reads the log from byte
// 0 in place of the mark, takes a prompt with no session on record, or takes a
// listing that failed, a row goes red.
func TestSessionTookDecides(t *testing.T) {
	before := `{"type":"user","message":{"content":"From the conductor:"}}` + "\n"
	agents, projects, path := tookProject(t, before)
	mark := strconv.Itoa(len(before))
	busy := `[{"sessionId":"s1","status":"busy"}]`
	idle := `[{"sessionId":"s1","status":"idle"}]`
	took := func(agent, listing, mark, line string) bool {
		read := func() ([]byte, error) { return []byte(listing), nil }
		switch listing {
		case "":
			read = nil
		case "fails":
			read = func() ([]byte, error) { return nil, errors.New("no listing") }
		}
		return sessionTookFor(&call{store: store.Files{}}, sessionTookAsk{agents: agents, name: agent, projects: projects, mark: mark, line: line}, read)
	}
	for _, c := range []struct {
		name, agent, listing, mark string
		want                       bool
	}{
		{"a busy listing", "a", busy, mark, true},
		{"a busy listing, logonly", "a", "", mark, false},
		{"idle, the prompt before the mark", "a", idle, mark, false},
		{"idle, the prompt past mark 0", "a", idle, "0", true},
		{"no session on record", "b", busy, "0", false},
		{"a mark that is no number", "a", idle, "x", false},
		{"a mark below 0", "a", idle, "-1", false},
		{"a listing that failed, the prompt past mark 0", "a", "fails", "0", false},
	} {
		if got := took(c.agent, c.listing, c.mark, "From the conductor:"); got != c.want {
			t.Errorf("%s: %v; want %v", c.name, got, c.want)
		}
	}
	if err := os.WriteFile(path, []byte(before+`{"type":"user","message":"x"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if took("a", idle, mark, "x") {
		t.Error("a prompt whose message is no object was taken")
	}
}
