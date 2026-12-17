// Package waitpr holds wait-pr's rules, rule for rule from bash's wait_pr (bin/lib/merge.sh, until
// wait-pr-switch): its arguments and settings (args.go), its head read (head.go), its check read and
// GraphQL pass (checks.go, bound.go), its loop (loop.go) and first-green (green.go). The binary's
// wait-pr entry (cmd/swarm/wait_pr.go) wires them.
package waitpr

import (
	"errors"
	"fmt"
	"regexp"
)

// ArgsUsage is wait-pr's usage line, word for word as wait_pr prints it.
const ArgsUsage = "usage: swarm.sh wait-pr [--timeout <seconds>] [--head <sha>] <pr-url>"

// The defaults, in seconds, of the five settings, as bin/lib/merge.sh's constants: MERGE_CI_SECONDS,
// WAIT_PR_GRACE, MERGE_POLL, WAIT_PR_RETRY and WAIT_PR_POLL_MAX.
const (
	ArgsDefaultLimit = 1800
	ArgsDefaultGrace = 300
	ArgsDefaultPoll  = 20
	ArgsDefaultRetry = 60
	ArgsDefaultCap   = 120
)

var (
	argsWhole = regexp.MustCompile(`^[0-9]+$`)
	argsSHA   = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	argsURL   = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/([0-9]+)$`)
)

// Args is one wait-pr call's arguments and settings, each time in whole seconds.
type Args struct {
	URL  string // the PR's URL
	Repo string // its owner/repo
	N    string // its number, as the URL spells it
	Want string // --head's SHA or prefix, "" when none was given
	// Limit is the deadline: --timeout's, else SWARM_MERGE_CI_SECONDS. Bounded says --timeout gave it.
	Limit   int
	Bounded bool
	Grace   int // SWARM_WAIT_PR_GRACE
	Poll    int // SWARM_MERGE_POLL
	Retry   int // SWARM_WAIT_PR_RETRY
	Cap     int // SWARM_WAIT_PR_POLL_MAX
}

// ParseArgs reads wait-pr's arguments, and its five settings through getenv, as wait_pr does: each
// setting that is set must be whole seconds, checked first; --timeout and --head may repeat, the last
// one standing, and each --head must be 7 to 40 lowercase hex digits; then one PR URL must follow.
// Every number is base 10, so 09 is 9. The error is wait_pr_fail's words, without the
// "swarm: wait-pr: " the caller prints before them, and the caller exits 2 on it.
func ParseArgs(args []string, getenv func(string) string) (Args, error) {
	var a Args
	// The five settings in the order wait_pr checks them, each with its default.
	for _, s := range []struct {
		name string
		def  int
		to   *int
	}{
		{"SWARM_MERGE_CI_SECONDS", ArgsDefaultLimit, &a.Limit},
		{"SWARM_WAIT_PR_GRACE", ArgsDefaultGrace, &a.Grace},
		{"SWARM_MERGE_POLL", ArgsDefaultPoll, &a.Poll},
		{"SWARM_WAIT_PR_RETRY", ArgsDefaultRetry, &a.Retry},
		{"SWARM_WAIT_PR_POLL_MAX", ArgsDefaultCap, &a.Cap},
	} {
		v := getenv(s.name)
		if v == "" {
			*s.to = s.def
			continue
		}
		if !argsWhole.MatchString(v) {
			return Args{}, fmt.Errorf("%s is '%s', not whole seconds", s.name, v)
		}
		*s.to = argsBase10(v)
	}
	timeout := ""
	for len(args) > 0 && (args[0] == "--timeout" || args[0] == "--head") {
		v := ""
		if len(args) > 1 {
			v = args[1]
		}
		if args[0] == "--timeout" {
			timeout, a.Bounded = v, true
		} else if a.Want = v; !argsSHA.MatchString(v) {
			return Args{}, fmt.Errorf("--head '%s' is not a commit SHA (7 to 40 hex digits); %s", v, ArgsUsage)
		}
		args = args[min(2, len(args)):]
	}
	m := []string(nil)
	if len(args) == 1 {
		m = argsURL.FindStringSubmatch(args[0])
	}
	if m == nil || a.Bounded && !argsWhole.MatchString(timeout) {
		return Args{}, errors.New(ArgsUsage)
	}
	if a.Bounded {
		a.Limit = argsBase10(timeout)
	}
	a.URL, a.Repo, a.N = m[0], m[1], m[2]
	return a, nil
}

// argsBase10 is bash's $((10#<digits>)): base 10 whatever the leading zeros, wrapping past 64 bits as
// bash's arithmetic does.
func argsBase10(digits string) int {
	n := 0
	for _, c := range digits {
		n = n*10 + int(c-'0')
	}
	return n
}
