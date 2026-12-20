package story

import (
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/stack"
)

// startLoopNotFound is a start that herdr refused for a pane it did not find: it ran nothing.
const startLoopNotFound = "swarm: herdr: pane_not_found"

// startLoopStart is buildFake's log of a start in tab, as buildArgs gives a plain one.
func startLoopStart(tab string) string {
	return "start_agent " + tab + " s /src-wt/s code /proj/.swarm/briefs/s.md s"
}

// startLoopUpTo is the plain steps up to the brief, then steps, for a story whose tab is s.
func startLoopUpTo(steps ...string) []string {
	return append(buildUpTo(false, "story_brief"), steps...)
}

// TestStartLoop holds build_story's start loop to bash's words, events and steps: which failed try is
// made again, and how a try that is not ends the command.
func TestStartLoop(t *testing.T) {
	retried := func(pane ...string) []string {
		return append(append([]string{"start_retryable", "herdr_lists", "agent_field"}, pane...), "event story", "nap")
	}
	notFound := []buildTry{{startLoopNotFound + "\nline two\n", 1}, {startLoopNotFound + "\n", 1}, {startLoopNotFound + "\n", 1}}
	for _, c := range []struct {
		name   string
		f      buildFake
		want   buildWant
		events []string
	}{
		{"its stderr on a start", buildFake{tries: []buildTry{{"a warning\n", 0}}},
			buildWant{stderr: "a warning\n", stdout: "s %1 claude:opus:high\n", calls: startLoopUpTo(startLoopStart("s"))}, nil},
		{"a start on try 2", buildFake{story: "---\nstatus: ready\nepic: e\n---\n", agentPane: "%1", tries: []buildTry{{"said first\n" + startLoopNotFound + "\n", 1}}},
			buildWant{stderr: "said first\nswarm: herdr: pane_not_found; it ran nothing: pane not found (try 1 of 3)\n", stdout: "s %1 claude:opus:high\n",
				calls: startLoopUpTo(append(append([]string{startLoopStart("e")}, retried("pane_close %1")...), startLoopStart("e"))...)},
			[]string{"story herdr: pane_not_found; it ran nothing: pane not found (try 1 of 3)"}},
		{"three failures", buildFake{tabPane: "%9", tries: notFound},
			buildWant{err: "herdr: pane_not_found; it ran nothing: pane not found (try 3 of 3)",
				stderr: "swarm: herdr: pane_not_found line two; it ran nothing: pane not found (try 1 of 3)\n" +
					"swarm: herdr: pane_not_found; it ran nothing: pane not found (try 2 of 3)\n",
				calls: startLoopUpTo(slices.Concat([]string{startLoopStart("s")}, retried("tab_pane s", "pane_close %9"), []string{startLoopStart("s")},
					retried("tab_pane s", "pane_close %9"), []string{startLoopStart("s"), "start_retryable", "herdr_lists", "agent_field", "tab_pane s", "pane_close %9"})...)},
			[]string{"story herdr: pane_not_found line two; it ran nothing: pane not found (try 1 of 3)",
				"story herdr: pane_not_found; it ran nothing: pane not found (try 2 of 3)"}},
		{"an unclear failure", buildFake{tries: []buildTry{{"swarm: s: herdr sent it the brief, but its reply could not be read\n", 1}}},
			buildWant{err: "s: herdr sent it the brief, but its reply could not be read", calls: startLoopUpTo(startLoopStart("s"), "start_retryable")}, nil},
		{"a pane that could not be closed", buildFake{tries: []buildTry{{"swarm: s: herdr: pane_not_found; its pane %3 could not be closed: close it by hand\n", 1}}},
			buildWant{err: "s: herdr: pane_not_found; its pane %3 could not be closed: close it by hand", calls: startLoopUpTo(startLoopStart("s"), "start_retryable")}, nil},
		{"herdr listing nothing", buildFake{unlisted: true, tries: []buildTry{{startLoopNotFound, 1}}},
			buildWant{err: "herdr: pane_not_found (herdr could not list its agents or panes, so its pane may be left open: it is not started again)",
				calls: startLoopUpTo(startLoopStart("s"), "start_retryable", "herdr_lists")}, nil},
		{"its pane not closed", buildFake{agentPane: "%4", closeErr: &Exit{Code: 1}, tries: []buildTry{{startLoopNotFound, 1}}},
			buildWant{err: "herdr: pane_not_found (its pane %4 could not be closed, so it is not started again: close it by hand)",
				calls: startLoopUpTo(startLoopStart("s"), "start_retryable", "herdr_lists", "agent_field", "pane_close %4")}, nil},
		{"no die line", buildFake{tries: []buildTry{{"bash: line 1: oops\n", 2}}},
			buildWant{err: "exit 2", stderr: "bash: line 1: oops\n", calls: startLoopUpTo(startLoopStart("s"))}, nil},
		{"nothing said", buildFake{tries: []buildTry{{"", 1}}}, buildWant{err: "exit 1", calls: startLoopUpTo(startLoopStart("s"))}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := c.f
			err := f.run(t)
			buildCheck(t, &f, err, c.want)
			if !slices.Equal(f.events, c.events) {
				t.Errorf("events:\n got %q\nwant %q", f.events, c.events)
			}
		})
	}
}

// TestStartLoopStacked holds a stacked retry's two events: the failed try's story line, then the
// stacked line the next try's build needs, as the same worktree still sits on its parents.
func TestStartLoopStacked(t *testing.T) {
	f := buildFake{parents: "p1 p2", tries: []buildTry{{startLoopNotFound, 1}},
		stacked: stack.Started{PRs: []string{"https://x/pull/1", "https://x/pull/2"}, Merged: []string{"p1", "p2"}, Branches: []string{"story/p1", "story/p2"}}}
	err := f.run(t)
	buildCheck(t, &f, err, buildWant{stderr: "swarm: herdr: pane_not_found; it ran nothing: pane not found (try 1 of 3)\n",
		calls: slices.Concat(buildUpTo(false, "open_parents"), []string{"stack_start p1 p2", "stack_allow story/p1 story/p2", "story_brief", startLoopStart("s"),
			"start_retryable", "herdr_lists", "agent_field", "tab_pane s", "event story", "event stacked", "nap", startLoopStart("s")})})
	want := []string{"story herdr: pane_not_found; it ran nothing: pane not found (try 1 of 3)", "stacked ok (on p1 p2)"}
	if !slices.Equal(f.events, want) {
		t.Errorf("events:\n got %q\nwant %q", f.events, want)
	}
}
