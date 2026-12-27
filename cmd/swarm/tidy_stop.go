package main

import (
	"slices"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// tidyStopFlag is the one argument of the form that stops a superseded lead's processes. The user or the
// lead types it; the drive's tidy never holds it (internal/drive's KindTidy).
const tidyStopFlag = "--stop-old-lead"

// Why the form refuses to run.
const (
	tidyStopDieArgs  = "tidy: " + tidyStopFlag + " takes nothing before or after it (swarm.sh tidy " + tidyStopFlag + ")"
	tidyStopDieAgent = "tidy: an agent's session stops no lead's processes (" + leadCmdEnvAgent + " or " + leadCmdEnvGhCaller + " is set)"
)

// tidyStopAsked reports whether args hold the flag anywhere, so `tidy --yes --stop-old-lead` is refused
// here and never runs as tidy --yes.
func tidyStopAsked(args []string) bool { return slices.Contains(args, tidyStopFlag) }

// tidyStopForm is `tidy --stop-old-lead`: tidy.StopOldLeads over the herdr adapter's ps read and signals.
// It dies with exit 1, before any read, on any other argument and in an agent's session, and dies the
// same way on StopOldLeads' error. It needs no herdr and makes no herdr call.
func tidyStopForm(c *call, args []string) int {
	if len(args) != 1 {
		return c.die(1, tidyStopDieArgs)
	}
	if c.frame.env[leadCmdEnvAgent] != "" || c.frame.env[leadCmdEnvGhCaller] != "" {
		return c.die(1, tidyStopDieAgent)
	}
	run := herdr.Runner{Ctx: c.readCtx()}
	d := tidy.Deps{Store: c.store, Out: c.stdout, Project: c.frame.project, ProcessesWide: run.ProcessesWide}
	if err := tidy.StopOldLeads(d, run, clock.Sleep); err != nil {
		return c.die(1, err.Error())
	}
	return 0
}
