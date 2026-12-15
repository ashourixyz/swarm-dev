package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/optimise"
)

// optLogOf is a session log with an entry a minute apart for minutes minutes, ending an hour ago, the
// first entry a typed prompt and the rest assistant entries: minutes working minutes in one turn.
func optLogOf(minutes int) string {
	end := time.Now().Add(-time.Hour).UTC()
	var b strings.Builder
	for i := minutes; i >= 0; i-- {
		ts := end.Add(-time.Duration(i) * time.Minute).Format(time.RFC3339Nano)
		if i == minutes {
			b.WriteString(`{"type":"user","timestamp":"` + ts + `","message":{"role":"user","content":"build it"}}` + "\n")
		} else {
			b.WriteString(`{"type":"assistant","timestamp":"` + ts + `","message":{"role":"assistant","content":[{"type":"text","text":"ok"}]}}` + "\n")
		}
	}
	return b.String()
}

// optWorkRun runs the public optimise over a fixture project whose lead worked lead minutes in its own
// session folder and whose agent worked agent minutes, and returns optimise's stdout. A conductor's
// session in the lead's own folder, which agents.tsv names, is the agent's: were it counted as the
// lead's, the lead's minutes would be off.
func optWorkRun(t *testing.T, lead, agent int) string {
	t.Helper()
	home, project, projects := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv(envUserHome, home)
	t.Setenv(envClaudeConfig, "")
	t.Setenv(reportBudgetEnv, reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	t.Setenv(envProjectsDir, projects)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(project)) // no repo above it, so no gh read
	own := optOwnDir(projects, project)
	day := time.Now().UTC().Format(time.DateOnly)
	for path, body := range map[string]string{
		filepath.Join(own, "lead-1.jsonl"):                  optLogOf(lead),
		filepath.Join(own, "conductor-1.jsonl"):             optLogOf(agent / 2),
		filepath.Join(projects, "-wt-a", "builder-1.jsonl"): optLogOf(agent - agent/2),
		filepath.Join(project, ".swarm", "agents.tsv"): day + "\tconductor\tconduct-e\tclaude\topus\thigh\tconductor-1\n" +
			day + "\tbuilder\ta\tclaude\topus\thigh\tbuilder-1\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := append(withHome(home), "SWARMDEV_PROJECT="+project, "SWARMDEV_BOARD="+filepath.Join(project, "docs"))
	r := runFixture(t, env, "", "optimise")
	if r.code != 0 {
		t.Fatalf("optimise: code %d, stderr %q", r.code, r.stderr)
	}
	return r.stdout
}

// If optimise stops printing the lead's share of the working minutes, gives a lead that did 60 of the
// 100 minutes no fix, or gives a lead with a small share one, this goes red.
func TestOptimiseLeadShare(t *testing.T) {
	big := "1. lead share: the lead worked 60 min in 1 turn in 30 days, against 40 min for the agents: 60% of the 100 working min, " +
		"above the 25% level. Fix: hand the lead's work off by Where each job goes in /swarm-dev:swarm: a change bigger than one PR through /epic and /plan-epic, a one-off change as a story with fix: true or its issue, an investigation to a survey agent through swarm.sh agent.\n"
	if out := optWorkRun(t, 60, 40); !strings.HasPrefix(out, big) {
		t.Errorf("a lead with 60 of 100 working minutes: stdout %q, want it to start %q", out, big)
	}
	small := "1. lead share: the lead worked 10 min in 1 turn in 30 days, against 90 min for the agents: 10% of the 100 working min, " +
		"at or under the 25% level.\n"
	if out := optWorkRun(t, 10, 90); !strings.HasPrefix(out, small) {
		t.Errorf("a lead with 10 of 100 working minutes: stdout %q, want it to start %q", out, small)
	}
}

// If --file files a row that only reports, the story it writes has no fix to make, so this goes red.
// It fails before board-pr starts, writing nothing.
func TestOptimiseFileNoFix(t *testing.T) {
	var stdout, stderr bytes.Buffer
	st := &recordingStore{}
	c := &call{stdout: &stdout, stderr: &stderr, frame: readFrame(handoff("", "")), store: st}
	found := []optimise.Finding{{Kind: optimise.KindLeadShare, What: "the lead worked 10 min"}}
	if code := optFile(c, found, []int{1}, time.Now()); code != exitUsage || len(st.paths) != 0 ||
		!strings.Contains(stderr.String(), "finding 1 has no fix to file") {
		t.Errorf("--file 1 of a row with no fix: code %d, writes %v, stderr %q; want %d, nothing written, and why", code, st.paths, stderr.String(), exitUsage)
	}
}
