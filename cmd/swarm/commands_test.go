package main

import (
	"slices"
	"strings"
	"testing"
)

// If _commands leaves out an entry, names a fixture, repeats a name or stops sorting, the doc tests check
// names against a wrong list: this goes red. It runs with no frame, as tests/swarm_commands.sh runs it.
func TestCommandsEntryListsEveryEntryButFixtures(t *testing.T) {
	r := runFixture(t, nil, "", "_commands")
	if r.code != 0 || r.stderr != "" || !strings.HasSuffix(r.stdout, "\n") {
		t.Fatalf("_commands: code %d, stderr %q, stdout %q; want 0, nothing, lines", r.code, r.stderr, r.stdout)
	}
	got := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	fixtures := 0
	for name, e := range entries {
		if e.fixture {
			fixtures++
		}
		if listed := slices.Contains(got, name); listed == e.fixture {
			t.Errorf("_commands lists %s: %v, and its entry is a fixture: %v", name, listed, e.fixture)
		}
	}
	if fixtures == 0 {
		t.Error("the table holds no fixture, so this test does not show that _commands leaves them out")
	}
	if want := len(entries) - fixtures; len(got) != want {
		t.Errorf("_commands printed %d lines, want %d", len(got), want)
	}
	if !slices.IsSorted(got) {
		t.Errorf("_commands is not sorted: %q", got)
	}
}

// If _commands takes an argument it does not read, a caller's typo passes as the full list: this goes red.
func TestCommandsEntryRefusesAnArgument(t *testing.T) {
	r := runFixture(t, nil, "", "_commands", "x")
	const want = "swarm: _commands takes no argument, and was given 1\n"
	if r.code != exitUsage || r.stdout != "" || r.stderr != want {
		t.Errorf("_commands x: code %d, stdout %q, stderr %q; want %d, nothing, %q", r.code, r.stdout, r.stderr, exitUsage, want)
	}
}
