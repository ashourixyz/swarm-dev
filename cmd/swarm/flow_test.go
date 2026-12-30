package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

// flowLadderSection is a test-only flow section that prints the escalate_ladder it was handed.
const flowLadderSection = "flow-ladder"

func init() {
	sections.Register(sections.FlowRunner, flowLadderSection, sections.Section{Fixture: true, Run: func(in sections.Input) int {
		_, _ = fmt.Fprintln(in.Stdout, "ladder = "+in.Getenv("SWARM_LADDER"))
		return 0
	}})
}

// If a bad flag or date of flow exits with anything but 1 (bash's die; exitUsage is another entry's
// usage code), prints anything on stdout, keeps no die line, or says another line, this goes red.
// Each stop comes before flow sets any environment, so the test process's is left as it was. The line
// is written out here, not taken from internal/flow.
func TestFlowEntryStops(t *testing.T) {
	t.Setenv(reportBudgetEnv, reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	usage := "usage: swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]"
	for _, args := range [][]string{
		{"--since", "2026-02-30"}, {"--until", "9999-12-31"}, {"--epic", "Bad_Epic"}, {"--since"}, {"--bogus"},
	} {
		got := runFixture(t, handoff(), "", append([]string{"flow"}, args...)...)
		if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+usage+"\n" || got.die != usage {
			t.Errorf("flow %q: code %d, stdout %q, stderr %q, kept %q; want 1, nothing, the usage line, and it kept",
				args, got.code, got.stdout, got.stderr, got.die)
		}
	}
}

// If flow stops handing the escalate_ladder setting to its sections, review_loops' top_rung is - for every
// board, and this goes red. flow sets the sections' environment in this process, so the test puts it back.
func TestFlowHandsTheLadder(t *testing.T) {
	saved := os.Environ()
	t.Cleanup(func() {
		os.Clearenv()
		for _, kv := range saved {
			k, v, _ := strings.Cut(kv, "=")
			_ = os.Setenv(k, v) // a name the environment held is a name it takes
		}
	})
	t.Setenv(reportBudgetEnv, reportBudgetOff)
	t.Setenv("HERDR_ENV", "") // no herdr list for the lead's session
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("SWARM_FLOW_SECTIONS", flowLadderSection)
	got := runFixture(t, append(handoff(), "SWARMDEV_CFG_escalate_ladder=sonnet,opus", "SWARMDEV_SRC_escalate_ladder=config"), "", "flow")
	if want := "## " + flowLadderSection + "\nladder = sonnet,opus\n"; got.code != 0 || strings.TrimSpace(got.stdout) != strings.TrimSpace(want) {
		t.Errorf("flow: code %d, stdout %q, stderr %q; want 0 and %q", got.code, got.stdout, got.stderr, want)
	}
}

// If flow stops being one of the commands that change nothing, each run of it adds a line to the events.tsv
// it reports on, and this goes red.
func TestFlowReadOnly(t *testing.T) {
	if !isReadOnly(store.Files{}, readOnlyHome, "flow") {
		t.Error("isReadOnly(flow) = false; want true, so a run logs no event")
	}
}
