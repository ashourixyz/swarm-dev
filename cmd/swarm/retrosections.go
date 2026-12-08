package main

import (
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

func init() {
	// Bash's retro_report is to run it in place of bin/lib/retro_report.py, through binary_run, once
	// every retro section is Go. Until then nothing runs it.
	register("_retro-sections", entry{needsFrame: true, run: retroSections})
}

// retroSections is the _retro-sections entry: `_retro-sections <tag> <day> <project> <board> <events>
// <findings> <memory> <findings_open>` runs retro's Go sections, one for each marker under the plugin
// root's bin/sections/retro/, in name order, through sections.Run. Each gets the eight context
// arguments, the environment the entry was given, this call's streams, gh from PATH, this call's
// store and git from PATH. It exits 1 when a section failed, else 0. A wrong number of arguments, a
// frame with no plugin root, or markers it cannot list fail with one line.
func retroSections(c *call) int {
	if len(c.args) != len(sections.RetroKeys) {
		return c.die(exitUsage, "_retro-sections takes <"+strings.Join(sections.RetroKeys, "> <")+">, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	if c.frame.home == "" {
		return c.die(exitUsage, "_retro-sections: the frame names no plugin root (SWARMDEV_HOME), so there are no markers to read")
	}
	names, err := sections.Markers(c.store, c.frame.home, sections.RetroRunner)
	if err != nil {
		return c.die(1, "_retro-sections: cannot list retro's markers: "+err.Error())
	}
	return sections.Run(sections.RetroRunner, names, sections.Input{Args: c.args, Getenv: os.Getenv,
		Stdout: c.stdout, Stderr: c.stderr, Host: gh.Host{}, Store: c.store, Repo: git.Repo{}})
}
