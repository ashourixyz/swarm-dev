package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/upgraderun"
)

// The variables upgrade reads beside the frame, as bin/lib/lifecycle.sh reads them: this is the one Go
// file that names them.
const (
	upgradeEnvWaitMs  = "SWARM_UPGRADE_WAIT_MS"  // UPGRADE_WAIT_MS: the run's time limit
	upgradeEnvGraceMs = "SWARM_UPGRADE_GRACE_MS" // UPGRADE_GRACE_MS: the end's wait for a conductor it gave up on
	upgradeEnvReadMs  = "SWARM_UPGRADE_READ_MS"  // UPGRADE_READ_MS: the bound on each list read
	upgradeEnvStopMs  = "SWARM_UPGRADE_STOP_MS"  // UPGRADE_STOP_MS: how long past the limit the work may take
	upgradeEnvWorker  = "SWARM_UPGRADE_WORKER"   // 1 in the detached worker, which counts as --foreground
)

// The defaults and floor bash gives the values it reads as numbers.
const (
	upgradeEnvGraceDefault = 60000
	upgradeEnvReadDefault  = 20000
	upgradeEnvReadMin      = 1000
)

// upgradeEnvWorkerOn is the worker's value.
const upgradeEnvWorkerOn = "1"

// upgradeEnvWhole is bash's ^[1-9][0-9]*$, the form the read and stop bounds must have to stand.
var upgradeEnvWhole = regexp.MustCompile(`^[1-9][0-9]*$`)

// upgradeEnv is what the variables set. waitMs and stopMs are as given, for upgraderun's Input; the
// rest are read as bash reads them.
type upgradeEnv struct {
	waitMs, stopMs string
	graceMs        int64
	readMs         int
	worker         bool
}

// upgradeEnvRead reads the variables from env. READ_MS stands only as a whole number of at least
// upgradeEnvReadMin, as bash's check has it. ponytail: GRACE_MS is a decimal whole number here, its
// default when empty or anything else, where bash's $(( )) reads a word as 0 and 010 or 0x10 as octal
// or hex; nothing sets those, and the read can refuse them if one ever does, as runWaitMs's note says.
func upgradeEnvRead(env map[string]string) upgradeEnv {
	e := upgradeEnv{waitMs: env[upgradeEnvWaitMs], stopMs: env[upgradeEnvStopMs], graceMs: upgradeEnvGraceDefault,
		readMs: upgradeEnvReadDefault, worker: env[upgradeEnvWorker] == upgradeEnvWorkerOn}
	if n, err := strconv.ParseInt(env[upgradeEnvGraceMs], 10, 64); err == nil {
		e.graceMs = n
	}
	if v := env[upgradeEnvReadMs]; upgradeEnvWhole.MatchString(v) {
		if n, err := strconv.Atoi(v); err == nil && n >= upgradeEnvReadMin {
			e.readMs = n
		}
	}
	return e
}

// stopMsValue is UPGRADE_STOP_MS as upgraderun reads it: the variable when a whole number of at least
// 1, else its default.
func (e upgradeEnv) stopMsValue() int64 {
	if upgradeEnvWhole.MatchString(e.stopMs) {
		if n, err := strconv.ParseInt(e.stopMs, 10, 64); err == nil {
			return n
		}
	}
	return upgraderun.StopMsDefault
}

// upgradeEnvWorkerSet is the worker's NAME=value, which its detached start (upgrade_start.go) sets.
func upgradeEnvWorkerSet() string { return upgradeEnvWorker + "=" + upgradeEnvWorkerOn }

// upgradeEnvDrop is environ without the worker's variable, read once, so no agent a restart starts gets
// it, as upgrade_agents' unset; the bridge drops it from each run it starts (upgrade.go's bridgeUnset).
func upgradeEnvDrop(environ []string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(kv string) bool { return strings.HasPrefix(kv, upgradeEnvWorker+"=") })
}
