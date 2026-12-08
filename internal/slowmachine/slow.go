// Package slowmachine decides whether this machine starts processes too slowly for a local test run,
// and what to run in its place. Where every process start is slow, such as while a virus scanner
// checks each one, a long local run of the suite times out, or outlives the session that started it.
package slowmachine

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// SlowStart is the median process start above which the machine is too slow for a local run. A start
// took 0.11 s on a healthy machine at a load of 36, and 1.4 s on one whose virus scanner checked each.
const SlowStart = 500 * time.Millisecond

// TimeoutFactor is how many times its TEST_FILE_TIMEOUT a slow machine with no docker runs each file.
const TimeoutFactor = 3

// The verdicts, the first line Advice gives.
const (
	VerdictFast    = "fast"    // the machine runs the tests itself
	VerdictDocker  = "docker"  // the machine is slow, and make test-docker runs the tests in a container
	VerdictTimeout = "timeout" // the machine is slow with no docker: a raised timeout, then the number
)

// Machine is what Advice decides from.
type Machine struct {
	Times   []time.Duration // each process start timed
	Docker  bool            // docker info succeeded, so make test-docker can run
	Timeout int             // TEST_FILE_TIMEOUT in seconds, the one the run would have had
	Files   []string        // the test files the run would have run, which CI must then gate
}

// Median is the middle of times, or the mean of the two middle ones for an even count, and 0 for none.
// It sorts a copy, so times keeps its order.
func Median(times []time.Duration) time.Duration {
	n := len(times)
	if n == 0 {
		return 0
	}
	sorted := slices.Clone(times)
	slices.Sort(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// Slow reports whether the median of times is over SlowStart. One slow start among fast ones is not
// slow. No times is not slow either: nothing was measured.
func Slow(times []time.Duration) bool {
	return Median(times) > SlowStart
}

// Advice gives the verdict line, then the lines to print. On a fast machine that is the verdict
// "fast" alone. On a slow one the verdict is "docker" or "timeout <seconds>", then the line
// "slow machine: a process start takes <t> s" with the median start. With docker, the next line runs
// make test-docker. With none, it runs make test with TEST_FILE_TIMEOUT at TimeoutFactor times
// m.Timeout, and a last line names m.Files, when there are any, for CI to gate.
func Advice(m Machine) []string {
	if !Slow(m.Times) {
		return []string{VerdictFast}
	}
	took := fmt.Sprintf("slow machine: a process start takes %.2f s", Median(m.Times).Seconds())
	if m.Docker {
		return []string{VerdictDocker, took, "run make test-docker in place of make test"}
	}
	raised := strconv.Itoa(TimeoutFactor * m.Timeout)
	lines := []string{
		VerdictTimeout + " " + raised, took,
		"run make test with TEST_FILE_TIMEOUT=" + raised + ", " + strconv.Itoa(TimeoutFactor) + " times " + strconv.Itoa(m.Timeout),
	}
	if len(m.Files) > 0 {
		lines = append(lines, "let CI gate: "+strings.Join(m.Files, " "))
	}
	return lines
}
