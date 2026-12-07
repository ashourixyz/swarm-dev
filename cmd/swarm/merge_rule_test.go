package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ruleToken stands for a token a settings file holds under env, which no form may print.
const ruleToken = "ghp_mergeRuleTestToken0123456789"

// ruleProject is a git project whose origin is acme/widgets over ssh, and a config dir beside it whose
// settings.json holds ruleToken under env and allow as given. It returns the two folders.
func ruleProject(t *testing.T, allow string) (proj, cc string) {
	t.Helper()
	root := t.TempDir()
	proj, cc = filepath.Join(root, "p"), filepath.Join(root, "cc")
	for _, d := range []string{proj, cc} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@github.com:acme/widgets.git"}} {
		if got, err := (git.Repo{}).Run(iface.GitCall{Dir: proj, Bound: time.Minute, Args: args}); err != nil || got.Code != 0 {
			t.Fatalf("git %q: %v, %+v", args, err, got)
		}
	}
	settings := `{"env": {"GITHUB_TOKEN": "` + ruleToken + `"}, "permissions": {"allow": [` + allow + `]}}`
	if err := os.WriteFile(filepath.Join(cc, "settings.json"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	return proj, cc
}

// ruleFrame is a frame as bin/swarm.sh hands it over for proj, with the merge setting given.
func ruleFrame(proj, merge string) []string {
	return []string{
		"SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=" + proj, "SWARMDEV_BOARD=" + proj + "/docs",
		"SWARMDEV_CFG_merge=" + merge, "SWARMDEV_SRC_merge=config",
	}
}

// If a form's exit code, output or argument changes, if stop stops under merge = human or reads the
// origin from anywhere but the project's git, or if any form prints the settings file's token or
// writes a file, a row goes red. Each row's code is the one bash reads: stop's 0 with its line, or
// mergeRuleMayStart with nothing; allowed's 0 or 1.
func TestMergeRuleForms(t *testing.T) {
	none, noneCC := ruleProject(t, `"Bash(git status)"`)
	scoped, scopedCC := ruleProject(t, `"Bash(swarm.sh merge --* https://github.com/acme/widgets/pull/*)", "Bash(swarm.sh merge https://github.com/acme/widgets/pull/*)"`)
	line := "no conductor started: merge = agent and no allow rule for swarm.sh merge in " + noneCC +
		"/settings.json, .claude/settings.json, .claude/settings.local.json; add \"Bash(swarm.sh merge *)\" to permissions.allow in one of them (swarm.sh init checks it)\n"
	files := noneCC + "/settings.json\n" + none + "/.claude/settings.json\n" + none + "/.claude/settings.local.json\n"
	for _, c := range []struct {
		name, proj, merge string
		args              []string
		code              int
		stdout            string
	}{
		{"stop, merge = agent, no rule", none, "agent", []string{"stop", noneCC}, 0, line},
		{"stop, merge = human, no rule", none, "human", []string{"stop", noneCC}, 3, ""},
		{"stop, merge = agent, a rule scoped to the origin", scoped, "agent", []string{"stop", scopedCC}, 3, ""},
		{"allowed, no rule", none, "agent", []string{"allowed", noneCC}, 1, ""},
		{"allowed, a rule scoped to the origin", scoped, "human", []string{"allowed", scopedCC}, 0, ""},
		{"files", none, "agent", []string{"files", noneCC}, 0, files},
		{"rule", none, "agent", []string{"rule"}, 0, "Bash(swarm.sh merge *)\n"},
	} {
		got := runFixture(t, ruleFrame(c.proj, c.merge), "", append([]string{"_merge-rule"}, c.args...)...)
		if got.code != c.code || got.stdout != c.stdout || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want %d, %q and nothing else",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.code, c.stdout)
		}
		if strings.Contains(got.stdout+got.stderr, ruleToken) {
			t.Errorf("%s: printed the settings file's token", c.name)
		}
	}
}

// If the entry runs with arguments bash never gives (a missing config dir, a form it has no arm for,
// an extra word), it must stop in one line with exitUsage rather than guess: exiting 0, 1 or
// mergeRuleMayStart in its place goes red, and so would stop's 3, which lets a conductor start.
func TestMergeRuleArguments(t *testing.T) {
	for _, args := range [][]string{{}, {"stop"}, {"allowed"}, {"rule", "/cc"}, {"stop", "/cc", "x"}, {"bogus", "/cc"}} {
		got := runFixture(t, ruleFrame(t.TempDir(), "agent"), "", append([]string{"_merge-rule"}, args...)...)
		// Written out here, not taken from merge_rule.go, so a change there goes red.
		line := "swarm: _merge-rule takes stop, allowed or files with the user's Claude Code config dir, or rule alone, and was given " +
			strconv.Itoa(len(args)) + " argument(s)\n"
		if len(args) == 2 {
			line = "swarm: _merge-rule takes stop, allowed or files with the user's Claude Code config dir, or rule alone, not '" + args[0] + "'\n"
		}
		if got.code != exitUsage || got.stdout != "" || got.stderr != line {
			t.Errorf("_merge-rule %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, got.code, got.stdout, got.stderr, exitUsage, line)
		}
	}
}
