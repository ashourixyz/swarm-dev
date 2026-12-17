package main

import (
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/startcheck"
)

// startcheckPaneVar names the pane the caller runs in, as herdr sets it; require_claude read it.
const startcheckPaneVar = "HERDR_PANE_ID"

func init() {
	// bash's require_claude and require_herdr_version (bin/lib/agents.sh) run them, and keep
	// CLAUDE_CHECKED and HERDR_CHECKED themselves, so a run checks once. Each herdr call keeps the
	// signals it had before the port. _require-herdr-version runs signalsJobQuit first, so its herdr
	// --version, started from a background job (review_agent's start, say), holds SIGINT and SIGQUIT
	// ignored, as bash's require_herdr_version left it. _require-claude does not: its one herdr call,
	// the agent list, was _session-for-pane's, which runs no signalsJobQuit either.
	register("_require-claude", entry{run: func(c *call) int {
		return startcheckClaude(c, herdr.Runner{}, os.Getenv(startcheckPaneVar))
	}})
	register("_require-herdr-version", entry{run: func(c *call) int {
		signalsJobQuit()
		return startcheckHerdr(c, herdr.Runner{})
	}})
}

// startcheckClaude is the _require-claude entry, which require_claude runs as
// `binary_run _require-claude [min]`. It runs startcheck.RequireClaude for min (startcheck.MinClaude
// when none is given) and pane, HERDR_PANE_ID. It exits 0, printing nothing, when the check passes,
// and otherwise dies with 1 and the check's line, as bash's require_claude died. With more than one
// argument it exits exitUsage with one line and runs nothing.
func startcheckClaude(c *call, r startcheck.Runner, pane string) int {
	if len(c.args) > 1 {
		return c.die(exitUsage, "_require-claude takes [min], and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	min := ""
	if len(c.args) == 1 {
		min = c.args[0]
	}
	if err := startcheck.RequireClaude(r, min, pane); err != nil {
		return c.die(1, err.Error())
	}
	return 0
}

// startcheckHerdr is the _require-herdr-version entry, which require_herdr_version runs as
// `binary_run _require-herdr-version`. It exits 0, printing nothing, when startcheck.RequireHerdrVersion
// passes, and otherwise dies with 1 and its line. With any argument it exits exitUsage and runs nothing.
func startcheckHerdr(c *call, r startcheck.Runner) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_require-herdr-version takes no arguments, and was given "+strconv.Itoa(len(c.args)))
	}
	if err := startcheck.RequireHerdrVersion(r); err != nil {
		return c.die(1, err.Error())
	}
	return 0
}
