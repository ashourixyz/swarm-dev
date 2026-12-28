package main

import (
	"os"
	"strings"
	"testing"
)

// If a name with no entry, or no name, prints the usage anywhere but stdout, exits other than 2, or
// keeps a die line or a field, this goes red.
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
			r := runFixture(t, handoff(), "", args...)
			if r.code != 2 || r.stdout != string(want) || r.stderr != "" {
				t.Errorf("code %d, stdout %.80q, stderr %.80q; want 2, usage.txt, nothing", r.code, r.stdout, r.stderr)
			}
			if r.die != "" || len(r.fields) != 0 {
				t.Errorf("it kept %q and %q; want no die line and no field", r.die, r.fields)
			}
		})
	}
}
