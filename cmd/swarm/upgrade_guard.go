package main

import (
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// upgradeGuardName is the guard's entry, which upgradeGuardStart starts through bin/swarm.sh. Its word
// is read-only (bin/readonly/_upgrade-guard), so main logs no event for it, and in EXEC_PORTED, so
// swarm.sh execs the binary in its own process, whose parent is the worker that started it.
const upgradeGuardName = "_upgrade-guard"

// upgradeGuardRead is how often, in seconds and scaled as clock.Nap scales them, the guard reads its
// parent, as upgrade_guard's perl slept 1 between reads.
const upgradeGuardRead = 1

func init() {
	register(upgradeGuardName, entry{run: upgradeGuard})
}

// upgradeGuard is the _upgrade-guard <worker-pid> entry, upgrade_guard's port (bin/lib/lifecycle.sh):
// it reads its parent every upgradeGuardRead, and once that is no longer <worker-pid>, as when a KILL
// ended the worker, which runs no stop, it KILLs the process group it leads, itself and every call of
// the rounds that joined it (signals.go's signalsJoinGroupAttr). A goroutine of the worker could not
// stand in for it: the KILL that ends the worker ends that too. A guard that leads no group finds none
// with its pid as id, and kills nothing. A TERM ends it with 0 (signalsTermExit), killing nothing, as
// upgrade's stop ends it. Not one argument, or one that is no pid, exits exitUsage with one line.
func upgradeGuard(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, upgradeGuardName+" takes <worker-pid>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	worker, err := strconv.Atoi(c.args[0])
	if err != nil || worker <= 0 {
		return c.die(exitUsage, upgradeGuardName+": the worker's pid is no pid: "+c.args[0])
	}
	signalsTermExit(os.Exit)
	for os.Getppid() == worker {
		if clock.Nap(upgradeGuardRead) != nil {
			// A scale clock cannot read: the guard still reads once a second, never in a busy loop.
			clock.Sleep(upgradeGuardRead * time.Second)
		}
	}
	_ = signalsKillGroup(os.Getpid())
	return 0
}

// upgradeGuardStart starts upgrade's guard, `bash <home>/bin/swarm.sh _upgrade-guard <this pid>`,
// detached (bridgeStart) and leading a process group of its own (bridgeDetach's group), as
// upgrade_group starts upgrade_guard beside its rounds' group. Each call of the rounds then joins that
// group (signalsJoinGroupAttr), and the rounds end it whole with signalsEndGroup. It gives the guard's
// pid, which is the group's id, or bridgeStart's error, and then nothing runs.
func (c *call) upgradeGuardStart() (int, error) {
	return c.bridgeStart(bridgeDetach{group: true}, upgradeGuardName, strconv.Itoa(os.Getpid()))
}
