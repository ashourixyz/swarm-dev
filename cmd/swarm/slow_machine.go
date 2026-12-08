package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/slowmachine"
)

// slowMachineStarts is how many git --version starts _slow-machine times.
const slowMachineStarts = 3

// The bounds of _slow-machine's probes. A git start past its bound counts as the bound: slow.
const (
	slowMachineGitBound    = 10 * time.Second
	slowMachineDockerBound = 20 * time.Second // docker info asks the daemon, which may be starting
)

// slowMachineTimeout is TEST_FILE_TIMEOUT's default in scripts/test.sh, which --timeout replaces.
const slowMachineTimeout = 600

// slowMachineTimeoutFlag is the one flag _slow-machine takes.
const slowMachineTimeoutFlag = "--timeout"

// slowMachineUsage is _slow-machine's usage line.
const slowMachineUsage = "usage: swarm.sh _slow-machine [--timeout <seconds>] [test files...]"

func init() {
	// Nothing runs it yet: the slow-machine-tests story has make test run it before a local run.
	register("_slow-machine", entry{needsFrame: true, run: func(c *call) int { return slowMachine(c, git.Repo{}) }})
}

// slowMachine is the _slow-machine entry: `_slow-machine [--timeout <s>] [files...]` times
// slowMachineStarts git --version starts on the real clock and prints slowmachine.Advice's lines, the
// verdict first. Only on a slow machine does it run docker info, to say whether make test-docker can
// run. --timeout is the TEST_FILE_TIMEOUT the run would have had (slowMachineTimeout by default), a
// whole number of seconds, 1 or more; the files are the test files it would have run. A wrong
// argument, or a git or docker that cannot start, fails with one line.
func slowMachine(c *call, repo iface.Repo) int {
	timeout, files, msg := slowMachineArgs(c.args)
	if msg != "" {
		return c.die(exitUsage, "_slow-machine: "+msg+"\n"+slowMachineUsage)
	}
	times := make([]time.Duration, 0, slowMachineStarts)
	for range slowMachineStarts {
		start := clock.Real()
		if _, err := repo.Probe(iface.ProbeGitVersion, slowMachineGitBound); err != nil {
			return c.die(1, "_slow-machine: git --version did not start: "+err.Error())
		}
		times = append(times, clock.Real().Sub(start))
	}
	m := slowmachine.Machine{Times: times, Timeout: timeout, Files: files}
	if slowmachine.Slow(times) {
		docker, err := repo.Probe(iface.ProbeDockerInfo, slowMachineDockerBound)
		// A docker that is not on PATH cannot run make test-docker: that is an answer, not a failure.
		m.Docker = docker && err == nil
	}
	_, _ = fmt.Fprintln(c.stdout, strings.Join(slowmachine.Advice(m), "\n"))
	return 0
}

// slowMachineArgs reads _slow-machine's arguments: the timeout, the files, and what is wrong with
// them, "" when nothing is. --timeout, when given, comes first; any other argument starting with -
// is refused, so a mistyped flag never reads as a test file.
func slowMachineArgs(args []string) (int, []string, string) {
	timeout := slowMachineTimeout
	if len(args) > 0 && args[0] == slowMachineTimeoutFlag {
		if len(args) == 1 {
			return 0, nil, slowMachineTimeoutFlag + " takes a number of seconds"
		}
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 1 {
			return 0, nil, slowMachineTimeoutFlag + " takes a whole number of seconds, 1 or more, not '" + args[1] + "'"
		}
		timeout, args = n, args[2:]
	}
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			return 0, nil, "no such flag '" + a + "'"
		}
	}
	return timeout, args, ""
}
