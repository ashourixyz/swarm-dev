package main

import (
	"errors"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/leadwait"
)

// The variables wait --lead's form reads beside the frame, as bin/lib/lifecycle.sh's wait_lead,
// lead_agents, lead_heads, open_story_prs and lead_bases read them: this is the one Go file of the
// form that names them (TestLeadEnvNamesStayHere).
const (
	leadEnvPoll       = "SWARM_LEAD_POLL"           // LEAD_POLL: seconds between polls
	leadEnvHeadsEvery = "SWARM_LEAD_HEADS_EVERY"    // LEAD_HEADS_EVERY: seconds between heads passes
	leadEnvUsageEvery = "SWARM_USAGE_EVERY"         // USAGE_EVERY: seconds between usage estimates
	leadEnvDrive      = "SWARM_LEAD_DRIVE"          // LEAD_DRIVE: on or off, a drive tick each poll
	leadEnvListWait   = "SWARM_LEAD_LIST_WAIT"      // lead_agents' bound on herdr's list, in seconds
	leadEnvPRsWait    = "SWARM_LEAD_PRS_WAIT"       // LEAD_PRS_WAIT: one gh read of the heads pass
	leadEnvWarnAfter  = "SWARM_LEAD_PRS_WARN_AFTER" // LEAD_PRS_WARN_AFTER: failed passes before a warning
)

// The defaults bash gives `${SWARM_LEAD_PRS_WAIT:-30}`, `${SWARM_LEAD_PRS_WARN_AFTER:-3}` and
// `${SWARM_USAGE_EVERY:-600}`, which the usage step hands its estimate; leadwait checks the loop's four
// settings against its own copies of theirs.
const (
	leadEnvPRsWaitDefault    = "30"
	leadEnvWarnAfterDefault  = "3"
	leadEnvUsageEveryDefault = "600"
)

// leadEnv is what the variables set: the loop's settings as given (leadwait checks them), herdr's list
// bound, and the heads pass's two numbers as the entries take them.
type leadEnv struct {
	settings   leadwait.Settings
	listWait   time.Duration
	prsWait    string
	warnAfter  string
	usageEvery string
}

// leadEnvRead reads the variables from env, the list bound defaulting to HERDR_LIST_WAIT (listDefault
// seconds). The error names a list bound that is no number of seconds, which bash's within refuses.
func leadEnvRead(env map[string]string, listDefault int) (leadEnv, error) {
	e := leadEnv{
		settings: leadwait.Settings{Poll: env[leadEnvPoll], HeadsEvery: env[leadEnvHeadsEvery],
			UsageEvery: env[leadEnvUsageEvery], Drive: env[leadEnvDrive]},
		listWait:   time.Duration(listDefault) * time.Second,
		prsWait:    leadEnvOr(env[leadEnvPRsWait], leadEnvPRsWaitDefault),
		warnAfter:  leadEnvOr(env[leadEnvWarnAfter], leadEnvWarnAfterDefault),
		usageEvery: leadEnvOr(env[leadEnvUsageEvery], leadEnvUsageEveryDefault),
	}
	if v := env[leadEnvListWait]; v != "" {
		d, err := leadBasesSeconds(v)
		if err != nil {
			return e, errors.New(leadEnvListWait + " is " + strconv.Quote(v) + ", not a number of seconds")
		}
		e.listWait = d
	}
	return e, nil
}

// leadEnvOr is v, or def when v is empty, as bash's `:-`.
func leadEnvOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
