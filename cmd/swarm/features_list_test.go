package main

import (
	"bytes"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/policy"
)

// featuresListHLDEpics are the epics of the 0.30 and 0.31 HLD (2026-10-28), which has left the board: a
// feature one of them landed names a column of its section too.
var featuresListHLDEpics = strings.Fields("delivery-liveness lead-woken merge-safety telemetry-readers telemetry-writers review-rounds-end " +
	"reference-split machine-usable merge-mechanics flaky-tests deferred-700 board-loose-ends review-yield review-follows-head " +
	"reliable-runs stalls-and-effort doc-hotspot status-speed")

// featuresListExempt is the one such feature that names no column: lead-hand incidents over merged story
// PRs, which the lead reads by hand, as no section prints that count (lead decision 2026-10-30).
const featuresListExempt = "lead-woken incidents"

// featuresListMetric reads a metric that names a flow section, `flow <section>[: <column>]`: each name
// whole, so one that only starts like a real one is another name.
var featuresListMetric = regexp.MustCompile(`^flow ([^: ]+)(?:: ([^ ,;]+))?`)

// featuresListColumn is a header's column name.
var featuresListColumn = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// featuresListRow is one row of docs/features.tsv.
type featuresListRow struct{ feature, landed, metric, baseline, uses string }

// featuresListRead is this checkout's docs/features.tsv, without its header.
func featuresListRead(t *testing.T) []featuresListRow {
	t.Helper()
	data, err := os.ReadFile(tellRepo(t) + "/docs/features.tsv")
	tellMust(t, err)
	var rows []featuresListRow
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")[1:] {
		f := strings.Split(line, "\t")
		if len(f) != 5 {
			t.Fatalf("docs/features.tsv: the row %q has %d fields, want 5", line, len(f))
		}
		rows = append(rows, featuresListRow{f[0], f[1], f[2], f[3], f[4]})
	}
	return rows
}

// featuresListFlow is flow's stdout over a project with files, in this process: its frame built as main
// builds it, a gh that fails first on PATH, and every section this checkout has a marker for. flow sets
// what its sections read in the process's environment, which is put back when t ends.
func featuresListFlow(t *testing.T, files map[string]string) string {
	t.Helper()
	saved := os.Environ()
	t.Cleanup(func() {
		os.Clearenv()
		for _, kv := range saved {
			k, v, _ := strings.Cut(kv, "=")
			_ = os.Setenv(k, v)
		}
	})
	root := movedReportsRoot(t)
	proj := root + "/proj"
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", "#!/bin/sh\nexit 1\n")
	files[".claude/swarm/config"] = ""
	for name, body := range files {
		tellWrite(t, proj+"/"+name, body)
	}
	for k, v := range map[string]string{"PATH": root + "/bin:" + os.Getenv("PATH"), "TMPDIR": root, reportBudgetEnv: reportBudgetOff,
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CEILING_DIRECTORIES": root,
		"HERDR_ENV": "", "SWARM_FEATURES": "", "SWARM_FLOW_SECTIONS": ""} {
		tellMust(t, os.Setenv(k, v))
	}
	movedReportsGit(t, proj, "init", "-q")
	var stdout, stderr bytes.Buffer
	c := &call{stdout: &stdout, stderr: &stderr, store: store.Files{},
		frame: readFrame(mainEnv(root, envHome+"="+tellRepo(t), "SWARM_PROJECT="+proj))}
	if code := mainFrame(entries, []string{"flow"}, c); code != 0 {
		t.Fatalf("no frame for flow: exit %d, %s", code, stderr.String())
	}
	if code := flowCmd(c); code != 0 {
		t.Errorf("flow exited %d; stderr %q, stdout:\n%s", code, stderr.String(), stdout.String())
	}
	return stdout.String()
}

// featuresListWrong is a line for each of rows whose metric names a flow section that did not run clean in
// out, flow's output, or, when an epic of featuresListHLDEpics landed it, no column that section printed.
// A section ran clean when out holds its heading and no `error: <section>:` line under it. Its columns are
// the names in its header lines: lines of lowercase names alone, two or more, or one after a blank line
// or the heading.
func featuresListWrong(rows []featuresListRow, out string) []string {
	ran, columns := map[string]bool{}, map[string][]string{}
	section, blank := "", false
	for _, line := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(line, "## "); ok {
			section, blank, ran[name] = name, true, true
			continue
		}
		if strings.HasPrefix(line, "error: "+section+":") {
			ran[section] = false
		}
		names := strings.Split(line, "\t")
		if (len(names) > 1 || blank) && !slices.ContainsFunc(names, func(n string) bool { return !featuresListColumn.MatchString(n) }) {
			columns[section] = append(columns[section], names...)
		}
		blank = line == ""
	}
	var wrong []string
	for _, r := range rows {
		m := featuresListMetric.FindStringSubmatch(r.metric)
		switch {
		case m == nil:
		case !ran[m[1]]:
			wrong = append(wrong, r.feature+": flow "+m[1]+" did not run clean")
		case !slices.Contains(featuresListHLDEpics, r.landed) || r.feature == featuresListExempt:
		case m[2] == "":
			wrong = append(wrong, r.feature+": flow "+m[1]+" names no column")
		case !slices.Contains(columns[m[1]], m[2]):
			wrong = append(wrong, r.feature+": flow "+m[1]+" prints no column "+m[2])
		}
	}
	return wrong
}

// featuresListWrong's own rules, over a flow whose section bad failed: a section that failed or is not
// there fails any row, a column that is missing, misnamed or only starts like a real one fails a row of
// the HLD's epics, and `flow:`, a metric without flow and the exempt feature pass.
func TestFeaturesListWrong(t *testing.T) {
	const out = "## good\nday\tp90_min\n2026-10-01\t3\n\nover_30\n2\n\n## bad\nday\tkind\nerror: bad: exit 3\n"
	row := func(feature, landed, metric string) featuresListRow {
		return featuresListRow{feature: feature, landed: landed, metric: metric}
	}
	got := featuresListWrong([]featuresListRow{
		row("no section", "2020-01-01", "flow gone"), row("failed", "2020-01-01", "flow bad: kind"), row("prefix", "2020-01-01", "flow good-v2: p90_min"),
		row("no column", "lead-woken", "flow good"), row("other column", "lead-woken", "flow good: p90_minX"), row("a cell", "lead-woken", "flow good: 3"),
		row("column", "lead-woken", "flow good: p90_min, the bar"), row("lone column", "lead-woken", "flow good: over_30"),
		row("not the HLD's", "2020-01-01", "flow good: x"), row("all of flow", "lead-woken", "flow: builders_mean"),
		row("outcomes", "lead-woken", "outcomes: rework"), row(featuresListExempt, "lead-woken", "flow good: x"),
	}, out)
	want := []string{"no section: flow gone did not run clean", "failed: flow bad did not run clean", "prefix: flow good-v2 did not run clean",
		"no column: flow good names no column", "other column: flow good prints no column p90_minX", "a cell: flow good prints no column 3"}
	if !slices.Equal(got, want) {
		t.Errorf("wrong rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Every row of docs/features.tsv has a metric, a baseline (a value, or unavailable: and why), uses of a
// form flow counts, a role internal/policy knows, and a landed date or epic: never a #PR, which the
// installed plugin, no git checkout, could not date. The events of the 0.30 release each have a row, the
// two settings flow measures read their effects, and the 0.30 HLD's Goal 11 rows read their columns.
func TestFeaturesListRows(t *testing.T) {
	rows := featuresListRead(t)
	if len(rows) < 40 {
		t.Errorf("docs/features.tsv has %d rows, want 40 or more", len(rows))
	}
	epic, use := regexp.MustCompile(`^[a-z][a-z0-9_-]*$`), regexp.MustCompile(`^(event|role|agent|reviewer|effect):.`)
	var uses []string
	for _, r := range rows {
		if strings.TrimSpace(r.metric) == "" || strings.TrimSpace(r.uses) == "" || strings.TrimSpace(r.baseline) == "" {
			t.Errorf("%s: an empty metric, baseline or uses", r.feature)
		}
		if strings.HasPrefix(r.baseline, "unavailable") && !strings.HasPrefix(r.baseline, "unavailable: ") {
			t.Errorf("%s: the baseline %q does not say why it is unavailable", r.feature, r.baseline)
		}
		if _, err := time.Parse(time.DateOnly, r.landed); err != nil && !epic.MatchString(r.landed) {
			t.Errorf("%s: landed %q is no date or epic", r.feature, r.landed)
		}
		if strings.HasPrefix(r.uses, "unlogged:") {
			continue
		}
		for _, u := range strings.Fields(r.uses) {
			uses = append(uses, u)
			if !use.MatchString(u) {
				t.Errorf("%s: the use %q is of no known form", r.feature, u)
			}
			if role, ok := strings.CutPrefix(u, "role:"); ok && !slices.Contains(policy.Roles(), role) {
				t.Errorf("%s: internal/policy knows no role %q", r.feature, role)
			}
		}
	}
	for feature, want := range map[string]featuresListRow{"stall_minutes": {uses: "effect:stall"}, "goal": {uses: "effect:goal"},
		"review pane close": {metric: "flow panes: over_30,"}, "test-file timeouts": {metric: "flow test_runs: timeouts,"}} {
		if !slices.ContainsFunc(rows, func(r featuresListRow) bool {
			return r.feature == feature && strings.HasPrefix(r.metric, want.metric) && (want.uses == "" || r.uses == want.uses)
		}) {
			t.Errorf("no row %q with the metric %q and the uses %q", feature, want.metric, want.uses)
		}
	}
	for _, u := range []string{"event:pr-opened", "event:first-green", "event:review-finished"} {
		if !slices.Contains(uses, u) {
			t.Errorf("no feature's uses name %s", u)
		}
	}
}

// Each metric that names a flow section names one that runs clean over a small project, and a column it
// prints for a row of the 0.30 and 0.31 HLD's epics (featuresListWrong). The logs give each such section
// a row, as some print a header only over rows. flow's features section reads the project's own
// docs/features.tsv, of one feature, and never the plugin's, this checkout's.
func TestFeaturesListMetricsNameSections(t *testing.T) {
	rows := featuresListRead(t)
	event := func(at, command, target, outcome string) string {
		return "2026-10-01T" + at + "Z\t" + command + "\t" + target + "\tw1:p0\t" + outcome + "\n"
	}
	logs := map[string]string{
		".swarm/agents.tsv":   "2026-10-01\tcode\ts-a\tclaude\topus\thigh\tk1\n",
		".swarm/findings.tsv": "",
		"docs/features.tsv":   "feature\tlanded\tmetric\tbaseline\tuses\nown\t2026-01-01\tflow: builds\t0\tevent:story\n",
		".swarm/events.tsv": event("07:00:00", "story", "s-a", "ok") + event("07:10:00", "review-agent", "s-a", "ok") +
			event("07:20:00", "review", "s-a", "ok (https://github.com/o/r/pull/1)") + event("07:21:00", "merge", "s-a", "ok") +
			event("08:00:00", "review-finished", "s-c", "ok") + event("08:01:00", "review", "s-c", "ok (https://github.com/o/r/pull/2)") +
			event("08:10:00", "pane-closed", "review-s-c", "ok ~~ pane=w1:p2 slug=s-c role=review") +
			event("09:00:00", "tell:nudge", "ghost", "could not reach ghost: no agent this project started holds the name ~~ state=none") +
			event("10:00:00", "review-agent", "s-b", "review-agent: review-s-b did not start (its pane w1-3 is closed)") +
			event("11:00:00", "reap", "tests/a_test.sh", "TIMEOUT after 600s ~~ slug=s-a role=builder version=0.30.1"),
		".swarm/test-runs.tsv": "2026-10-01T09:00:00Z\t2026-10-01T09:10:00Z\t600\t4\tall\tmain\t1.00\t10\t0\t0\t123\n",
	}
	out := featuresListFlow(t, logs)
	for _, w := range featuresListWrong(rows, out) {
		t.Errorf("docs/features.tsv: %s", w)
	}
	for _, r := range rows {
		if r.feature != featuresListExempt {
			continue
		}
		r.feature = "not exempt"
		if len(featuresListWrong([]featuresListRow{r}, out)) == 0 {
			t.Errorf("%s: its metric %q passes with no exemption, so drop featuresListExempt", featuresListExempt, r.metric)
		}
	}
	_, features, _ := strings.Cut(out, "\n## features\n")
	features, _, _ = strings.Cut(features, "\n\n")
	if want := "feature\tuses\tmetric\tbaseline\tverdict\nown\t0\tflow: builds\t0\tdelete?"; features != want {
		t.Errorf("flow's features section prints:\n%s\nwant the project's own list:\n%s", features, want)
	}
}
