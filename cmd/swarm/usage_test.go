package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// If a name with no entry, or no name, prints the usage anywhere but stdout, exits other than 2, or
// leaves a die or fields file for main to log, this goes red.
func TestUsageForNoEntry(t *testing.T) {
	want, err := os.ReadFile("usage.txt")
	if err != nil {
		t.Fatal(err)
	}
	// Written out here, so an emptied usage.txt goes red.
	if !strings.HasPrefix(string(want), "# swarm.sh — ") || !strings.Contains(string(want), "\n#   swarm.sh story ") {
		t.Fatalf("usage.txt is not the usage: %.80q", want)
	}
	for name, args := range map[string][]string{
		"no name": nil, "an empty name": {""}, "an unknown name": {"no-such-command", "x"}, "a flag": {"--help"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			r := runFixture(t, handoff(filepath.Join(dir, "die"), filepath.Join(dir, "fields")), "", args...)
			if r.code != 2 || r.stdout != string(want) || r.stderr != "" {
				t.Errorf("code %d, stdout %.80q, stderr %.80q; want 2, usage.txt, nothing", r.code, r.stdout, r.stderr)
			}
			if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
				t.Errorf("it wrote %v (%v); want no die or fields file", left, err)
			}
		})
	}
}
