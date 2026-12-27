package report

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// spentLine is the line stubGh writes for spentMsg, which each side keeps as the limit.
const spentLine = "gh: API rate limit exceeded for user ID 1. If you reach out, include the ID."

// handOver is one side's step over the shared stub and state file: report.py's gh as gh_state.json
// recorded it, or the Go GH, each new to the run, as a flow section in a process of its own is.
type handOver struct {
	side string
	call func(t *testing.T, dir, state, path string, args ...string) stepResult
}

// ghStateFiles is what the state file and the stub's log of calls hold.
type ghStateFiles struct {
	State string `json:"state"`
	Gh    string `json:"gh"`
}

// ghStateGolden is report.py's step in one pair of testdata/py/gh_state.json: the files it found, its
// answer and the files it left.
type ghStateGolden struct {
	Name   string       `json:"name"`
	Before ghStateFiles `json:"before"`
	Result stepResult   `json:"result"`
	After  ghStateFiles `json:"after"`
}

// pySide replays py: it fails when the files are not as report.py found them, since its answer is then
// to another question, and leaves them as report.py did, for the Go's step after it.
func pySide(py ghStateGolden) handOver {
	return handOver{"report.py's gh", func(t *testing.T, dir, state, _ string, _ ...string) stepResult {
		if found := (ghStateFiles{readState(t, state), callsLog(t, dir)}); found != py.Before {
			t.Errorf("report.py's step ran over %+v, and the Go left %+v", py.Before, found)
		}
		for path, body := range map[string]string{state: py.After.State, filepath.Join(dir, "calls"): py.After.Gh} {
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return py.Result
	}}
}

var goSide = handOver{"the Go GH", func(t *testing.T, dir, state, path string, args ...string) stepResult {
	t.Setenv("PATH", path)
	t.Setenv(stubDirVar, dir)
	g := &GH{Host: gh.Host{}, Store: store.Files{}, State: state}
	return stepResult{dumps(t, g.Call(GHSeconds, JSON, args...)), g.Error, g.Limit}
}}

// If the Go stops reading the state file while its own limit is empty, or stops writing gh's line there
// once it spends the limit, it calls gh again or leaves other files than report.py found, and this goes
// red. Each pair runs against one stub that answers every call with the hourly limit, and one state
// file, first one side and then the other, each new to the run.
func TestGHHandsTheLimitOverBetweenProcesses(t *testing.T) {
	path := ghStubPath(t)
	var golden []ghStateGolden
	findingsGolden(t, "gh_state.json", &golden)
	if len(golden) != 2 {
		t.Fatalf("gh_state.json holds %d pairs, not 2", len(golden))
	}
	for i, pair := range [][2]handOver{{pySide(golden[0]), goSide}, {goSide, pySide(golden[1])}} {
		first, second := pair[0], pair[1]
		name := first.side + " then " + second.side
		if golden[i].Name != name {
			t.Fatalf("gh_state.json's pair %d is %q, not %q", i+1, golden[i].Name, name)
		}
		t.Run(name, func(t *testing.T) {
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
