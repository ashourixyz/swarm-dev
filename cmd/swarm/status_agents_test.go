package main

import (
	"strconv"
	"strings"
	"testing"
)

// _status-agents takes its four arguments and its five lists on stdin. If it went back to taking the
// lists as arguments, the old six-argument call would run and its row goes red; if it took a stdin
// with too few or too many lists as fine, it would draw rows from the wrong lists and the stdin rows
// go red.
func TestStatusAgentsRefusals(t *testing.T) {
	t.Setenv(envOwn, "w:2")
	lists := func(n int) string { return strings.Repeat("{}"+stdinListsSep, n-1) + "{}" }
	for _, args := range [][]string{{}, {"/s", "{}", "{}", "", "/log", "/projects"}} {
		got := runFixture(t, handoff("", ""), lists(5), append([]string{"_status-agents"}, args...)...)
		// Written out here, not taken from status_agents.go, so a change there goes red.
		want := "swarm: _status-agents takes <state> <all> <log> <projects>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != want {
			t.Errorf("_status-agents %q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
	for _, n := range []int{1, 2, 4, 6} {
		got := runFixture(t, handoff("", ""), lists(n), "_status-agents", "/s", "", "/log", "/projects")
		want := "swarm: _status-agents: stdin held " + strconv.Itoa(n) + " list(s), where 5 were wanted\n"
		if got.code != exitStatusAgents || got.stdout != "" || got.stderr != want {
			t.Errorf("_status-agents with %d lists on stdin: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				n, got.code, got.stdout, got.stderr, exitStatusAgents, want)
		}
	}
}
