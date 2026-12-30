package sections

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

// flowReworkNoticeTestNow is 2026-11-01T00:00:00Z as SWARM_DASH_NOW takes it: every merge below is past
// the days its rework may still come in.
const flowReworkNoticeTestNow = "1793491200"

// flowReworkNoticeTestLine is what a section prints when outcomes could not judge some PR's rework.
const flowReworkNoticeTestLine = "rework: outcomes could not list every merged PR with gh (it failed or hit its limit), so some rework is unknown and counts as none.\n"

// flowReworkNoticeTestRow is one of outcomes' rows: a build of slug on day whose PR n merged on 10-01,
// with its rework cell.
func flowReworkNoticeTestRow(day, slug, n, rework string) string {
	return "\n" + strings.Join([]string{day, slug, "", flowReviewersURL + n, "MERGED", "2026-10-01T10:00:00Z", "2026-10-01T09:00:00Z", "0",
		"opus", "high", "code", "", "1", "1.00", "0.00", rework}, "\t")
}

// flowReworkNoticeTestRun runs section over findings.tsv's text and outcomes' rows, in the window
// since to until, and gives its stdout.
func flowReworkNoticeTestRun(t *testing.T, name string, section func(Input) int, since, until, findings, rows string) string {
	t.Helper()
	t.Setenv("SWARM_FINDING_REVIEWERS", "codex code-review lead")
	t.Setenv("SWARM_DASH_NOW", flowReworkNoticeTestNow)
	env := map[string]string{envRows: "date\tslug\tepic\tpr\tpr_state\tmerged_at\tstarted\ttells_findings\tmodel\teffort\tkind\trisk\tattempts\tcost_usd\tsubagent_cost_usd\trework" + rows}
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[4], args[5] = since, until, "/p/.swarm/events.tsv", "/p/.swarm/findings.tsv"
	store := flowReviewersStore{eventsStore{fsys: fstest.MapFS{"p/.swarm/findings.tsv": &fstest.MapFile{Data: []byte(findings)}}}}
	var out, errOut bytes.Buffer
	code := section(Input{Name: name, Args: args, Getenv: func(k string) string { return env[k] },
		Store: store, Host: &flowReviewersHost{}, Stdout: &out, Stderr: &errOut})
	if code != 0 || errOut.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q; want exit 0 and no stderr", code, out.String(), errOut.String())
	}
	return out.String()
}

// If reviewers or model_fit counts a rework outcomes could not judge as none and does not say so, or says
// it when every PR was judged or the PR merged too long before --since to be, this goes red.
func TestFlowReworkNotice(t *testing.T) {
	for _, s := range []struct {
		name string
		run  func(Input) int
	}{{flowReviewersName, flowReviewers}, {flowModelFitName, flowModelFit}} {
		for _, c := range []struct {
			name, since, rework string
			want                int
		}{
			{"not judged", "0000-00-00", "", 1},
			{"judged", "0000-00-00", "0", 0},
			{"merged over 7 days before since", "2026-10-09", "", 0},
		} {
			t.Run(s.name+"/"+c.name, func(t *testing.T) {
				out := flowReworkNoticeTestRun(t, s.name, s.run, c.since, "9999-12-30", "", flowReworkNoticeTestRow("2026-10-01", "a", "1", c.rework))
				if got := strings.Count(out, "\n"+flowReworkNoticeTestLine); got != c.want {
					t.Errorf("the notice is there %d times, want %d, in:\n%s", got, c.want, out)
				}
			})
		}
	}
}

// PR 1's rework is on its newest build's row alone, dated the day after --until, as outcomes writes it. If
// reviewers reads the rework of the window's builds alone, PR 1's findings, which are in the window, count
// none and this goes red.
func TestFlowReworkUntil(t *testing.T) {
	const day = "2026-10-01"
	findings := day + "\tvacuous\to/r#1\tt\tfixed\tcodex\n" + day + "\tnit\to/r#1\tt\tdeclined\tcode-review\n" +
		day + "\tnit\to/r#3\tt\tfixed\tlead\n2026-10-02\tvacuous\to/r#3\tt\tfixed\tcodex\n"
	rows := flowReworkNoticeTestRow(day, "a", "1", "") + flowReworkNoticeTestRow(day, "b", "3", "0") + flowReworkNoticeTestRow("2026-10-02", "a", "1", "1")
	out := flowReworkNoticeTestRun(t, flowReviewersName, flowReviewers, "0000-00-00", day, findings, rows)
	want := "reviewer\tkind\traised\tfixed\tdeclined\tstale\tdecline_rate\trework\tdeferred\n" +
		"code-review\tall\t1\t0\t1\t0\t100%\t1\t0\ncode-review\tnit\t1\t0\t1\t0\t100%\t1\t0\n" +
		"codex\tall\t1\t1\t0\t0\t0%\t1\t0\ncodex\tvacuous\t1\t1\t0\t0\t0%\t1\t0\n" +
		"lead\tall\t1\t1\t0\t0\t0%\t0\t0\nlead\tnit\t1\t1\t0\t0\t0%\t0\t0\n" +
		"all\tnit\t2\t1\t1\t0\t50%\t1\t0\nall\tvacuous\t1\t1\t0\t0\t0%\t1\t0\nall\tall\t3\t2\t1\t0\t33%\t1\t0"
	if got := flowReviewersStaleBlock(t, out, "reviewer\t"); got != want {
		t.Errorf("counts table:\n%s\nwant:\n%s", got, want)
	}
}
