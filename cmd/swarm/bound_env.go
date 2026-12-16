package main

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"time"
)

// boundEnvNumber is the leading number perl's numeric reading takes from a string: blanks skipped,
// an optional sign, digits with an optional fraction, and an optional exponent.
var boundEnvNumber = regexp.MustCompile(`^[ \t\n\v\f\r]*([+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?)`)

// boundEnv is the bound a SWARM_*_WAIT variable name sets, read as bash's within (bin/lib/merge.sh)
// reads its seconds: def when name is unset or empty, and otherwise the value's leading number as
// perl reads it (a value with none is 0), fractions kept and anything below 1 taken as 1 s. A Bound
// is never 0 or less, which iface.Repo.Run and iface.Runner.Run refuse.
func boundEnv(name string, def time.Duration) time.Duration {
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	secs := 0.0
	if m := boundEnvNumber.FindStringSubmatch(v); m != nil {
		secs, _ = strconv.ParseFloat(m[1], 64) // an overflow gives ±Inf, which the bounds below take
	}
	if secs < 1 {
		secs = 1
	}
	if secs >= math.MaxInt64/float64(time.Second) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(secs * float64(time.Second))
}
