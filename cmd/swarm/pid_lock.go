package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pidlock"
)

const (
	// pidLockHeld is take's exit code for a file a live holder has. It is a code of its own, apart
	// from a die's 1 and exitUsage, so bash's pid_lock never reads an error as a held lock: upgrade's
	// callers turn a held lock into exit 0.
	pidLockHeld = 3
	// pidLockUsage is the one line a call with the wrong arguments prints.
	pidLockUsage = "_pid-lock takes take <file> <line> lead|upgrade or holder lead|upgrade <file>"
)

// pidLockPsBound is how long the holder's ps read may run: noAgentPsBound, the 10 s that bash's
// LEAD_PS_WAIT gives each of wait --lead's ps reads. A var, so a test can shorten it.
var pidLockPsBound = noAgentPsBound

// pidLockHolders is the holder each kind names: wait --lead's and upgrade's.
var pidLockHolders = map[string]pidlock.Holder{"lead": pidlock.LeadHolder, "upgrade": pidlock.UpgradeHolder}

func init() {
	// bash's pid_lock, lead_holder and upgrade_holder (bin/lib/lifecycle.sh) run it in place of perl's
	// mkdir, ln and ps.
	register("_pid-lock", entry{needsFrame: true, run: pidLock})
}

// pidLock is the _pid-lock entry. bash's pid_lock runs `binary_run _pid-lock take <file> <line>
// lead|upgrade`: pidlock.Take links a file holding <line> into <file>, with LeadHolder or
// UpgradeHolder naming a live holder, and exits 0 once it is taken, pidLockHeld while a live holder has
// it (the file left as it is), and on an error dies with 1 and its text. lead_holder and upgrade_holder
// run `binary_run _pid-lock holder lead|upgrade <file>`, which prints that holder's line, or nothing
// when none holds the file, and exits 0. Any other arguments exit exitUsage with one line.
func pidLock(c *call) int {
	var file, line, kind string
	switch {
	case len(c.args) == 4 && c.args[0] == "take":
		file, line, kind = c.args[1], c.args[2], c.args[3]
	case len(c.args) == 3 && c.args[0] == "holder":
		kind, file = c.args[1], c.args[2]
	}
	holder, ok := pidLockHolders[kind]
	if !ok {
		return c.die(exitUsage, pidLockUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	d := pidLockReads(c)
	if c.args[0] == "holder" {
		if h := holder(d, file); h != "" {
			_, _ = fmt.Fprintln(c.stdout, h) // a reader that is gone reads no holder, as bash's echo
		}
		return 0
	}
	mover, ok := c.store.(iface.Mover)
	if !ok {
		return c.die(1, "the store cannot move a file only where nothing is (iface.Mover)")
	}
	d.MoveNew, d.Sleep, d.Stderr, d.Pid = mover.MoveNew, clock.Sleep, c.stderr, os.Getpid()
	held, err := pidlock.Take(d, file, line, holder)
	switch {
	case err != nil:
		return c.die(1, err.Error())
	case held:
		return pidLockHeld
	}
	return 0
}

// pidLockReads is pidlock's Deps for a holder read: the store, and each command line read through
// pidLockCommand. The no-agent and prompt: lines' upgrade fillers (no_agent.go, prompt_lines.go) read
// UpgradeHolder over it in-process. Usr1 and Kill stay unset: the lead's take-over is bash's lead_lock.
func pidLockReads(c *call) pidlock.Deps {
	return pidlock.Deps{Store: c.store, Command: func(pid int) (string, error) { return pidLockCommand(c, pid) }}
}

// pidLockCommand is the command line of process pid, from `ps -A -ww -o pid=,command=` (the herdr
// adapter's ProcessesWide) within pidLockPsBound, and "" for a pid ps does not list. The error is ps's:
// one that could not start, failed or ran past the bound, which names no holder, as bash's lead_holder
// and upgrade_holder read a ps that failed. So a ps cut off at the bound lets a take reclaim the file of
// a live upgrade, as of a live wait --lead (lw-ps-bounds' rule), where upgrade_holder's ps -p had no
// bound, and the no-agent and prompt: lines read no upgrade running.
func pidLockCommand(c *call, pid int) (string, error) {
	ps, err := herdr.Runner{Ctx: c.ctx}.ProcessesWide(noAgentPsColumns, pidLockPsBound)
	if err != nil {
		return "", err
	}
	want := strconv.Itoa(pid)
	for _, l := range strings.Split(ps, "\n") {
		p, cmd, _ := strings.Cut(strings.TrimLeft(l, " "), " ")
		if p == want {
			return strings.TrimLeft(cmd, " "), nil
		}
	}
	return "", nil
}
