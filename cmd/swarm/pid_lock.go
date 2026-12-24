package main

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/pidlock"
)

// pidLockPsBound is how long the holder's ps read may run: noAgentPsBound, the 10 s that bash's
// LEAD_PS_WAIT gives each of wait --lead's ps reads. A var, so a test can shorten it.
var pidLockPsBound = noAgentPsBound

// pidLockReads is pidlock's Deps for a holder read: the store, and each command line read through
// pidLockCommand. The no-agent and prompt: lines' upgrade fillers (no_agent.go, prompt_lines.go),
// _upgrade-status and the upgrade entry read UpgradeHolder over it in process, and the upgrade entry
// takes its pid file over it too. Usr1 and Kill stay unset: wait --lead's take-over sets its own.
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
