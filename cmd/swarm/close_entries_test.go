package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// closeEntriesNames are the entries close_entries.go registers.
var closeEntriesNames = []string{"close", "_close-agent", "_close-cause", "_clear-build", "_shut-agent", "_close-pane",
	"_pane-closed", "_agent-fields", "_archive", "_has-records", "_label-record"}

// Each entry given too many arguments says its own name and changes nothing. An entry registered over
// another's run function names that one, and goes red; so does one that stops checking its arguments.
func TestCloseEntriesCheckTheirArguments(t *testing.T) {
	for _, name := range closeEntriesNames {
		if name == closeCommand {
			continue // its usage is TestCloseFlagsGoLastInOrder's
		}
		f := closePanesTestSetup(t, "", nil)
		c := f.call("a", "b", "c", "d", "e")
		if code := entries[name].run(c); code != exitUsage || !strings.HasPrefix(f.errs.String(), "swarm: "+name+" takes ") || f.calls(t) != "" {
			t.Errorf("%s with five arguments: code %d, stderr %q, calls %q; want %d, its own line and no call", name, code, f.errs.String(), f.calls(t), exitUsage)
		}
	}
}

// close and _close-agent run through the table close the agent's pane in herdr and log it: with an
// opener that closes nothing, or builds that are nil, either goes red. --all reaches the panes, so the
// tab goes with the working agent in it, which a plain close keeps.
func TestCloseEntriesCloseAPane(t *testing.T) {
	herdr := strings.Join([]string{closePanesTestTabs, closePanesTestPanes, closePanesTestOther, closePanesTestClose1, `"tab close w:t1") ;;`}, "\n")
	for _, tc := range []struct {
		entry string
		args  []string
		call  string
	}{
		{closeCommand, []string{"x"}, "herdr pane close w:p1\n"},
		{closeCommand, []string{"x", "--all"}, "herdr tab close w:t1\n"},
		{closeAgentName, []string{"x"}, "herdr pane close w:p1\n"},
	} {
		f := closePanesTestSetup(t, herdr, map[string]string{"x": "w:p1 x\n"})
		c := f.call(tc.args...)
		maps.Copy(c.frame.env, map[string]string{agentHerdrEnv: "1", frameEnvStepUpPartway: "4", frameEnvStepUpBusy: "5"})
		code := entries[tc.entry].run(c)
		log, err := os.ReadFile(filepath.Join(f.project, ".swarm", "events.tsv"))
		closes := slices.DeleteFunc(strings.SplitAfter(f.calls(t), "\n"), func(l string) bool { return !strings.Contains(l, " close ") })
		if code != 0 || strings.Join(closes, "") != tc.call || strings.Count(string(log), "\tpane-closed\tx\t") != 1 {
			t.Errorf("%s %q: code %d, stderr %q, closes %q, events %q (%v); want 0, %q and one pane-closed line",
				tc.entry, tc.args, code, f.errs.String(), closes, log, err, tc.call)
		}
	}
}
