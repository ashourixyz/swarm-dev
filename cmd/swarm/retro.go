package main

import (
	"fmt"
	"io"
	"os"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/retro"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

// retroCmdFailed is retro's exit code for a stop before any section ran, as bash's die, and for
// markers it cannot list.
const retroCmdFailed = 1

// retroCmdTempEnv names the temp folder, and retroCmdTempDefault is the one taken when it is empty or
// unset, as mktemp's "${TMPDIR:-/tmp}" did.
const (
	retroCmdTempEnv     = "TMPDIR"
	retroCmdTempDefault = "/tmp"
)

func init() {
	register("retro", entry{needsFrame: true, run: retroCmd})
}

// retroCmd is swarm.sh retro [--since <tag>] [--memory <dir>]: retro.Run over the frame's project,
// board, plugin root and logs, with git from PATH, its temp file under TMPDIR, made by the store at
// mode 0600, and its sections run in this process by retroCmdSections. A stop before the sections
// dies with its line and exits retroCmdFailed; otherwise it exits with the sections' code. Once the
// flags parse, it reads GitHub's budget (reportBudget) before anything else: a budget under half, or
// one it cannot read, is such a stop. A bad flag stops in retro.Run, with no budget read.
func retroCmd(c *call) int {
	if _, err := retro.ParseFlags(c.args); err == nil {
		if code, refused := reportBudget(c, gh.Host{}, "retro", retroCmdFailed); refused {
			return code
		}
	}
	tmp := os.Getenv(retroCmdTempEnv)
	if tmp == "" {
		tmp = retroCmdTempDefault
	}
	stamps, ok := c.store.(iface.StampStore)
	if !ok {
		return c.die(retroCmdFailed, retro.ErrNoTemp.Error())
	}
	f := c.frame
	code, err := retro.Run(retro.Input{Args: c.args, Project: f.project, Board: f.board, Home: f.home,
		ClaudeProjects: f.claudeProjects, Events: f.eventsLog, Findings: f.findingsLog, TempDir: tmp,
		Store: stamps, Repo: git.Repo{}, Stdout: c.stdout, Stderr: c.stderr,
		Sections: func(ctx []string, stdout io.Writer) int { return retroCmdSections(c, ctx, stdout) }})
	if err != nil {
		return c.die(retroCmdFailed, err.Error())
	}
	return code
}

// retroCmdSections runs retro's Go sections over ctx, the 8 context arguments, as the _retro-sections
// entry does: one for each marker under the plugin root's bin/sections/retro/, in name order, through
// sections.Run, writing to stdout, with gh from PATH and this call's store, stderr and git. A section
// reads the reviewer list by sections.EnvFindingReviewers through its Getenv, which answers it from
// the frame, as bash set it for _retro-sections; every other name comes from this process's
// environment. Markers it cannot list print _retro-sections' line and keep no die line, as the entry did
// when bash ran it in a subshell, and exit retroCmdFailed.
func retroCmdSections(c *call, ctx []string, stdout io.Writer) int {
	names, err := sections.Markers(c.store, c.frame.home, sections.RetroRunner)
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: _retro-sections: cannot list retro's markers: "+err.Error())
		return retroCmdFailed
	}
	getenv := func(name string) string {
		if name == sections.EnvFindingReviewers {
			return c.frame.findingReviewers
		}
		return os.Getenv(name)
	}
	return sections.Run(sections.RetroRunner, names, sections.Input{Args: ctx, Getenv: getenv,
		Stdout: stdout, Stderr: c.stderr, Host: gh.Host{}, Store: c.store, Repo: git.Repo{}})
}
