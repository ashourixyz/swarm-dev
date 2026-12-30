package main

// The case the bash test of outcomes held of an old verify build. internal/framefields checks the text of
// the frame's builder roles; this checks that outcomes and flow read their builds by it.

import (
	"os"
	"strings"
	"testing"
)

// No policy knows the verify role now, but agents.tsv keeps the verify builds made before it went. If
// outcomes or flow stops counting them as builds, counts a conductor's row, or logs a line in events.tsv,
// this goes red.
func TestMovedOutcomesRoles(t *testing.T) {
	root := movedReportsRoot(t)
	p := root + "/repo"
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", "#!/bin/sh\nexit 1\n")
	tellWrite(t, p+"/.swarm/agents.tsv", "2026-10-13\tverify\told-check\tclaude\thaiku\tmedium\t-\n2026-10-13\tconduct\tconduct-e\tclaude\topus\thigh\t-\n")
	movedReportsGit(t, p, "init", "-q")

	code, out := movedReportsRun(t, p, movedReportsEnv(t, root), "outcomes")
	if code != 0 {
		t.Fatalf("outcomes: exit %d\n%s", code, out)
	}
	var builds []string
	for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if f := strings.Split(l, "\t"); len(f) > 4 {
			builds = append(builds, f[1]+" "+f[4])
		}
	}
	movedReportsIs(t, "outcomes", strings.Join(builds, "\n"), "slug role\nold-check verify")

	code, out = movedReportsRun(t, p, movedReportsEnv(t, root, "SWARM_FLOW_SECTIONS=throughput"), "flow")
	if code != 0 {
		t.Fatalf("flow: exit %d\n%s", code, out)
	}
	var all []string
	for _, l := range strings.Split(movedReportsFlowSection(out, "throughput"), "\n") {
		if f := strings.Split(l, "\t"); f[0] == "all" {
			all = append(all, strings.Join(f[:min(2, len(f))], " "))
		}
	}
	movedReportsIs(t, "flow", strings.Join(all, "\n"), "all 1")
	if b, err := os.ReadFile(p + "/.swarm/events.tsv"); !os.IsNotExist(err) {
		t.Errorf("events.tsv after two reads: %q, %v; want no file", b, err)
	}
}
