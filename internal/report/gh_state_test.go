package report

import (
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// spentLine is the line stubGh writes for spentMsg, which both sides keep as the limit.
const spentLine = "gh: API rate limit exceeded for user ID 1. If you reach out, include the ID."

// handOver is one side's step over the shared stub and state file: report.py's gh under python3 -I, or
// the Go GH, each new to the run, as a flow section in a process of its own is.
type handOver struct {
	side string
	call func(t *testing.T, dir, state, path string, args ...string) stepResult
}

var pySide = handOver{"report.py's gh", func(t *testing.T, dir, state, path string, args ...string) stepResult {
	got := runGhDriver(t, ghCases{Calls: []*callCase{{Steps: []step{{Args: args, Seconds: GHSeconds}}, Dir: dir, State: state}},
		Searches: []*searchCase{}, Probes: []string{}}, path)
	return got.Calls[0][0]
}}

var goSide = handOver{"the Go GH", func(t *testing.T, dir, state, path string, args ...string) stepResult {
	t.Setenv("PATH", path)
	t.Setenv(stubDirVar, dir)
	g := &GH{Host: gh.Host{}, Store: store.Files{}, State: state}
	return stepResult{dumps(t, g.Call(GHSeconds, JSON, args...)), g.Error, g.Limit}
}}

// If either side stops reading the state file while its own limit is empty, or stops writing gh's line
// there once it spends the limit, the second side calls gh again and this goes red. Each pair runs
// against one stub that answers every call with the hourly limit, and one state file, first one side
// and then the other, each new to the run.
func TestGHHandsTheLimitOverBetweenProcesses(t *testing.T) {
	path := ghStubPath(t)
	for _, pair := range [][2]handOver{{pySide, goSide}, {goSide, pySide}} {
		first, second := pair[0], pair[1]
		t.Run(first.side+" then "+second.side, func(t *testing.T) {
			dir := caseDir(t, []string{spentMsg})
			state := emptyState(t, dir)
			spent := first.call(t, dir, state, path, "api", "first")
			if want := (stepResult{"null", "gh api first: " + spentLine, spentLine}); spent != want {
				t.Fatalf("%s: %+v, want %+v", first.side, spent, want)
			}
			if got := readState(t, state); got != spentLine+"\n" {
				t.Errorf("%s left the state file %q, want %q", first.side, got, spentLine+"\n")
			}
			after := second.call(t, dir, state, path, "api", "second")
			if want := (stepResult{"null", "gh api second: not tried: " + spentLine, spentLine}); after != want {
				t.Errorf("%s after %s: %+v, want %+v", second.side, first.side, after, want)
			}
			if calls := callsLog(t, dir); calls != "[api][first]\n" {
				t.Errorf("the stub logged\n%s\nwant only %s's call [api][first]", calls, first.side)
			}
		})
	}
}
