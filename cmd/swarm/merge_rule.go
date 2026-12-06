package main

import (
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/allowrule"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// mergeRuleUsage starts the line a run with the wrong arguments dies with.
const mergeRuleUsage = "_merge-rule takes stop, allowed or files with the user's Claude Code config dir, or rule alone"

// mergeRuleMayStart is _merge-rule stop's exit when a conductor may start. It is neither 0 (stop),
// 1 (bash's die, when there is no binary to run) nor exitUsage, so bash's merge_rule_stop lets a
// conductor start on this code alone, and a binary that cannot run or fails stops it.
const mergeRuleMayStart = 3

// mergeRuleNotAllowed is _merge-rule allowed's exit when the settings do not let swarm.sh merge run.
const mergeRuleNotAllowed = 1

// The forms, and the setting stop reads.
const (
	mergeRuleStop    = "stop"
	mergeRuleAllowed = "allowed"
	mergeRuleFiles   = "files"
	mergeRuleRule    = "rule"
	mergeSetting     = "merge"
)

func init() {
	// merge_rule_stop, merge_allowed and claude_settings (bin/lib/merge.sh and lifecycle.sh) run it in
	// place of the Python, and init_claude reads the rule from it.
	register("_merge-rule", entry{needsFrame: true, run: func(c *call) int { return mergeRule(c, git.Repo{}) }})
}

// mergeRule is the _merge-rule entry, which bash runs as `binary_run _merge-rule <form> [config dir]`
// with the user's Claude Code config dir (CLAUDE_CONFIG_DIR, or HOME/.claude). The project is the
// frame's, and repo reads its origin.
//
//	stop <dir>     merge_rule_stop: under merge = agent with no allow rule, its line on stdout and exit
//	               0; otherwise nothing and mergeRuleMayStart. It reads no file unless merge = agent.
//	allowed <dir>  merge_allowed: exit 0 when the settings let swarm.sh merge run, else
//	               mergeRuleNotAllowed. It prints nothing.
//	files <dir>    claude_settings: the settings files it reads, one per line, the user's first.
//	rule           the rule to add, allowrule.Rule.
//
// No form prints a byte of a settings file or writes a file. Any other arguments die with exitUsage.
func mergeRule(c *call, repo iface.Repo) int {
	if len(c.args) == 1 && c.args[0] == mergeRuleRule {
		return mergeRulePrint(c, allowrule.Rule)
	}
	if len(c.args) != 2 {
		return c.die(exitUsage, mergeRuleUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	r := allowrule.Reader{Store: c.store, Repo: repo, ConfigDir: c.args[1], Project: c.frame.project}
	switch c.args[0] {
	case mergeRuleStop:
		line, stop := r.Stop(frameSetting(c.frame, mergeSetting))
		if !stop {
			return mergeRuleMayStart
		}
		return mergeRulePrint(c, line)
	case mergeRuleAllowed:
		if !r.Allowed() {
			return mergeRuleNotAllowed
		}
		return 0
	case mergeRuleFiles:
		return mergeRulePrint(c, strings.Join(r.Files(), "\n"))
	}
	return c.die(exitUsage, mergeRuleUsage+", not '"+c.args[0]+"'")
}

// mergeRulePrint prints text and a newline, and exits 0, or dies with exitUsage when stdout cannot
// take it, so bash never reads a cut line as the answer.
func mergeRulePrint(c *call, text string) int {
	if _, err := io.WriteString(c.stdout, text+"\n"); err != nil {
		return c.die(exitUsage, "_merge-rule: cannot print: "+err.Error())
	}
	return 0
}

// frameSetting is the value of setting key as the frame handed it over, or "" when it did not.
func frameSetting(f frame, key string) string {
	for _, s := range f.settings {
		if s.key == key {
			return s.value
		}
	}
	return ""
}
