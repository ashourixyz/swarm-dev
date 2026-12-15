package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// If a stop of dataset exits with anything but 1 (bash's die; exitUsage is another entry's usage code),
// prints on stdout, misses the die file, or the no-agents stop names another path than the frame's
// agents log, this goes red. The lines are written out here, not taken from internal/dataset.
func TestDatasetCmdStops(t *testing.T) {
	t.Setenv(reportBudgetEnv, reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	dir := t.TempDir()
	agents := filepath.Join(dir, "agents.tsv")
	frame := func(die string) []string { return append(handoff(die, ""), "SWARMDEV_AGENTS_LOG="+agents) }
	for _, c := range []struct {
		args []string
		line string
	}{
		{[]string{"extra"}, "usage: swarm.sh dataset"},
		{[]string{""}, "usage: swarm.sh dataset"},
		{nil, "no agents recorded yet in " + agents},
	} {
		die := filepath.Join(dir, "die")
		got := runFixture(t, frame(die), "", append([]string{"dataset"}, c.args...)...)
		if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+c.line+"\n" || !slices.Equal(got.writes, []string{die}) {
			t.Errorf("dataset %q: code %d, stdout %q, stderr %q, writes %q; want 1, nothing, %q and the die file",
				c.args, got.code, got.stdout, got.stderr, got.writes, "swarm: "+c.line+"\n")
		}
		if err := os.Remove(die); err != nil {
			t.Fatal(err)
		}
	}
}

// datasetCmdTestGh is the gh stub: it logs each call to $FX/gh.log, answers outcomes' PR list of story
// two with $FX/all.tsv, rework's merged search with no PR and gh auth status with a pass, and fails the
// rest, dataset's own merged list among them.
const datasetCmdTestGh = `#!/bin/sh
echo "$*" >> "$FX/gh.log"
case "$1 $2 $3 $4 $5 $6" in
  "pr list --head story/two --state all") cat "$FX/all.tsv" ;;
  "pr list -R"*) echo '[]' ;;
  "auth status"*) exit 0 ;;
  *) exit 1 ;;
esac
`

// datasetCmdTestURL is the pull URL of story two's PRs, by number.
const datasetCmdTestURL = "https://github.com/o/r/pull/"

// datasetCmdTestGit runs git -C dir with args, reading no config of the user's, and fails the test
// when it fails.
func datasetCmdTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	args = append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: baseTestBound, Args: args})
	if err != nil || got.Code != 0 || got.TimedOut {
		t.Fatalf("git %q: %v, exit %d: %s", args, err, got.Code, got.Stderr)
	}
	return strings.TrimSpace(got.Stdout)
}

// datasetCmdTestWrite makes path hold text.
func datasetCmdTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Story two merged twice: #1, then #2 as a rebase of two commits. outcomes' one PR list holds both,
// with #2's merge commit and its two headlines. Its diff is 7 lines only when both reach the writer:
// the merge commit finds the commit, and the two headlines take the diff back over both commits (the
// last alone is 4 lines, and with no merge commit no commit is found). If dataset asks gh for the
// story's merged PRs itself again, or drops the merge commit or headlines outcomes handed on, this
// goes red.
func TestDatasetCmdTakesOutcomesMergedPRs(t *testing.T) {
	t.Setenv(reportBudgetEnv, reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "SWARM_") {
			t.Setenv(k, "")
		}
	}
	root := t.TempDir()
	p, fx := filepath.Join(root, "proj"), filepath.Join(root, "fx")
	for _, d := range []string{p + "/docs/stories", p + "/.swarm", p + "/src", fx, root + "/bin"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	datasetCmdTestWrite(t, root+"/bin/gh", datasetCmdTestGh)
	if err := os.Chmod(root+"/bin/gh", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FX", fx)
	t.Setenv("PATH", root+"/bin:"+os.Getenv("PATH"))
	datasetCmdTestGit(t, p, "init", "-q")
	datasetCmdTestWrite(t, p+"/.gitignore", ".swarm/\n")
	datasetCmdTestWrite(t, p+"/docs/stories/two.md", "---\nkind: code\nstatus: ready\n---\n\n# two\n")
	datasetCmdTestGit(t, p, "add", "-A")
	datasetCmdTestGit(t, p, "commit", "-qm", "init")
	datasetCmdTestWrite(t, p+"/src/a.txt", "1\n2\n3\n")
	datasetCmdTestGit(t, p, "add", "-A")
	datasetCmdTestGit(t, p, "commit", "-qm", "part one")
	datasetCmdTestWrite(t, p+"/src/a.txt", "1\n2\n3\n4\n5\n6\n7\n")
	datasetCmdTestGit(t, p, "commit", "-qam", "part two")
	oid := datasetCmdTestGit(t, p, "rev-parse", "HEAD")
	pr := func(n, at, oid, heads string) string {
		return strings.Join([]string{datasetCmdTestURL + n, "MERGED", at, "2026-11-01T10:00:00Z", "0", "", "", at, "0", oid, heads}, "\t") + "\n"
	}
	datasetCmdTestWrite(t, fx+"/all.tsv", pr("2", "2026-11-03T10:00:00Z", oid, "part one\x01part two")+pr("1", "2026-11-02T10:00:00Z", "", "first"))
	datasetCmdTestWrite(t, p+"/.swarm/agents.tsv", "2026-11-01\tcode\ttwo\tclaude\topus\thigh\t-\n")
	frame := append(handoff(filepath.Join(root, "die"), ""), "SWARMDEV_PROJECT="+p, "SWARMDEV_BOARD="+p+"/docs",
		"SWARMDEV_AGENTS_LOG="+p+"/.swarm/agents.tsv", "SWARMDEV_EVENTS_LOG="+p+"/.swarm/events.tsv",
		"SWARMDEV_FINDINGS_LOG="+p+"/.swarm/findings.tsv", "SWARMDEV_SESSIONS_DIR="+p+"/.swarm/sessions",
		"SWARMDEV_CLAUDE_PROJECTS="+root+"/projects", "SWARMDEV_GH_CACHE=",
		"SWARMDEV_CFG_min_model=sonnet", "SWARMDEV_CFG_risky_effort=xhigh")
	got := runFixture(t, frame, "", "dataset")
	if got.code != 0 || !strings.HasPrefix(got.stdout, "wrote 1 stories to ") {
		t.Fatalf("dataset: code %d, stdout %q, stderr %q; want 0 and the wrote line", got.code, got.stdout, got.stderr)
	}
	var line struct {
		Slug    string
		Results struct {
			PR        string `json:"pr"`
			MergedAt  string `json:"merged_at"`
			DiffLines *int   `json:"diff_lines"`
		}
	}
	data, err := os.ReadFile(p + "/.swarm/dataset.jsonl")
	if err != nil || json.Unmarshal(data, &line) != nil {
		t.Fatalf("dataset.jsonl: %q, %v; want one JSON line", data, err)
	}
	if line.Slug != "two" || line.Results.PR != datasetCmdTestURL+"2" || line.Results.MergedAt != "2026-11-03T10:00:00Z" ||
		line.Results.DiffLines == nil || *line.Results.DiffLines != 7 {
		t.Errorf("dataset.jsonl's line %s; want two, PR #2 merged 2026-11-03T10:00:00Z, and its 7-line diff over both commits", data)
	}
	calls, err := os.ReadFile(fx + "/gh.log")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls), "pr list --head story/two --state all") || strings.Contains(string(calls), "--state merged") {
		t.Errorf("gh calls:\n%s\nwant outcomes' list of story two and no --state merged call", calls)
	}
}
