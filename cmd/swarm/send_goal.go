package main

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/goal"
	"github.com/redscaresu/swarm-dev/internal/goalentry"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// sendGoalArgs is how many arguments _send-goal takes: <slug> <goal-file> <brief|findings> <since>
// <pane>.
const sendGoalArgs = 5

func init() {
	// bash's send_goal (bin/lib/build.sh) runs it in place of its own loops.
	register("_send-goal", entry{needsFrame: true, run: func(c *call) int {
		signalsKeepBackground()
		return sendGoal(c)
	}})
}

// sendGoal is the _send-goal entry, which bash's send_goal runs as `binary_run _send-goal <slug>
// <goal-file> <brief|findings> <since> <pane>`: <pane> is TELL_PANE, empty for own_target's. It runs
// goal.Send for <slug>'s builder (agent_name's cut of it) with the goal file's condition and
// PROMPT_TIMEOUT_MS from the frame, and exits 0 once the /goal set; on a failure, a goal file it cannot
// read included, it exits 1 with send_goal's die line. It prints nothing on stdout. <since> is an epoch,
// to the sub-second when tell's findings give it so. Other arguments, a since that is no number or a
// frame without its fields exit exitUsage with one line.
func sendGoal(c *call) int {
	if len(c.args) != sendGoalArgs {
		return c.die(exitUsage, "_send-goal takes <slug> <goal-file> <brief|findings> <since> <pane>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	slug, file, kind, since, pane := c.args[0], c.args[1], c.args[2], c.args[3], c.args[4] // outcome-scan: ok _send-goal's command line, no file's columns
	if kind != goal.KindBrief && kind != goal.KindFindings {
		return c.die(exitUsage, "_send-goal: the kind is "+goal.KindBrief+" or "+goal.KindFindings+", not '"+kind+"'")
	}
	at, err := strconv.ParseFloat(since, 64)
	if err != nil {
		return c.die(exitUsage, "_send-goal: the since "+strconv.Quote(since)+" is not a number")
	}
	ms, err := c.frame.promptTimeoutMs()
	if err != nil {
		return c.die(exitUsage, "_send-goal: "+err.Error())
	}
	timeout, err := strconv.Atoi(ms)
	if err != nil {
		return c.die(exitUsage, "_send-goal: the prompt timeout "+strconv.Quote(ms)+" is not a whole number")
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return c.die(exitUsage, "_send-goal: the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	cond, err := c.store.ReadFile(file)
	if err != nil {
		return c.die(1, slug+": cannot read its goal file "+file+" ("+err.Error()+"), so no /goal was sent")
	}
	name := agentnames.Cut(slug, limit)
	a := goal.SendArgs{Slug: slug, Name: name, Kind: kind, Condition: string(cond), Since: at, TimeoutMs: timeout}
	if err := goal.Send(sendGoalDeps(c, name, file, since, pane), a); err != nil {
		return c.die(1, err.Error())
	}
	return 0
}

// sendGoalDeps is goal.SendDeps for agent name: session_state over one claude agents --json a read,
// session_mtime, the once delivery of Send's message to pane (else own_target's), goal_entry for the
// goal file's condition since since, clock.Nap and clock.Real. Its herdr runs under the call's context,
// nil but for step-up's stop.
func sendGoalDeps(c *call, name, file, since, pane string) goal.SendDeps {
	h := herdr.Runner{Ctx: c.ctx}
	return goal.SendDeps{
		State: func() string { return sendGoalState(c, h, name) },
		Mtime: func() (int64, bool) { return sessionNewest(c, c.frame.agentsLog, name, c.frame.claudeProjects) },
		Deliver: func(msg string) error {
			target := pane
			if target == "" {
				t, err := sendGoalTarget(c, h, name)
				if err != nil {
					return err
				}
				target = t
			}
			return prompt.DeliverOnce(h, name, target, msg)
		},
		Entry: func() string {
			kind, err := goalentry.Entry(c.store, goalentry.Goal{AgentsLog: c.frame.agentsLog, Name: name,
				Projects: c.frame.claudeProjects, Since: since, GoalFile: file})
			if err != nil {
				// As bash's goal_entry said it and read no entry yet.
				_, _ = fmt.Fprintln(c.stderr, "swarm: _goal-entry: "+err.Error())
				return ""
			}
			return kind
		},
		Nap: clock.Nap,
		Now: clock.Real,
	}
}

// sendGoalState is session_state's word for agent name: herdr with no session on record, else
// sessions.SessionState's state over one claude agents --json, a failed read reading as none, with
// ": <waitingFor>" after it when that is not empty.
func sendGoalState(c *call, h herdr.Runner, name string) string {
	listing, err := h.ClaudeAgents(c.readCtx())
	if err != nil {
		listing = nil
	}
	st, ok := sessions.SessionState(sessions.Sessions{Store: c.store}.SessionID(c.frame.agentsLog, name), string(listing))
	if !ok {
		return sessionHerdr
	}
	if st.Why != "" {
		return st.Status + ": " + st.Why
	}
	return st.Status
}

// sendGoalTarget is own_target: the pane of this project's agent called name in herdr's list read now,
// or own_target's die line when none holds it.
func sendGoalTarget(c *call, h herdr.Runner, name string) (string, error) {
	state, err := c.frame.stateDir()
	if err != nil {
		return "", err
	}
	list, _ := h.Agents(freeNameWait) // a failed list holds no pane, as agent_field's || true did
	p, _ := agentnames.Field(list, agentnames.OwnPanes(c.store, state), agentnames.Query{Name: name, Field: agentnames.FieldPane})
	if p == "" {
		return "", errors.New(name + ": no agent this project started holds this name now: it has exited or its pane was closed, or another project holds the name, which is never addressed")
	}
	return p, nil
}
