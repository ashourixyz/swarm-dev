package outcomesjoin

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// joinNow pins the clock to 2026-11-20T12:00:00Z, a Friday 05:00 in testZone, so today is 2026-11-20
// and a merge on 2026-11-02 has had its ReworkDays.
const joinNow = "1795176000"

// joinReviewers is the SWARM_FINDING_REVIEWERS the cases run with.
const joinReviewers = "codex fallback code-review"

// joinHeader is the header outcomes_join.py prints, written out here so a column moved in join.go goes red.
const joinHeader = "date\tslug\tkind\trisk\trole\tmodel\teffort\tcost_usd\ttokens\ttells_findings\ttells_nudge\ttells_resume\tcloses\tfindings_fixed\tpr\tpr_state\tattempts\tstarted\ttokens_input\ttokens_cache_write\ttokens_cache_read\ttokens_output\tclose_cause\tescalate_at\tdialog_at\tdialog\tescalated_at\treset_at\tdrop_at\tepic\tmerged_at\tstory_merged\tfindings_declined\tfindings_fixed_by\tfindings_declined_by\tpr_created_at\tstart_to_pr_min\tpr_to_merge_min\tmain_merges\tsubagent_cost_usd\tsubagent_cost_by_model\tsubagent_tokens\tbuilding_min\tci_min\treview_wait_min\tfixing_min\tmerge_wait_min\trework\theld_min\tready_wait_min\tgreen_to_review_min\treview_wait_spans"

// The PRs the cases name.
const (
	joinPR1 = "https://github.com/o/r/pull/1"
	joinPR2 = "https://github.com/o/r/pull/2"
)

// noGit is a Repo where every git call fails as git does outside a repository, as the cases' board
// is no git checkout: the board log is empty and no kind has a check story.
type noGit struct{}

func (noGit) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{Code: 128, Stderr: "fatal: not a git repository\n"}, nil
}

func (noGit) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	panic("the join ran a signer")
}

func (noGit) LookPath(string) (string, error) { panic("the join looked a program up") }

func (noGit) Probe(iface.Probe, time.Duration) (bool, error) { panic("the join ran a probe") }

// joinRow is one outcomes_rows row of rowCols columns: a build of slug on day, its attempts, pulls
// (the PRs its log names, or -), its start and its review and tell:findings times.
func joinRow(day, slug, attempts, pulls, started, times string) string {
	return strings.Join([]string{day, slug, "code", "opus", "high", "0.10", "100", "1", "0", "0", "0", attempts, pulls,
		started, "1", "2", "3", "4", "", "", "", "", "", "", "", "0.00", "", "0", times}, "\t")
}

// joinPR is one PR of a meta line: its eight fields, space-separated.
func joinPR(fields ...string) string { return strings.Join(fields, " ") }

// joinLines is lines, each ending in \n.
func joinLines(lines ...string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// joinCase is one run of the join: what bash hands it, the findings and events files' lines, and
// what outcomes_join.py printed over the same inputs.
type joinCase struct {
	name             string
	meta, rows       string
	findings, events string
	wantOut, wantErr string
	wantCalls        string
}

// The PR of the merged case, and its meta.
var (
	mergedPR = joinPR(joinPR1, "MERGED", "2026-11-02T15:00:00Z", "2026-11-02T12:00:00Z", "1",
		"2026-11-02T12:05:00Z/2026-11-02T12:35:00Z/SUCCESS", "2026-11-02T13:30:00Z", "2026-11-02T15:00:00Z")
	openPR = joinPR(joinPR1, "OPEN", "", "2026-11-02T12:00:00Z", "0", "", "", "")
	// closedPR is the PR of a build a retry took over.
	closedPR = joinPR(joinPR1, "CLOSED", "", "2026-11-01T12:00:00Z", "0", "", "", "2026-11-01T15:00:00Z")
)

// joinCases are the cases; each want is what outcomes_join.py printed over its inputs, the PR shows
// the run. The last column, review_wait_spans, came after the port: no Python printed it, and its
// values were checked by hand, as was the whole want of the case that says so.
var joinCases = []joinCase{
	{
		// Only a line of six fields is meta: s2's line has seven and s3's five, so both rows have no
		// kind, risk, epic or story_merged, and pr_of finds no PR for them.
		name:    "meta lines of six fields",
		wantOut: joinLines(joinHeader, "2026-11-02\ts1\tcode\tlow\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t0\thttps://github.com/o/r/pull/1\tOPEN\t1\t2026-11-02T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\te1\t\tfalse\t0\t\t\t2026-11-02T12:00:00Z\t120\t\t0\t0.00\t\t0\t\t\t\t\t\t\t\t\t\t", "2026-11-02\ts2\t\t\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t0\t\t\t1\t2026-11-02T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\t\t\t\t0\t\t\t\t\t\t\t0.00\t\t0\t\t\t\t\t\t\t\t\t\t", "2026-11-02\ts3\t\t\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t0\t\t\t1\t2026-11-02T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\t\t\t\t0\t\t\t\t\t\t\t0.00\t\t0\t\t\t\t\t\t\t\t\t\t"),
		meta:    joinLines("s1\tcode\tlow\t"+openPR+"\te1\t1", "s2\tdocs\thigh\t"+openPR+"\te2\t1\textra", "s3\tchore\t\t"+openPR+"\te3"),
		rows: joinLines(joinRow("2026-11-02", "s1", "1", "-", "2026-11-02T10:00:00Z", ""),
			joinRow("2026-11-02", "s2", "1", "-", "2026-11-02T10:00:00Z", ""),
			joinRow("2026-11-02", "s3", "1", "-", "2026-11-02T10:00:00Z", "")),
	},
	{
		// A row of 28 or 30 columns, or a short one, is skipped with a line that quotes its first 80
		// characters; the row of 29 still prints.
		name:    "the width check",
		wantOut: joinLines(joinHeader, "2026-11-02\ts1\tcode\tlow\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t0\thttps://github.com/o/r/pull/1\tOPEN\t1\t2026-11-02T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\te1\t\tfalse\t0\t\t\t2026-11-02T12:00:00Z\t120\t\t0\t0.00\t\t0\t\t\t\t\t\t\t\t\t\t"),
		wantErr: joinLines("outcomes: skipped a row of 28 columns, not 29: '2026-11-02\\ts1\\tcode\\topus\\thigh\\t0.10\\t100\\t1\\t0\\t0\\t0\\t1\\t-\\t2026-11-02T10:00:00Z\\t1\\t2\\t3\\t4\\t\\t'", "outcomes: skipped a row of 30 columns, not 29: '2026-11-02\\ts1\\tcode\\topus\\thigh\\t0.10\\t100\\t1\\t0\\t0\\t0\\t1\\t-\\t2026-11-02T10:00:00Z\\t1\\t2\\t3\\t4\\t\\t'", "outcomes: skipped a row of 2 columns, not 29: '2026-11-03\\tit\\'s a \"cwd\" é'"),
		meta:    joinLines("s1\tcode\tlow\t" + openPR + "\te1\t1"),
		rows: joinLines(joinRow("2026-11-02", "s1", "1", "-", "2026-11-02T10:00:00Z", ""),
			strings.TrimSuffix(joinRow("2026-11-02", "s1", "1", "-", "2026-11-02T10:00:00Z", ""), "\t"),
			joinRow("2026-11-02", "s1", "1", "-", "2026-11-02T10:00:00Z", "")+"\textra",
			"2026-11-03\tit's a \"cwd\" é"),
	},
	{
		// A finding goes to the latest build on its PR that started on or before its day: none before
		// both, the first between them, the second on its own day and after; o/r#1 is the same PR.
		name:    "each finding to the latest build on its PR",
		wantOut: joinLines(joinHeader, "2026-11-02\ts1\tcode\t\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t1\thttps://github.com/o/r/pull/1\tOPEN\t1\t2026-11-02T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\te1\t\tfalse\t0\tcodex:1\t\t2026-11-02T12:00:00Z\t120\t\t0\t0.00\t\t0\t\t\t\t\t\t\t\t\t\t", "2026-11-05\ts1\tcode\t\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t2\thttps://github.com/o/r/pull/1\tOPEN\t2\t2026-11-05T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\te1\t\tfalse\t1\tcode-review:1 codex:1\tfallback:1\t2026-11-02T12:00:00Z\t\t\t0\t0.00\t\t0\t\t\t\t\t\t\t\t\t\t", "2026-11-01\ts2\t\t\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t0\t\t\t1\t2026-11-01T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\t\t\t\t0\t\t\t\t\t\t\t0.00\t\t0\t\t\t\t\t\t\t\t\t\t"),
		meta:    joinLines("s1\tcode\t\t" + openPR + "\te1\t1"),
		rows: joinLines(joinRow("2026-11-02", "s1", "1", joinPR1, "2026-11-02T10:00:00Z", ""),
			joinRow("2026-11-05", "s1", "2", joinPR1, "2026-11-05T10:00:00Z", ""),
			joinRow("2026-11-01", "s2", "1", joinPR2, "2026-11-01T10:00:00Z", "")),
		findings: joinLines("2026-11-01\tmissing-case\t"+joinPR1+"\tbefore both\tfixed\tcodex",
			"2026-11-03\tmissing-case\t"+joinPR1+"\tbetween\tfixed\tcodex",
			"2026-11-05\tmissing-case\t"+joinPR1+"\ton the second's day\tfixed\tcodex",
			"2026-11-06\tnit\to/r#1\tafter\tdeclined\tfallback",
			"2026-11-06\tregression\t"+joinPR1+"\tafter\tfixed\tcode-review"),
	},
	{
		// A merged build: its merged_at, the minutes to the PR and to the merge, its phases, rework 0
		// once its ReworkDays passed with no fix, held and ready_wait from the conduct and unblock
		// lines, green_to_review to the review round after its green, and review_wait_spans: the PR's
		// creation to the CI run, the run to the tell, and the fix's commit to the review.
		name:    "the header and a merged row",
		wantOut: joinLines(joinHeader, "2026-11-02\ts1\tcode\thigh\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t0\thttps://github.com/o/r/pull/1\tMERGED\t1\t2026-11-02T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\te1\t2026-11-02T15:00:00Z\ttrue\t0\t\t\t2026-11-02T12:00:00Z\t120\t180\t1\t0.00\t\t0\t120\t30\t60\t30\t60\t0\t30\t30\t5\t120-125;155-180;210-240"),
		meta:    joinLines("s1\tcode\thigh\t" + mergedPR + "\te1\t1"),
		rows: joinLines(joinRow("2026-11-02", "s1", "1", joinPR1, "2026-11-02T10:00:00Z",
			"tell:findings=2026-11-02T13:00:00Z review=2026-11-02T14:00:00Z")),
		events: joinLines("2026-11-02T09:00:00Z\tconduct\te1\tw:1\tok", "2026-11-02T09:30:00Z\tunblock\ts1\tw:1\tok",
			"2026-11-02T12:40:00Z\treview-agent\ts1\tw:1\tok"),
		wantCalls: "[pr][list][-R][o/r][--state][merged][--limit][1000][--json][url,mergedAt,title,body,files][--search][merged:2026-11-02..2026-11-10]\n",
	},
	{
		// Checked by hand, as no Python run is kept: s1's first build has the CLOSED PR, so no merged_at,
		// and its retry the MERGED one, and story_merged is true on both. s2's only PR is CLOSED: false.
		name: "story_merged by slug, merged_at by build",
		wantOut: joinLines(joinHeader, "2026-11-01\ts1\tcode\t\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t0\thttps://github.com/o/r/pull/1\tCLOSED\t1\t2026-11-01T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\te1\t\ttrue\t0\t\t\t2026-11-01T12:00:00Z\t120\t\t0\t0.00\t\t0\t\t\t\t\t\t\t\t\t\t",
			"2026-11-02\ts1\tcode\t\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t0\thttps://github.com/o/r/pull/2\tMERGED\t2\t2026-11-02T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\te1\t2026-11-02T15:00:00Z\ttrue\t0\t\t\t2026-11-02T12:00:00Z\t120\t180\t1\t0.00\t\t0\t120\t30\t150\t0\t0\t0\t\t\t\t120-125;155-300",
			"2026-11-01\ts2\tcode\t\tcode\topus\thigh\t0.10\t100\t1\t0\t0\t0\t0\thttps://github.com/o/r/pull/1\tCLOSED\t1\t2026-11-01T10:00:00Z\t1\t2\t3\t4\t\t\t\t\t\t\t\te1\t\tfalse\t0\t\t\t2026-11-01T12:00:00Z\t120\t\t0\t0.00\t\t0\t\t\t\t\t\t\t\t\t\t"),
		meta: joinLines("s1\tcode\t\t"+closedPR+","+strings.Replace(mergedPR, joinPR1, joinPR2, 1)+"\te1\t1", "s2\tcode\t\t"+closedPR+"\te1\t1"),
		rows: joinLines(joinRow("2026-11-01", "s1", "1", joinPR1, "2026-11-01T10:00:00Z", ""),
			joinRow("2026-11-02", "s1", "2", joinPR2, "2026-11-02T10:00:00Z", ""),
			joinRow("2026-11-01", "s2", "1", joinPR1, "2026-11-01T10:00:00Z", "")),
		wantCalls: "[pr][list][-R][o/r][--state][merged][--limit][1000][--json][url,mergedAt,title,body,files][--search][merged:2026-11-02..2026-11-10]\n",
	},
	{
		// test-gap is fixed on three PRs today, so the block follows the rows after a blank line;
		// nit, on two, is no recurring kind.
		name:    "the recurring block after a blank line",
		wantOut: joinLines(joinHeader, "", "recurring\tprs_30d\tcheck\tcheck_merged\tbefore_30d\tsince_30d", "test-gap\t3\t\t\t\t"),
		findings: joinLines("2026-11-20\ttest-gap\to/r#1\tone\tfixed\tcodex", "2026-11-20\ttest-gap\to/r#2\ttwo\tfixed\tcodex",
			"2026-11-19\ttest-gap\to/r#3\tthree\tescaped\tcodex", "2026-11-20\tnit\to/r#1\tone\tfixed\tcodex",
			"2026-11-20\tnit\to/r#2\ttwo\tfixed\tcodex"),
	},
	{
		// No kind on three PRs: no block, and no blank line.
		name:     "no recurring block",
		wantOut:  joinLines(joinHeader),
		findings: joinLines("2026-11-20\tnit\to/r#1\tone\tfixed\tcodex", "2026-11-20\tnit\to/r#2\ttwo\tfixed\tcodex"),
	},
}

// If the join drifted from outcomes_join.py, a case's stdout, stderr or gh calls would differ: a meta
// line of five or seven fields taken for meta, a row of the wrong width printed (or a panic) where the
// Python skips it with its line, a finding given to the earliest build on its PR, a column moved, or
// the recurring block printed without its blank line.
func TestJoinMatchesPython(t *testing.T) {
	zoneForTests(t)
	t.Setenv("PATH", stubPath(t))
	t.Setenv(nowVar, joinNow)
	t.Setenv(reviewersVar, joinReviewers)
	t.Setenv(cacheVar, "")
	t.Setenv(freshVar, "")
	files := store.Files{}
	for _, c := range joinCases {
		t.Run(c.name, func(t *testing.T) {
			dir := caseDir(t, []string{"echo '[]'"})
			t.Setenv(stubDirVar, dir)
			root := t.TempDir()
			p := Paths{Findings: filepath.Join(root, "findings.tsv"), Board: filepath.Join(root, "docs"),
				Events: filepath.Join(root, "events.tsv")}
			for path, body := range map[string]string{p.Findings: c.findings, p.Events: c.events} {
				if body == "" {
					continue
				}
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var out, errOut bytes.Buffer
			j := Join{Store: files, Repo: noGit{},
				Rework: Rework{GH: &report.GH{Host: gh.Host{}}, Cache: ghcache.Cache{Store: files}, Findings: report.Findings{Store: files}},
				Meta:   c.meta, Rows: c.rows, Backlog: "conduct-backlog-p", Stdout: &out, Stderr: &errOut}
			if err := j.Run(p); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got := out.String(); got != c.wantOut {
				t.Errorf("stdout is\n%s\nand outcomes_join.py's\n%s", got, c.wantOut)
			}
			if got := errOut.String(); got != c.wantErr {
				t.Errorf("stderr is\n%s\nand outcomes_join.py's\n%s", got, c.wantErr)
			}
			if got := callsLog(t, dir); got != c.wantCalls {
				t.Errorf("gh was called\n%s\nand by outcomes_join.py\n%s", got, c.wantCalls)
			}
		})
	}
}
