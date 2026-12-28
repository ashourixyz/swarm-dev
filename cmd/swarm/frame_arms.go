package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// frameArmTrusted is what _trusted prints for a folder Claude Code trusts.
const frameArmTrusted = "trusted"

func init() {
	// The last arms bin/swarm.sh's dispatch had in bash. Conductors run _target, as their brief says, and
	// scripts/select-tests.sh runs _board-rel. Only tests run the other four. Each takes the arguments its
	// arm took and ignores any more.
	register("_name", entry{needsFrame: true, run: frameArmName})
	register("_board-rel", entry{needsFrame: true, run: frameArmBoardRel})
	register("_target", entry{needsFrame: true, run: func(c *call) int { return frameArmTarget(c, herdr.Runner{}) }})
	register("_mtime", entry{needsFrame: true, run: frameArmMtime})
	register("_trusted", entry{needsFrame: true, run: func(c *call) int { return frameArmTrust(c, git.Repo{}) }})
	register("_pane", entry{needsFrame: true, run: func(c *call) int { return frameArmPane(c, herdr.Runner{}, git.Repo{}) }})
}

// frameArmArg is argument n, counted from 1, and true. With none, or an empty one, it says so as bash's
// ${n:?word} did, less the script's path and line number, and gives false: the entry then exits 1.
func frameArmArg(c *call, n int, word string) (string, bool) {
	if len(c.args) < n || c.args[n-1] == "" {
		c.die(1, strconv.Itoa(n)+": "+word)
		return "", false
	}
	return c.args[n-1], true
}

// frameArmCut is the agent name for name, cut at the frame's AGENT_NAME_MAX, or an exit code over 0 when
// that is no whole number.
func frameArmCut(c *call, name string) (string, int) {
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil {
		return "", c.die(exitUsage, "the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	return agentnames.Cut(name, limit), 0
}

// frameArmName is `_name <slug>`: the agent name for a slug.
func frameArmName(c *call) int {
	slug, ok := frameArmArg(c, 1, "slug")
	if !ok {
		return 1
	}
	name, code := frameArmCut(c, slug)
	if code != 0 {
		return code
	}
	return agentnamesPrint(c, []string{name})
}

// frameArmBoardRel is `_board-rel`: the board's path from the project root, or nothing for a board at the root.
func frameArmBoardRel(c *call) int {
	if c.frame.boardRel == "" {
		return 0
	}
	return agentnamesPrint(c, []string{c.frame.boardRel})
}

// frameArmTarget is `_target <name>`: this project's pane for an agent name, to address herdr by, or exit 1
// with own_target's line. With no name it says both that and own_target's line for an empty name, as bash
// did: its ${1:?name} ended only the $( ) it ran in.
func frameArmTarget(c *call, h herdr.Runner) int {
	target := ""
	if name, ok := frameArmArg(c, 1, "name"); ok {
		cut, code := frameArmCut(c, name)
		if code != 0 {
			return code
		}
		target = cut
	}
	pane, err := sendGoalTarget(c, h, target)
	if err != nil {
		return c.die(1, err.Error())
	}
	return agentnamesPrint(c, []string{pane})
}

// frameArmMtime is `_mtime <name>`: _session-mtime over the frame's agents.tsv and session logs.
func frameArmMtime(c *call) int {
	name, ok := frameArmArg(c, 1, "name")
	if !ok {
		return 1
	}
	c.args = []string{c.frame.agentsLog, name, c.frame.claudeProjects}
	return sessionMtime(c)
}

// frameArmTrust is `_trusted <cwd>`: frameArmTrusted when Claude Code trusts the folder, else
// _require-trusted's refusal, over the frame's .claude.json.
func frameArmTrust(c *call, repo iface.Repo) int {
	cwd, ok := frameArmArg(c, 1, "cwd")
	if !ok {
		return 1
	}
	config, err := c.frame.claudeJSON()
	if err != nil {
		return c.die(exitUsage, err.Error())
	}
	c.args = []string{cwd, config}
	if code := requireTrusted(c, repo); code != 0 {
		return code
	}
	return agentnamesPrint(c, []string{frameArmTrusted})
}

// frameArmPane is `_pane <tab> <cwd> [name]`: _next-pane over the frame, inside a herdr pane alone, which
// it checks before its arguments. It opens a pane with no agent in it.
func frameArmPane(c *call, h herdr.Runner, repo iface.Repo) int {
	if c.frame.env[waitHerdrEnv] != "1" {
		return c.die(1, tellNoHerdr)
	}
	tab, ok := frameArmArg(c, 1, "tab")
	if !ok {
		return 1
	}
	cwd, ok := frameArmArg(c, 2, "cwd")
	if !ok {
		return 1
	}
	args := []string{c.frame.project}
	for _, field := range []func() (string, error){c.frame.stateDir, c.frame.leadDir} {
		v, err := field()
		if err != nil {
			return c.die(exitUsage, err.Error())
		}
		args = append(args, v)
	}
	perTab, err := c.frame.panesPerTab()
	if err != nil {
		return c.die(exitUsage, err.Error())
	}
	name := ""
	if len(c.args) > 2 {
		name = c.args[2]
	}
	c.args = append(args, swarmsSep, perTab, "", tab, cwd, name) // "": no caller names the workspace
	return nextPaneRun(c, h, repo)
}
