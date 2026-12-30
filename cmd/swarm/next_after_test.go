package main

// These tests run next and unblock in process on next_arms_test.go's fixture over a board whose lead
// story waits on its own epic (after:). The project has one commit, as a board with no history reads
// every epic as planned.

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// nextAfterSetup is nextArmsSetup's project outside herdr, with no origin and the files of board (each
// under docs/, its body the front matter's lines) in its one commit.
func nextAfterSetup(t *testing.T, board map[string]string) nextArmsFx {
	t.Helper()
	fx := nextArmsSetup(t)
	for name, v := range map[string]string{"PATH": fx.root + "/bin:" + os.Getenv("PATH"), "NEXT_ARMS_ROOT": fx.root,
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", nextEnvHerdr: "", nextEnvPane: "", nextEnvTmp: fx.root,
		"CLAUDE_CONFIG_DIR": fx.root + "/claude", "CLAUDE_CODE_SESSION_ID": ""} {
		t.Setenv(name, v)
	}
	nextArmsRun(t, fx, "git", "remote", "remove", "origin") // so next's reads of origin ask no network
	for path, lines := range board {
		nextAfterItem(t, fx, path, lines)
	}
	nextArmsRun(t, fx, "git", "add", "docs")
	nextAfterCommit(t, fx, "board")
	return fx
}

// nextAfterCommit commits what is staged in fx's project.
func nextAfterCommit(t *testing.T, fx nextArmsFx, subject string) {
	t.Helper()
	nextArmsRun(t, fx, "git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", subject)
}

// nextAfterItem writes the board's item at path under docs/ with lines as its front matter.
func nextAfterItem(t *testing.T, fx nextArmsFx, path, lines string) {
	t.Helper()
	nextArmsWrite(t, fx.proj+"/docs/"+path, "---\n"+lines+"\n---\n\n# item\n")
}

// nextAfterRun is what next prints in fx's project, by line.
func nextAfterRun(t *testing.T, fx nextArmsFx) []string {
	t.Helper()
	var out, errs bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{home: fx.root + "/no-home", project: fx.proj, board: fx.proj + "/docs", boardRel: "docs/", boardInRepo: true,
			agentNameMax: "32", agentKinds: "code docs chore", noAgentStarts: noAgentTestStarts, backlog: "conduct-backlog", backlogSet: true,
			agentsLog: fx.proj + "/.swarm/agents.tsv", eventsLog: fx.proj + "/.swarm/events.tsv", claudeProjects: fx.root + "/claude/projects",
			env:      statusArmsFrameEnv(fx),
			settings: []setting{{key: "merge", value: "human"}, {key: "queue_minutes", value: "30"}}}}
	code := nextCmd(c)
	t.Logf("next: exit %d\nstdout:\n%s\nstderr:\n%s", code, out.String(), errs.String())
	if code != 0 {
		t.Fatalf("next exited %d", code)
	}
	return strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
}

// nextAfterStep is next's step: its first line past the front lines that name a lead story's holds.
func nextAfterStep(t *testing.T, fx nextArmsFx) string {
	t.Helper()
	for _, l := range nextAfterRun(t, fx) {
		if !strings.HasPrefix(l, "lead ") {
			return l
		}
	}
	return ""
}

// TestNextAfterStoryLeavesItsEpicDone: a kind: lead story whose after: names its own epic waits on that
// epic, so it does not hold it open: with alpha's code story done, next plans beta, which depends on
// alpha. Without after:, or with one that names another epic, the same story holds alpha, and next stops
// at the gate. A kind: in the story's state file wins over its own. If next counted the after: story as
// open work, or read its kind from the file alone, beta would wait on a check that itself waits: a row
// goes red.
func TestNextAfterStoryLeavesItsEpicDone(t *testing.T) {
	fx := nextAfterSetup(t, map[string]string{
		"epics/alpha.md": "status: active", "epics/beta.md": "status: active\ndepends_on: [alpha]",
		"stories/built.md": "status: done\nkind: code\nepic: alpha",
	})
	for _, tc := range []struct{ name, check, state, want string }{
		{"an after: lead story", "status: ready\nkind: lead\nepic: alpha\nafter: alpha", "", "plan-epic beta"},
		{"a lead story with no after:", "status: ready\nkind: lead\nepic: alpha", "", "gate"},
		{"an after: that names another epic", "status: ready\nkind: lead\nepic: alpha\nafter: beta", "", "gate"},
		{"kind: lead in the state file alone", "status: ready\nkind: code\nepic: alpha\nafter: alpha", "kind: lead\n", "plan-epic beta"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nextAfterItem(t, fx, "stories/check.md", tc.check)
			if tc.state != "" {
				nextArmsWrite(t, fx.proj+"/.swarm/board-state/stories/check", tc.state)
			}
			if got := nextAfterStep(t, fx); got != tc.want {
				t.Errorf("next's step %q; want %q", got, tc.want)
			}
		})
	}
}

// TestNextAfterOnlyEpicIsPlanned: an epic whose only story ever was an after: one was never planned, so
// next plans it and unblock keeps a story that depends on it blocked; once its code story is done, the
// epic is done and unblock readies that story. If the history's answer were always that it was planned,
// the epic would read as done with nothing built: this goes red.
func TestNextAfterOnlyEpicIsPlanned(t *testing.T) {
	fx := nextAfterSetup(t, map[string]string{
		"epics/gamma.md": "status: active", "stories/gcheck.md": "status: ready\nkind: lead\nepic: gamma\nafter: gamma",
		"stories/waiter.md": "status: blocked\nkind: code\ndepends_on: [gamma]",
	})
	if got := nextAfterStep(t, fx); got != "plan-epic gamma" {
		t.Errorf("next's step %q; want plan-epic gamma", got)
	}
	unblock := func(want string) {
		t.Helper()
		if code, out, errs := unblockTestRun(fx.proj, fx.proj+"/docs", "unblock"); code != 0 || out != want || errs != "" {
			t.Errorf("unblock: exit %d, stdout %q, stderr %q; want 0, %q, nothing", code, out, errs, want)
		}
	}
	unblock("")
	nextAfterItem(t, fx, "stories/gcode.md", "status: done\nkind: code\nepic: gamma")
	unblock("ready: waiter\n")
}

// TestNextAfterHistoryTellsPlannedEpics: an epic that has only its after: story left on the board was
// planned once another story of it left the board, merged (omega, tau) or deleted and not committed (rho,
// phi), so unblock readies its waiter. A lead story whose after: names another epic (omega, rho) is such
// a story, and one that waited on its own epic (tau, phi) is not. If a read of the history counted every
// lead story, or none, a waiter would be readied or kept wrongly: this goes red.
func TestNextAfterHistoryTellsPlannedEpics(t *testing.T) {
	board := map[string]string{}
	for epic, after := range map[string]string{"omega": "elsewhere", "tau": "tau", "rho": "elsewhere", "phi": "phi"} {
		board["epics/"+epic+".md"] = "status: active"
		board["stories/"+epic+"-after.md"] = "status: ready\nkind: lead\nepic: " + epic + "\nafter: " + epic
		board["stories/"+epic+"-gone.md"] = "status: review\nkind: lead\nepic: " + epic + "\nafter: [" + after + "]"
		board["stories/"+epic+"-waiter.md"] = "status: blocked\nkind: code\ndepends_on: [" + epic + "]"
	}
	fx := nextAfterSetup(t, board)
	nextArmsRun(t, fx, "git", "rm", "-q", "docs/stories/omega-gone.md", "docs/stories/tau-gone.md")
	nextAfterCommit(t, fx, "Merge pull request #5 from o/story/omega-gone")
	for _, epic := range []string{"rho", "phi"} {
		if err := os.Remove(fx.proj + "/docs/stories/" + epic + "-gone.md"); err != nil {
			t.Fatal(err)
		}
	}
	code, out, errs := unblockTestRun(fx.proj, fx.proj+"/docs", "unblock")
	if want := "ready: omega-waiter\nready: rho-waiter\n"; code != 0 || out != want || errs != "" {
		t.Errorf("unblock: exit %d, stdout %q, stderr %q; want 0, %q, nothing", code, out, errs, want)
	}
}

// TestNextAfterMergedLeadStoryBuildsItsEpic: sigma's one story, a lead one whose after: names another
// epic, merged and left the board, so sigma is built and next has it conducted to its report. If that
// read left out every lead story, next would plan sigma again: this goes red.
func TestNextAfterMergedLeadStoryBuildsItsEpic(t *testing.T) {
	fx := nextAfterSetup(t, map[string]string{"epics/sigma.md": "status: active",
		"stories/scheck.md": "status: review\nkind: lead\nepic: sigma\nafter: [elsewhere]"})
	nextArmsRun(t, fx, "git", "rm", "-q", "docs/stories/scheck.md")
	nextAfterCommit(t, fx, "Merge pull request #4 from o/story/scheck")
	if got := nextAfterStep(t, fx); got != "conduct sigma" {
		t.Errorf("next's step %q; want conduct sigma", got)
	}
}
