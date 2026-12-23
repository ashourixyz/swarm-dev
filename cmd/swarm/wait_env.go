package main

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/waitagent"
)

// The variables a wait reads beside the frame, as bash's wait read them, and the one it hands the
// step-up it starts: this is the one Go file that names them.
const (
	waitEnvStallPoll      = "SWARM_STALL_POLL_MS"      // STALL_POLL_MS: a slice, and how often a wait --stall checks
	waitEnvConductorPoll  = "SWARM_CONDUCTOR_POLL"     // the conductor poll, in whole seconds
	waitEnvConductorSlice = "SWARM_CONDUCTOR_SLICE_MS" // each slice of a wait --until-report
	waitEnvStarted        = "SWARM_WAIT_STARTED"       // when the wait began (epoch seconds), for tests
	waitEnvStallReads     = "SWARM_STALL_READS"        // the stall's reads, for the step-up's escalate line
)

// waitEnvStallPollMs is STALL_POLL_MS's default: a minute.
const waitEnvStallPollMs = 60000

// waitEnv is what the variables set, each its default when unset or empty, as bash's ${name:-default}.
type waitEnv struct {
	stallPollMs int64
	poll        time.Duration
	sliceMs     int
	started     int64 // 0 when unset: the wait reads the clock
}

// waitEnvRead reads the variables from env. The error names one that is no whole number, which
// bash's arithmetic could not take either.
func waitEnvRead(env map[string]string) (waitEnv, error) {
	var errs []error
	num := func(name string, def int64) int64 {
		v := env[name]
		if v == "" {
			return def
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			errs = append(errs, errors.New(name+" is "+strconv.Quote(v)+", not a whole number"))
		}
		return n
	}
	e := waitEnv{
		stallPollMs: num(waitEnvStallPoll, waitEnvStallPollMs),
		poll:        time.Duration(num(waitEnvConductorPoll, int64(waitagent.ConductorPoll/time.Second))) * time.Second,
		sliceMs:     int(num(waitEnvConductorSlice, waitagent.ConductorSliceMs)),
		started:     num(waitEnvStarted, 0),
	}
	return e, errors.Join(errs...)
}

// waitEnvReads is the step-up's variable for the stall's reads, as `SWARM_STALL_READS="${reads[*]}"`.
func waitEnvReads(reads []string) string {
	return waitEnvStallReads + "=" + strings.Join(reads, " ")
}
