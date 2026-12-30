package flow

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If a bad flag or date gets past flowParse (2026-02-30 moved on to March, year 0, 9999-12-31 with
// no day after it), or a good one is refused (a year's last day, a leap day, year 1), or a repeated
// flag keeps its first value, this goes red. The dates are Python's fromisoformat plus a day, as
// bash's flow_report checked them.
func TestFlowParse(t *testing.T) {
	for _, c := range []struct {
		args []string
		want flowFlags
		ok   bool
	}{
		{nil, flowFlags{}, true},
		{[]string{"--since", "2026-11-01", "--until", "2026-12-31", "--epic", "e-1_x", "--no-cache"},
			flowFlags{since: "2026-11-01", until: "2026-12-31", epic: "e-1_x", fresh: true}, true},
		{[]string{"--since", "0001-01-01", "--until", "9999-12-30"}, flowFlags{since: "0001-01-01", until: "9999-12-30"}, true},
		{[]string{"--since", "2024-02-29"}, flowFlags{since: "2024-02-29"}, true},
		{[]string{"--since", "2026-01-01", "--since", "2026-02-01"}, flowFlags{since: "2026-02-01"}, true},
		{[]string{"--since", "2026-02-30"}, flowFlags{}, false},
		{[]string{"--since", "2026-02-29"}, flowFlags{}, false},
		{[]string{"--until", "9999-12-31"}, flowFlags{}, false},
		{[]string{"--since", "0000-01-01"}, flowFlags{}, false},
		{[]string{"--since", "2026-13-01"}, flowFlags{}, false},
		{[]string{"--since", "2026-1-01"}, flowFlags{}, false},
		{[]string{"--since", "2026/01/01"}, flowFlags{}, false},
		{[]string{"--epic", "Bad_Epic"}, flowFlags{}, false},
		{[]string{"--epic", ""}, flowFlags{}, false},
		{[]string{"--since"}, flowFlags{}, false},
		{[]string{"--since", "--no-cache"}, flowFlags{}, false},
		{[]string{"--bogus"}, flowFlags{}, false},
		{[]string{""}, flowFlags{}, false},
	} {
		got, ok := flowParse(c.args)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("flowParse(%q) = %+v, %v; want %+v, %v", c.args, got, ok, c.want, c.ok)
		}
	}
}

// flowTestRun is one Report run's result, with the environment it set.
type flowTestRun struct {
	code           int
	err            error
	stdout, stderr string
	env            map[string]string
	herdrCalls     int
}

// flowTestReport runs Report in a project with no agents.tsv, so outcomes is not run, with env as the
// environment and a fresh TMPDIR, and returns what it did and that TMPDIR.
func flowTestReport(t *testing.T, env map[string]string, args ...string) (flowTestRun, string) {
	t.Helper()
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	if err := os.Mkdir(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	r := flowTestRun{env: map[string]string{flowEnvTmp: tmp}}
	for k, v := range env {
		r.env[k] = v
	}
	var out, errs bytes.Buffer
	r.code, r.err = Report(ReportIn{
		Args: args, Home: dir, Project: dir, Board: dir + "/docs", Agents: dir + "/agents.tsv",
		Backlog:     func() (string, error) { return "conduct-backlog-p", nil },
		Text:        func(string) string { return "" },
		RepoDir:     func(string) (string, error) { return "", errors.New("no repo") },
		HerdrAgents: func() ([]byte, error) { r.herdrCalls++; return []byte(env["herdr-list"]), nil },
		StateName:   "swarm-gh-state.test",
		Getenv:      func(k string) string { return r.env[k] },
		Setenv:      func(k, v string) error { r.env[k] = v; return nil },
		Stdout:      &out, Stderr: &errs, Store: store.Files{},
	})
	r.stdout, r.stderr = out.String(), errs.String()
	return r, tmp
}

// flowTestBlock is the lines under `## <name>` in out, up to the blank line after them.
func flowTestBlock(out, name string) string {
	_, rest, ok := strings.Cut(out, "## "+name+"\n")
	if !ok {
		return "(no heading " + name + ")"
	}
	block, _, _ := strings.Cut(rest, "\n\n")
	return block
}

// If Report drops a default bound, the epic or SWARM_FEATURES, loses the lead's session, makes the gh
// state file anywhere but TMPDIR or leaves it there, misses the environment the sections read through the
// process (SWARM_GH_STATE, SWARM_GH_CACHE, SWARM_GH_FRESH under --no-cache), or runs herdr outside a
// herdr pane, this goes red.
func TestReportRun(t *testing.T) {
	list := `{"result":{"agents":[{"pane_id":"w:9","agent_session":{"value":"s-pane"}}]}}`
	r, tmp := flowTestReport(t, map[string]string{flowEnvSections: "fixture", flowEnvHerdr: "1", flowEnvPane: "w:9",
		flowEnvFeatures: "/other/features.tsv", "herdr-list": list}, "--epic", "e1", "--no-cache")
	if r.err != nil || r.code != 0 {
		t.Fatalf("Report: code %d, err %v, stderr %q; want 0", r.code, r.err, r.stderr)
	}
	block := flowTestBlock(r.stdout, "fixture")
	for _, line := range []string{"since = 0000-00-00", "until = 9999-12-30", "epic = e1", "lead = s-pane", "rows = 0",
		"features = /other/features.tsv"} {
		if !strings.Contains(block+"\n", line+"\n") {
			t.Errorf("the fixture's context lacks %q:\n%s", line, block)
		}
	}
	if got, want := r.env[contextEnvGHState], tmp+"/swarm-gh-state.test"; got != want {
		t.Errorf("SWARM_GH_STATE = %q; want %q", got, want)
	}
	if r.env[contextEnvGHFresh] != flowFreshOn || r.env[contextEnvBacklog] != "conduct-backlog-p" {
		t.Errorf("SWARM_GH_FRESH = %q, SWARM_BACKLOG_CONDUCTOR = %q; want 1 and conduct-backlog-p",
			r.env[contextEnvGHFresh], r.env[contextEnvBacklog])
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("TMPDIR holds %v after the run; want nothing", left)
	}

	r, _ = flowTestReport(t, map[string]string{flowEnvSections: "fixture", flowEnvPane: "w:9", "herdr-list": list})
	if r.herdrCalls != 0 || !strings.Contains(flowTestBlock(r.stdout, "fixture")+"\n", "lead = \n") {
		t.Errorf("outside herdr: %d herdr calls, fixture:\n%s\nwant none, and no lead", r.herdrCalls, flowTestBlock(r.stdout, "fixture"))
	}
	if r.env[contextEnvGHFresh] != "" {
		t.Errorf("SWARM_GH_FRESH = %q with no --no-cache; want it set empty", r.env[contextEnvGHFresh])
	}
}

// If a section's failure is lost, the gh state file outlives a failed run, or SWARM_FLOW_SECTIONS'
// names are split on a comma or not on a tab or newline, this goes red.
func TestReportSections(t *testing.T) {
	r, tmp := flowTestReport(t, map[string]string{flowEnvSections: "fail_fixture\tfixture"})
	if r.err != nil || r.code != 1 {
		t.Errorf("a failing section: code %d, err %v; want 1", r.code, r.err)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("TMPDIR holds %v after a failed run; want nothing", left)
	}
	if !strings.Contains(r.stdout, "## fail_fixture\n") || !strings.Contains(r.stdout, "## fixture\n") {
		t.Errorf("tab-separated names: stdout\n%s\nwant both sections", r.stdout)
	}
	r, _ = flowTestReport(t, map[string]string{flowEnvSections: "fixture,fail_fixture\nfixture"})
	if got := flowTestBlock(r.stdout, "fixture,fail_fixture"); got != "error: fixture,fail_fixture: no flow section fixture,fail_fixture" {
		t.Errorf("a comma kept in one name: its block is %q", got)
	}
	if r.code != 1 || !strings.Contains(r.stdout, "## fixture\n") {
		t.Errorf("code %d, stdout\n%s\nwant 1 and the newline-split fixture", r.code, r.stdout)
	}
}

// If a stop before the sections stops later than it should (a bad flag runs a section or makes the
// state file), says another line, or a state file Report cannot make is not a stop, this goes red.
func TestReportStops(t *testing.T) {
	r, tmp := flowTestReport(t, map[string]string{flowEnvSections: "fixture"}, "--until", "9999-12-31")
	if r.err == nil || r.err.Error() != Usage || r.stdout != "" {
		t.Errorf("a bad date: err %v, stdout %q; want the usage line and nothing printed", r.err, r.stdout)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("TMPDIR holds %v after a usage stop; want nothing", left)
	}
	if err := os.WriteFile(tmp+"/blocker", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r, _ = flowTestReport(t, map[string]string{flowEnvSections: "fixture", flowEnvTmp: tmp + "/blocker"})
	if r.err == nil || !strings.HasPrefix(r.err.Error(), flowNoState+tmp+"/blocker: ") || r.stdout != "" {
		t.Errorf("a TMPDIR that is a file: err %v, stdout %q; want %q and nothing printed", r.err, r.stdout, flowNoState)
	}
}
