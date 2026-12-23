package main

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// freeNameWait bounds each herdr agent list and claude agents --json these entries read, as
// HERDR_LIST_WAIT (bin/lib/merge.sh) bounds a list.
const freeNameWait = 30 * time.Second

func init() {
	// bash's free_agent_name and retire_agent (bin/lib/agents.sh) run them, and _read-state ran for bash's
	// read_state, which the wait (wait.go) and tell now read in process. Each reads the
	// frame's STATE_DIR, PANE_DIR, RETIRED_LOG, AGENTS_LOG and AGENT_NAME_MAX, and runs herdr and claude
	// from PATH itself, each call bounded by freeNameWait.
	register("_read-state", entry{run: func(c *call) int { return freeNameRun(c, "_read-state", freeNameReadState) }})
	register(freeNameEntry, entry{run: func(c *call) int { return freeNameRun(c, freeNameEntry, freeNameFree) }})
	register("_retire-agent", entry{run: func(c *call) int { return freeNameRun(c, "_retire-agent", freeNameRetire) }})
}

// freeNameEntry is free_agent_name's entry, which alone takes a clash check's <command> <full-name>.
const freeNameEntry = "_free-agent-name"

// freeNameRun checks that the entry got one <name> (and, for freeNameEntry, an optional <command>
// <full-name>) and the frame's paths, then runs it over freeNameDeps. Other arguments, or a frame
// without them, exit exitUsage with one line. Started from a background job (SIGINT ignored, as
// step-up's and restart's starts run free_agent_name), it ignores SIGQUIT too (signalsJobQuit), so the
// herdr and claude it starts hold both ignored, as bash's did.
func freeNameRun(c *call, entry string, run func(*call, agentnames.Deps, string) int) int {
	signalsJobQuit()
	if len(c.args) != 1 && (entry != freeNameEntry || len(c.args) != 3) {
		if entry == freeNameEntry {
			return c.die(exitUsage, entry+" takes <name> [<command> <full-name>], and was given "+strconv.Itoa(len(c.args))+" argument(s)")
		}
		return c.die(exitUsage, entry+" takes <name>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	d, err := freeNameDeps(c)
	if err != nil {
		return c.die(exitUsage, entry+": "+err.Error())
	}
	return run(c, d, c.args[0])
}

// freeNameDeps is agentnames.Deps over the frame's paths, herdr and claude from PATH, and the store. Both
// run under the call's context, so a reconcile's signal ends a read in flight.
func freeNameDeps(c *call) (agentnames.Deps, error) {
	state, err := c.frame.stateDir()
	if err != nil {
		return agentnames.Deps{}, err
	}
	panes, err := c.frame.paneDir()
	if err != nil {
		return agentnames.Deps{}, err
	}
	retired, err := c.frame.retiredLog()
	if err != nil {
		return agentnames.Deps{}, err
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return agentnames.Deps{}, fmt.Errorf("the frame's AGENT_NAME_MAX is %q, not a whole number", c.frame.agentNameMax)
	}
	h := herdr.Runner{Ctx: c.ctx}
	return agentnames.Deps{
		Store: c.store, Names: h,
		List: func() []byte {
			out, _ := h.Agents(freeNameWait) // a failed list reads as none, as agent_field's || true did
			return out
		},
		Sessions: func() (string, bool) {
			ctx, cancel := context.WithTimeout(context.Background(), freeNameWait)
			defer cancel()
			out, err := h.ClaudeAgents(ctx)
			return string(out), err == nil
		},
		State: state, Panes: panes, Retired: retired, Agents: c.frame.agentsLog, Max: limit,
	}, nil
}

// freeNameReadState is `_read-state <name>`: agentnames.ReadState's word on one line, exit 0; 1 when
// stdout fails.
func freeNameReadState(c *call, d agentnames.Deps, name string) int {
	if _, err := fmt.Fprintln(c.stdout, agentnames.ReadState(d, name)); err != nil {
		return 1
	}
	return 0
}

// freeNameFree is `_free-agent-name <name> [<command> <full-name>]`: exit 0, printing nothing, once
// agentnames.FreeName has freed the name; else it dies with 1 and the refusal, as free_agent_name's die
// did. With <command> <full-name> it first refuses, retiring nothing, when another of the project's
// agents runs under <full-name>'s cut with another full name (agentnames.FreeNameUnclashed), naming
// <command>, as name_clash does, on the same herdr read.
func freeNameFree(c *call, d agentnames.Deps, name string) int {
	err := error(nil)
	if len(c.args) == 3 {
		s := agentnames.Start{Command: c.args[1], Name: c.args[2], Max: d.Max}
		err = agentnames.FreeNameUnclashed(d, name, s, agentnamesConductors(c))
	} else {
		err = agentnames.FreeName(d, name)
	}
	if err != nil {
		return c.die(1, err.Error())
	}
	return 0
}

// freeNameRetire is `_retire-agent <name>`: agentnames.Retire's line on stdout, exit 0; or it dies with
// 1 and the refusal when herdr does not rename the agent, as retire_agent's die did.
func freeNameRetire(c *call, d agentnames.Deps, name string) int {
	line, err := agentnames.Retire(d, name)
	if err != nil {
		return c.die(1, err.Error())
	}
	if _, err := fmt.Fprintln(c.stdout, line); err != nil {
		return 1
	}
	return 0
}
