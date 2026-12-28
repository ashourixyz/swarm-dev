package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/brief"
)

// _findings-goal takes its four arguments and says which is missing or empty, as its bash arm did, with no
// goal file written. An argument it stops checking turns its row red.
func TestFindingsGoalArgs(t *testing.T) {
	w := newFrameArmWorld(t)
	file := filepath.Join(w.root, "goal.md")
	for want, args := range map[string][]string{
		"swarm: 1: slug\n":      nil,
		"swarm: 2: since\n":     {"s1", ""},
		"swarm: 3: goal file\n": {"s1", "0"},
		"swarm: 4: from\n":      {"s1", "0", file},
	} {
		c, out, errs := w.call("", nil, args...)
		if code := findingsGoal(c); code != 1 || out.Len() != 0 || errs.String() != want {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want 1 and %q", args, code, out, errs, want)
		}
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("a refused run left the goal file: %v", err)
	}
}

// The goal file holds what a builder replies, which the entry takes from the brief's own rule and not from
// an argument more. If it read a fifth argument again, or dropped the sentence, this goes red.
func TestFindingsGoalReply(t *testing.T) {
	w := newFrameArmWorld(t)
	file := filepath.Join(w.root, "goal.md")
	c, _, _ := w.call("", nil, "gone", "0", file, "review", "a reply of the caller's")
	findingsGoal(c) // no agent holds the name, so nothing is sent
	b, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(b), brief.ReplySentence()) || strings.Contains(string(b), "a reply of the caller's") {
		t.Errorf("the goal file: %q, %v; want the brief's reply sentence and not the fifth argument", b, err)
	}
}
