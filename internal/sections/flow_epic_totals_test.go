package sections

import (
	"bytes"
	"strings"
	"testing"
)

// flowEpicTotalsTestRow is one of outcomes' rows: slug's build on day in epic, with its cost, minutes to
// its PR and from there to its merge, PR number, state and merges of main, "" where outcomes knows none.
func flowEpicTotalsTestRow(day, slug, epic, cost, toPR, toMerge, pr, state, merges string) string {
	mergedAt := ""
	if pr != "" {
		pr = "https://github.com/o/r/pull/" + pr
	}
	if state == flowEpicTotalsMerged {
		mergedAt = day + "T23:00:00Z"
	}
	return "\n" + strings.Join([]string{day, slug, epic, cost, toPR, toMerge, pr, state, mergedAt, merges}, "\t")
}

// e1 has a, built twice on one PR, b, g, whose PR is open, and h, with no log and no PR. e2 has c, d,
// whose PR gh could not read, and e, from before the window. f has no epic. If an empty cost counts as
// 0 unsaid, an empty minutes cell gets a note, a retried or open PR counts, a row outside the window or
// of no epic lands in an epic, the share is not of merged PRs, or --epic prints another row, this goes red.
func TestFlowEpicTotals(t *testing.T) {
	const first, second, before = "2026-10-02", "2026-10-03", "2026-09-30"
	rows := "date\tslug\tepic\tcost_usd\tstart_to_pr_min\tpr_to_merge_min\tpr\tpr_state\tmerged_at\tmain_merges" +
		flowEpicTotalsTestRow(before, "e", "e2", "9.00", "99", "99", "5", "MERGED", "0") +
		flowEpicTotalsTestRow(first, "a", "e1", "1.50", "10", "30", "1", "MERGED", "1") +
		flowEpicTotalsTestRow(first, "a", "e1", "0.50", "", "30", "1", "MERGED", "1") +
		flowEpicTotalsTestRow(first, "b", "e1", "2.00", "20", "60", "2", "MERGED", "0") +
		flowEpicTotalsTestRow(second, "g", "e1", "0.25", "8", "", "6", "OPEN", "0") +
		flowEpicTotalsTestRow(second, "h", "e1", "", "", "", "", "", "") +
		flowEpicTotalsTestRow(second, "c", "e2", "3.25", "40", "15", "3", "MERGED", "2") +
		flowEpicTotalsTestRow(second, "d", "e2", "1.00", "", "", "", "", "") +
		flowEpicTotalsTestRow(second, "f", "", "0.75", "", "", "", "", "")
	const head = "epic\tbuilds\tcost_usd\tstart_to_pr_min\tpr_to_merge_min\tmerged_prs\tmain_merged\tmain_merged_share\n"
	const e1 = "e1\t5\t4.25 (1 not in the logs)\t38\t90\t2\t1\t50%\n"
	const foot = "\nmain_merged_share against leaner-faster-swarm's baseline: 55% of story PRs needed main merged in.\n"
	for _, c := range []struct{ name, epic, want string }{
		{"every epic, then all", "", e1 + "e2\t2\t4.25\t40\t15\t1\t1\t100%\nall\t8\t9.25 (1 not in the logs)\t78\t105\t3\t2\t67%\n"},
		{"one epic", "e1", e1},
	} {
		t.Run(c.name, func(t *testing.T) {
			args := make([]string, len(FlowKeys))
			args[0], args[1], args[2] = "2026-10-01", "9999-12-30", c.epic
			env := map[string]string{envRows: rows}
			var out, errOut bytes.Buffer
			// With no Store, Host or Repo, a section that reads a file or runs gh or git panics.
			code := flowEpicTotals(Input{Name: flowEpicTotalsName, Args: args, Getenv: func(k string) string { return env[k] },
				Stdout: &out, Stderr: &errOut})
			if want := head + c.want + foot; code != 0 || errOut.Len() != 0 || out.String() != want {
				t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant exit 0, no stderr, stdout:\n%s", code, errOut.String(), out.String(), want)
			}
		})
	}
}
