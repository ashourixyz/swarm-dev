package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// reportBudgetStubBody is a gh that logs each call, its arguments joined by spaces and each newline in
// them a space, as one line of $GH_LOG. For `api rate_limit` it prints the file rate beside it, and
// exits with the number in the file rate-exit when there is one, else 0; every other call fails.
const reportBudgetStubBody = `#!/bin/sh
d="$(dirname "$0")"
printf '%s' "$*" | tr '\n' ' ' >> "$GH_LOG"
echo >> "$GH_LOG"
if [ "$*" = "api rate_limit" ]; then
  cat "$d/rate"
  [ -f "$d/rate-exit" ] && { echo "no answer" >&2; exit "$(cat "$d/rate-exit")"; }
  exit 0
fi
echo "gh: the stub answers only api rate_limit" >&2
exit 1
`

// The test's answers, written out here, not taken from internal/ghrate: a budget's limit, a low and a
// high remaining, and a reset (2026-12-13 12:00 UTC).
const (
	reportBudgetLimit = 5000
	reportBudgetLow   = 1000
	reportBudgetHigh  = 2500
	reportBudgetReset = 1797163200
)

// reportBudgetSlug is the one story agents.tsv records, so the outcomes run asks gh for its PRs.
const reportBudgetSlug = "budget-story"

// reportBudgetRate is a rate_limit answer with graphql and core at those remaining of the limit.
func reportBudgetRate(graphql, core int) string {
	one := func(n int) string {
		return `{"limit":` + strconv.Itoa(reportBudgetLimit) + `,"remaining":` + strconv.Itoa(n) +
			`,"reset":` + strconv.Itoa(reportBudgetReset) + `}`
	}
	return `{"resources":{"core":` + one(core) + `,"graphql":` + one(graphql) + `}}`
}

// reportBudgetWorld is a project the five reports run over, and the stub gh they run.
type reportBudgetWorld struct {
	root, proj, stub, log string
	env                   []string
}

// reportBudgetSetup makes a project at <root>/proj: a git repo with a GitHub origin and the tag
// v0.1.0, whose agents.tsv records one build, and a plugin root whose one flow section is the gh probe
// (section_test.go). The stub gh goes first on PATH. git and HOME read nothing of the user's.
func reportBudgetSetup(t *testing.T) reportBudgetWorld {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	w := reportBudgetWorld{root: root, proj: filepath.Join(root, "proj"), stub: filepath.Join(root, "stub"),
		log: filepath.Join(root, "gh.log")}
	home := filepath.Join(root, "plugin")
	for _, d := range []string{w.proj + "/.swarm", w.proj + "/docs/stories", w.stub, root + "/tmp", root + "/home",
		root + "/memory", root + "/claude", home + "/bin/sections/retro", home + "/bin/sections/flow"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		w.proj + "/.swarm/agents.tsv":                     "2026-12-01\tbuilder\t" + reportBudgetSlug + "\tclaude\topus\thigh\tsession-1\n",
		home + "/bin/sections/flow/" + sectionGHProbeName: "",
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, w.stub+"/gh", reportBudgetStubBody)
	baseGit(t, w.proj, "init", "-q", "-b", "main")
	baseGit(t, w.proj, "remote", "add", "origin", "https://github.com/o/r.git")
	baseGit(t, w.proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "one")
	baseGit(t, w.proj, "tag", "v0.1.0")
	w.env = []string{"PATH=" + w.stub + string(os.PathListSeparator) + os.Getenv("PATH"), "GH_LOG=" + w.log,
		"HOME=" + root + "/home", envClaudeConfig + "=" + root + "/claude", envProjectsDir + "=" + root + "/claude/projects",
		"TMPDIR=" + root + "/tmp", "HERDR_ENV=", "SWARM_FLOW_SECTIONS=" + sectionGHProbeName, "GIT_CEILING_DIRECTORIES=" + root,
		"SWARMDEV_HOME=" + home, "SWARMDEV_PROJECT=" + w.proj, "SWARMDEV_BOARD=" + w.proj + "/docs",
		"SWARMDEV_AGENTS_LOG=" + w.proj + "/.swarm/agents.tsv", "SWARMDEV_EVENTS_LOG=" + w.proj + "/.swarm/events.tsv",
		"SWARMDEV_FINDINGS_LOG=" + w.proj + "/.swarm/findings.tsv", "SWARMDEV_SESSIONS_DIR=" + w.proj + "/.swarm/sessions",
		"SWARMDEV_CLAUDE_PROJECTS=" + root + "/claude/projects", "SWARMDEV_BUILDER_ROLES=builder",
		"SWARMDEV_FINDING_REVIEWERS=codex lead",
		"SWARMDEV_BACKLOG_CONDUCTOR=conduct-backlog-proj", "SWARMDEV_GH_CACHE=",
		"SWARMDEV_CFG_" + policyMinModelKey + "=sonnet", "SWARMDEV_CFG_" + policyRiskyKey + "=xhigh"}
	return w
}

// answer sets what the stub prints for api rate_limit, and its exit code (0 for none).
func (w reportBudgetWorld) answer(t *testing.T, body string, exit int) {
	t.Helper()
	if err := os.WriteFile(w.stub+"/rate", []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(w.stub + "/rate-exit"); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if exit != 0 {
		if err := os.WriteFile(w.stub+"/rate-exit", []byte(strconv.Itoa(exit)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// calls is the stub's log since the last call, and empties it.
func (w reportBudgetWorld) calls(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(w.log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Remove(w.log); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// reportBudgetEntries are the five reports: each one's arguments, its failure code, and how a run that
// got past the budget shows it. The codes are written out here, not taken from the entries.
var reportBudgetEntries = []struct {
	name string
	args []string
	code int
	// ran says why the run did not go past the budget check, or "" when it did.
	ran func(w reportBudgetWorld, calls []string, stdout string) string
}{
	{"flow", []string{"flow"}, 1, reportBudgetCalled("api " + sectionGHProbeCall)},
	{"outcomes", []string{"outcomes"}, 1, reportBudgetCalled("pr list --head story/" + reportBudgetSlug)},
	{"dataset", []string{"dataset"}, 1, reportBudgetCalled("pr list --head story/" + reportBudgetSlug)},
	{"optimise", []string{"optimise"}, 1, reportBudgetCalled("repo view o/r --json defaultBranchRef")},
	// retro makes no gh call of its own: its report's head line is the sign that it ran.
	{"retro", []string{"retro", "--since", "v0.1.0"}, 1, func(_ reportBudgetWorld, _ []string, stdout string) string {
		if !strings.HasPrefix(stdout, "retro since v0.1.0: from ") {
			return "its stdout does not start with the report's head"
		}
		return ""
	}},
}

// reportBudgetCalled is a ran that looks for a call that starts with prefix in the stub's log.
func reportBudgetCalled(prefix string) func(reportBudgetWorld, []string, string) string {
	return func(_ reportBudgetWorld, calls []string, _ string) string {
		for _, c := range calls {
			if strings.HasPrefix(c, prefix) {
				return ""
			}
		}
		return "the stub saw no " + prefix
	}
}

// If any of the five reports stops reading GitHub's budget first, runs on with a budget under half or
// one it cannot read, makes another gh call after a refusal, exits 0 on one, refuses a budget at half,
// or reads the budget with SWARMDEV_REPORT_BUDGET=off, this goes red.
func TestReportBudgetRefusesBelowHalf(t *testing.T) {
	w := reportBudgetSetup(t)
	refusals := []struct {
		name, body string
		exit       int
		line       string // what the line says after "swarm: <entry>: "
	}{
		{"GraphQL low", reportBudgetRate(reportBudgetLow, reportBudgetHigh), 0,
			"GitHub's GraphQL budget is under half, 1000 of 5000 left, and resets at 12:00 UTC (2026-12-13T12:00:00Z)."},
		{"REST low", reportBudgetRate(reportBudgetHigh, reportBudgetLow), 0,
			"GitHub's REST budget is under half, 1000 of 5000 left, and resets at 12:00 UTC (2026-12-13T12:00:00Z)."},
		{"unread", "", 1, "GitHub's budget could not be read (gh: no answer)."},
	}
	for _, e := range reportBudgetEntries {
		for _, r := range refusals {
			w.answer(t, r.body, r.exit)
			code, stdout, stderr := runMain(t, w.env, "", e.args...)
			want := "swarm: " + e.name + ": " + r.line + " " + e.name + " did not run"
			if calls := w.calls(t); code != e.code || stdout != "" || !strings.HasPrefix(stderr, want) ||
				strings.Join(calls, "|") != "api rate_limit" {
				t.Errorf("%s, %s: exit %d, stdout %q, stderr %q, gh calls %q; want %d, nothing, a line starting %q, and api rate_limit alone",
					e.name, r.name, code, stdout, stderr, calls, e.code, want)
			}
		}
		w.answer(t, reportBudgetRate(reportBudgetHigh, reportBudgetHigh), 0)
		_, stdout, stderr := runMain(t, w.env, "", e.args...)
		calls := w.calls(t)
		if why := e.ran(w, calls, stdout); why != "" || len(calls) == 0 || calls[0] != "api rate_limit" {
			t.Errorf("%s, both at half: gh calls %q, stdout %q, stderr %q; want api rate_limit first and the run to go on (%s)",
				e.name, calls, stdout, stderr, why)
		}
		w.answer(t, reportBudgetRate(reportBudgetLow, reportBudgetLow), 0)
		_, stdout, stderr = runMain(t, append(w.env, reportBudgetEnv+"="+reportBudgetOff), "", e.args...)
		calls = w.calls(t)
		if why := e.ran(w, calls, stdout); why != "" || strings.Contains("|"+strings.Join(calls, "|")+"|", "|api rate_limit|") {
			t.Errorf("%s, %s=off: gh calls %q, stdout %q, stderr %q; want no api rate_limit and the run to go on (%s)",
				e.name, reportBudgetEnv, calls, stdout, stderr, why)
		}
	}
}

// If flow or dataset reads the budget a second time for the outcomes they run in-process, or that run
// stops happening, this goes red: each run makes one api rate_limit call, and outcomes' PR read.
func TestReportBudgetReadOnce(t *testing.T) {
	w := reportBudgetSetup(t)
	w.answer(t, reportBudgetRate(reportBudgetHigh, reportBudgetHigh), 0)
	for _, name := range []string{"flow", "dataset"} {
		_, _, stderr := runMain(t, w.env, "", name)
		reads, outcomes := 0, 0
		calls := w.calls(t)
		for _, c := range calls {
			if c == "api rate_limit" {
				reads++
			}
			if strings.HasPrefix(c, "pr list --head story/"+reportBudgetSlug) {
				outcomes++
			}
		}
		if reads != 1 || outcomes != 1 {
			t.Errorf("%s: %d api rate_limit calls and %d outcomes PR reads (gh calls %q, stderr %q); want 1 of each",
				name, reads, outcomes, calls, stderr)
		}
	}
}
