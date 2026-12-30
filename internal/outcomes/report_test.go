package outcomes

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/outcomesjoin"
	"github.com/redscaresu/swarm-dev/internal/policy"
)

// reportTestNow is 2026-11-20T12:00:00Z, today for every case here, as SWARM_DASH_NOW takes it.
const reportTestNow = "1795176000"

// reportTestPR is the one PR of story/s1, merged.
const reportTestPR = "https://github.com/o/r/pull/1"

// reportTestCommit is the commit the fake git says deleted s1's story, so s1 is finished.
const reportTestCommit = "c0ffee"

// reportTestStory is s1's last version, as git show gives it.
const reportTestStory = "---\nkind: code\nrisk: low\nepic: e1\n---\n\n# s1\n"

// reportRepo is git with no repo behind it: s1's story file was deleted by reportTestCommit, and every
// other run prints nothing and exits 0.
type reportRepo struct{ iface.Repo }

func (reportRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	switch {
	case len(c.Args) > 1 && c.Args[0] == "log" && c.Args[len(c.Args)-1] == "stories/s1.md":
		return iface.GitResult{Stdout: reportTestCommit + "\n"}, nil
	case len(c.Args) == 2 && c.Args[0] == "show" && c.Args[1] == reportTestCommit+"^:./stories/s1.md":
		return iface.GitResult{Stdout: reportTestStory}, nil
	}
	return iface.GitResult{}, nil
}

// reportHost is gh: s1's one merged PR for its pr list, and that PR alone for rework's search. calls
// collects each run's folder and arguments.
type reportHost struct {
	dir   string
	calls *[]string
}

func (h reportHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, h.dir+": "+strings.Join(args, " "))
	if len(args) > 3 && args[2] == "--head" {
		line := strings.Join([]string{reportTestPR, "MERGED", "2026-11-02T15:00:00Z", "2026-11-02T12:00:00Z", "0",
			"2026-11-02T12:05:00Z/2026-11-02T12:35:00Z/SUCCESS", "2026-11-02T11:50:00Z", "2026-11-02T15:00:00Z", "0"}, "\t")
		return iface.GhResult{Stdout: []byte(line + "\n")}
	}
	return iface.GhResult{Stdout: []byte(`[{"url":"` + reportTestPR + `","mergedAt":"2026-11-02T15:00:00Z","title":"s1","body":"","files":[]}]` + "\n")}
}

// reportProject makes a project with a .git folder, an empty board, one build of s1 in agents.tsv
// and findings, and the ReportIn over it. The environment holds no reviewer list and no gh cache, so
// only ReportIn's can reach the join.
func reportProject(t *testing.T, findings string) (ReportIn, *[]string, string) {
	t.Helper()
	t.Setenv("SWARM_DASH_NOW", reportTestNow)
	for _, v := range []string{"SWARM_FINDING_REVIEWERS", "SWARM_GH_CACHE", "SWARM_GH_FRESH"} {
		t.Setenv(v, "")
		if err := os.Unsetenv(v); err != nil {
			t.Fatal(err)
		}
	}
	p := t.TempDir()
	for _, d := range []string{".git", "docs/stories", ".swarm"} {
		if err := os.MkdirAll(filepath.Join(p, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		".swarm/agents.tsv":   "2026-11-02\tcode\ts1\tclaude\topus\thigh\t-\n",
		".swarm/events.tsv":   "",
		".swarm/findings.tsv": findings,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(p, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	calls := &[]string{}
	in := ReportIn{
		Store: store.Files{}, Repo: reportRepo{},
		Host:  func(dir string) iface.CodeHost { return reportHost{dir: dir, calls: calls} },
		Board: p + "/docs", ProjectDir: p, ReposDir: filepath.Dir(p),
		AgentsLog: p + "/.swarm/agents.tsv", EventsLog: p + "/.swarm/events.tsv", FindingsLog: p + "/.swarm/findings.tsv",
		ClaudeProjects: p + "/projects", SessionsDir: p + "/.swarm/sessions",
		BuilderRoles: "code escalate", FindingReviewers: "lead",
		Policy:  policy.Settings{MinModel: "sonnet"},
		Backlog: func() (string, error) { return "conduct-backlog-x", nil },
		GHCache: p + "/.swarm/gh-cache", Loc: time.UTC, Stderr: &bytes.Buffer{},
	}
	return in, calls, p
}

// reportColumn is the value of column name in row, under header.
func reportColumn(t *testing.T, header, row, name string) string {
	t.Helper()
	h, f := strings.Split(header, "\t"), strings.Split(row, "\t")
	for i, n := range h {
		if n == name && i < len(f) {
			return f[i]
		}
	}
	t.Fatalf("no column %s in %q", name, row)
	return ""
}

// If Report reads the reviewer list or the gh cache's folder from the environment in place of the
// frame's (bash's FINDING_REVIEWERS and GH_CACHE, which binary_run hands over and no variable
// carries), the run fails with no reviewer list, counts no finding a "lead" reviewer fixed, or caches
// neither s1's finished PRs nor rework's merged list; and if GHCache empty does not turn both caches
// off, a file appears. Either way this goes red.
func TestReportReadsTheFrameNotTheEnvironment(t *testing.T) {
	in, calls, p := reportProject(t, "2026-11-02\tmissing-case\t"+reportTestPR+"\tuntested\tfixed\tlead\n")
	prs, merged := p+"/.swarm/outcomes-prs.tsv", p+"/.swarm/gh-cache/o--r/merged.json"

	off := in
	off.GHCache = ""
	if _, _, err := Report(off); err != nil {
		t.Fatalf("Report with GHCache empty: %v", err)
	}
	for _, f := range []string{prs, p + "/.swarm/gh-cache"} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("Report with GHCache empty wrote %s; want no cache", f)
		}
	}

	rows, block, err := Report(in)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(rows, "\n"), "\n")
	if len(lines) != 2 || lines[0] != outcomesjoin.Header() || block != "" {
		t.Fatalf("Report: rows %q, block %q; want the header and s1's row, and no block", rows, block)
	}
	if got := reportColumn(t, lines[0], lines[1], "findings_fixed"); got != "1" {
		t.Errorf("s1's findings_fixed is %q; want 1, the lead reviewer's row read through FindingReviewers", got)
	}
	if got, want := reportColumn(t, lines[0], lines[1], "kind"), "code"; got != want {
		t.Errorf("s1's kind is %q; want %q, read from its last version in git", got, want)
	}
	want := "s1\t2026-11-02/1\t" + reportTestPR + " MERGED"
	if got, err := os.ReadFile(prs); err != nil || !strings.HasPrefix(string(got), want) {
		t.Errorf("outcomes-prs.tsv: %q, %v; want a line starting %q", got, err, want)
	}
	if _, err := os.Stat(merged); err != nil {
		t.Errorf("rework's merged list was not cached under GHCache: %v", err)
	}
	// Each run asks gh for s1 in its repo, the project, and once for rework's search in the cwd; the
	// run with the cache on asks for s1 again, as nothing was cached the run before.
	if len(*calls) != 4 || !strings.HasPrefix((*calls)[0], p+": pr list --head story/s1 ") ||
		!strings.HasPrefix((*calls)[1], ": pr list -R o/r --state merged") {
		t.Errorf("gh calls: %q; want s1's pr list in %s, then rework's search in the cwd, twice", *calls, p)
	}
}

// If the recurring block comes back inside the rows, or loses the blank line that starts it, dataset
// and flow (which read the rows) and the printed report change: this goes red.
func TestReportGivesTheBlockApart(t *testing.T) {
	var findings strings.Builder
	for _, n := range []string{"1", "2", "3"} {
		findings.WriteString("2026-11-20\ttest-gap\to/r#" + n + "\tno test\tfixed\tlead\n")
	}
	in, _, _ := reportProject(t, findings.String())
	rows, block, err := Report(in)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if strings.Contains(rows, "\n\n") || !strings.HasPrefix(block, "\nrecurring\t") || !strings.Contains(block, "\ntest-gap\t3\t") || !strings.HasSuffix(block, "\n") {
		t.Errorf("Report: rows %q, block %q; want no blank line in the rows, and a block that starts with one and names test-gap on 3 PRs", rows, block)
	}
}

// If the arguments are read other than as bash's outcomes_report read them (none, an empty first one,
// or --since and a YYYY-MM-DD day, with any more ignored), or a stop's line changes, this goes red.
func TestReportStops(t *testing.T) {
	for _, c := range []struct {
		args  []string
		since string
		ok    bool
	}{
		{nil, "", true},
		{[]string{""}, "", true},
		{[]string{"", "stray"}, "", true},
		{[]string{"--since", "2026-11-01"}, "2026-11-01", true},
		{[]string{"--since", "2026-11-01", "more"}, "2026-11-01", true},
		{[]string{"--since"}, "", false},
		{[]string{"--since", "11/20/2026"}, "", false},
		{[]string{"--since", "2026-11-1"}, "", false},
		{[]string{"--since", "2026-11-01\n"}, "", false},
		{[]string{"stray"}, "", false},
	} {
		if since, ok := reportSince(c.args); since != c.since || ok != c.ok {
			t.Errorf("reportSince(%q) = %q, %v; want %q, %v", c.args, since, ok, c.since, c.ok)
		}
	}
	in, calls, p := reportProject(t, "")
	in.Args = []string{"stray"}
	if _, _, err := Report(in); err == nil || err.Error() != "usage: swarm.sh outcomes [--since YYYY-MM-DD]" {
		t.Errorf("Report(stray): %v; want the usage line", err)
	}
	in.Args = nil
	in.AgentsLog = p + "/.swarm/none.tsv"
	if _, _, err := Report(in); err == nil || err.Error() != "no agents recorded yet in "+in.AgentsLog {
		t.Errorf("Report with no agents.tsv: %v; want the line naming it", err)
	}
	if len(*calls) != 0 {
		t.Errorf("a stop before any read asked gh: %q", *calls)
	}
}

// If Report stops handing its Merged to Meta, dataset never gets the merged lines outcomes read:
// this goes red, as Merged gets nothing for s1, whose one PR merged.
func TestReportHandsMergedOn(t *testing.T) {
	in, _, _ := reportProject(t, "")
	got := map[string]string{}
	in.Merged = func(slug, lines string) { got[slug] = lines }
	if _, _, err := Report(in); err != nil {
		t.Fatalf("Report: %v", err)
	}
	// reportHost's answer has no merged columns, so the oid and headlines are empty.
	if want := reportTestPR + "\t2026-11-02T15:00:00Z\t\t"; len(got) != 1 || got["s1"] != want {
		t.Errorf("Merged got %q; want s1 alone with %q", got, want)
	}
}

// reportReworkHost is gh with a second story: s2's one PR, merged on 2026-11-12.
type reportReworkHost struct{ reportHost }

func (h reportReworkHost) Run(ctx context.Context, args ...string) iface.GhResult {
	r := h.reportHost.Run(ctx, args...)
	if len(args) > 3 && args[3] == "story/s2" {
		r.Stdout = []byte(strings.NewReplacer("/pull/1", "/pull/2", "2026-11-02", "2026-11-12").Replace(string(r.Stdout)))
	}
	return r
}

// If ReworkSince, flow's --since, stops bounding rework in place of outcomes' own --since, gh's search
// still starts at s1's merge, before the 7 days ReworkSince reaches back, and s1's rework is still
// judged: this goes red.
func TestReportReworkSince(t *testing.T) {
	for _, c := range []struct{ name, since, search, s1 string }{
		{"outcomes' own since", "", "merged:2026-11-02..2026-11-20", "0"},
		{"flow's since", "2026-11-17", "merged:2026-11-12..2026-11-20", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			in, calls, _ := reportProject(t, "")
			for path, text := range map[string]string{
				in.AgentsLog:                "2026-11-02\tcode\ts1\tclaude\topus\thigh\t-\n2026-11-12\tcode\ts2\tclaude\topus\thigh\t-\n",
				in.Board + "/stories/s2.md": reportTestStory,
			} {
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			in.Host = func(dir string) iface.CodeHost { return reportReworkHost{reportHost{dir: dir, calls: calls}} }
			in.Args, in.ReworkSince = []string{"--since", "2026-11-01"}, c.since
			rows, _, err := Report(in)
			if err != nil {
				t.Fatalf("Report: %v", err)
			}
			lines := strings.Split(rows, "\n")
			if got := reportColumn(t, lines[0], lines[1], "rework"); got != c.s1 {
				t.Errorf("s1's rework is %q; want %q", got, c.s1)
			}
			if last := (*calls)[len(*calls)-1]; !strings.HasSuffix(last, " --search "+c.search) {
				t.Errorf("the last gh call is %q; want rework's search, %s", last, c.search)
			}
		})
	}
}
