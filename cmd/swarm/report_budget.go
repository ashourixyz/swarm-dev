package main

import (
	"bytes"
	"os"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// reportBudgetEnv names the tests' skip of the budget read: with it reportBudgetOff, reportBudget
// reads nothing and lets the report run. tests/test_helpers.sh sets it, so no bash test makes the
// rate_limit call. No agent gets it: it has no SWARM_ prefix and is not in internal/agentenv/lists.txt's
// AGENT_ENV, and TestLaunchTextReadBack in internal/agentenv/launch_test.go holds that.
const (
	reportBudgetEnv = "SWARMDEV_REPORT_BUDGET"
	reportBudgetOff = "off"
)

// reportBudget is the budget check that flow, outcomes, dataset, optimise and retro each make once,
// before they read anything: ghrate.Check through host, unless reportBudgetEnv is reportBudgetOff. It
// fails closed. When a budget is under half its limit, or could not be read, it dies with Check's
// line, cmd naming the report, and gives failed and true: the entry exits failed and makes no other
// gh call. Otherwise it writes nothing and gives false.
func reportBudget(c *call, host iface.CodeHost, cmd string, failed int) (int, bool) {
	if os.Getenv(reportBudgetEnv) == reportBudgetOff {
		return 0, false
	}
	var line bytes.Buffer
	if !ghrate.Check(host, &line, cmd) {
		return 0, false
	}
	return c.die(failed, strings.TrimSuffix(line.String(), "\n")), true
}
