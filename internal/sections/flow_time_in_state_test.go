package sections

import (
	"bytes"
	"strings"
	"testing"
)

// flowTimeInStateTestCols are the outcomes columns the section reads, in the order each row below has them.
const flowTimeInStateTestCols = "date\tslug\tepic\tpr\tstarted\tbuilding_min\tci_min\treview_wait_min\tfixing_min\tmerge_wait_min\t" +
	"held_min\tready_wait_min\tgreen_to_review_min"

// flowTimeInStateTestRun runs the section from since to the end of time, with --epic when epic is not
// empty, over rows: flowTimeInStateTestCols' cells split on spaces, "." for an empty one.
func flowTimeInStateTestRun(t *testing.T, since, epic string, rows []string) string {
	t.Helper()
	table := []string{flowTimeInStateTestCols}
	for _, r := range rows {
		cells := strings.Fields(r)
		for i, c := range cells {
			if c == "." {
				cells[i] = ""
			}
		}
		table = append(table, strings.Join(cells, "\t"))
	}
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[2] = since, "9999-12-30", epic
	env := map[string]string{envRows: strings.Join(table, "\n")}
	var out, errOut bytes.Buffer
	code := flowTimeInState(Input{Name: flowTimeInStateName, Args: args, Getenv: func(k string) string { return env[k] },
		Stdout: &out, Stderr: &errOut})
	if code != 0 || errOut.Len() != 0 {
		t.Fatalf("exit %d, stderr %q; want exit 0 and no stderr", code, errOut.String())
	}
	return out.String()
}

// The section over outcomes' rows. In epic e1, tis was first built at 09:00 on PR #9, which was abandoned
// and so has no phase minutes; its rebuild at 10:50 merged PR #1 after 100 minutes, and a retry on that PR,
// dated the day after, has 55 of its own. tis waited 180 minutes held and 240 ready before its first build.
// If a tie of two states went by name, the all row with no PR, whose six states tie at 0, changes its order.
// If a PR counted each build, or --since went by a retry, tis's retry shows. If held took a story whose PR
// never merged, or a step-up rung in place of the first build, e1's hours grow. If a retry's minutes, or a
// PR outside the window, reached a median or a p90, the last two cases change.
func TestFlowTimeInState(t *testing.T) {
	const (
		none = "0000-00-00"
		head = "epic\tprs\thours\tlargest_first\tready_wait_median\tready_wait_p90\tgreen_to_review_median\tgreen_to_review_p90\t" +
			"review_wait_median\treview_wait_p90\n"
		// tis's states: held 180, review wait 35, fixing 25, CI and merge wait 15 each, building 10.
		tis = "\t1\t4.7\theld:3h/64% review_wait:0.6h/12% fixing:0.4h/9% ci:0.2h/5% merge_wait:0.2h/5% building:0.2h/4%"
	)
	scene := []string{
		"2026-10-01 tis e1 o/r#9 T09:00 . . . . . 180 240 .",
		"2026-10-01 tis e1 o/r#1 T10:50 10 15 35 25 15 . . .",
		"2026-10-02 tis e1 o/r#1 T11:35 0 15 5 20 15 . . .",
	}
	with := func(more ...string) []string { return append(scene[:len(scene):len(scene)], more...) }
	for _, c := range []struct {
		name, since, epic string
		rows              []string
		want              string
	}{
		{"an epic's hours and shares, largest first, a PR once by its first build, then the all row", none, "", scene,
			"e1" + tis + "\t240\t240\t\t\t35\t35\nall" + tis + "\t240\t240\t\t\t35\t35\n"},
		{"--epic prints that epic alone", none, "e1", with("2026-10-01 far e2 o/r#2 T09:00 60 0 0 0 0 60 60 60"),
			"e1" + tis + "\t240\t240\t\t\t35\t35\n"},
		{"--since goes by a PR's first build, and an all row with no PR has zero shares in column order", "2026-10-02", "", scene,
			"all\t0\t0\tbuilding:0h/0% ci:0h/0% review_wait:0h/0% fixing:0h/0% merge_wait:0h/0% held:0h/0%\t\t\t\t\t\t\n"},
		{"held leaves out a story whose PR never merged, and ready_wait counts it", none, "e1",
			with("2026-10-01 other e1 o/r#8 T09:00 . . . . . 180 100 ."), "e1" + tis + "\t170\t240\t\t\t35\t35\n"},
		{"held and ready_wait take a stepped-up story's earliest build, not its rung", none, "e1",
			with("2026-10-01 tis e1 o/r#9 T13:00 . . . . . 420 480 ."), "e1" + tis + "\t240\t240\t\t\t35\t35\n"},
		{"green_to_review's median and p90 over an epic's PRs, a retry left out", none, "e1", with(
			"2026-10-01 g1 e1 o/r#21 T13:00 60 0 0 0 0 . . 2",
			"2026-10-01 g2 e1 o/r#22 T13:00 60 0 0 0 0 . . 12",
			"2026-10-01 g3 e1 o/r#23 T13:00 60 0 0 0 0 . . 30",
			"2026-10-01 g3 e1 o/r#23 T13:30 30 0 0 0 0 . . 30"),
			"e1\t4\t7.7\tbuilding:3.2h/41% held:3h/39% review_wait:0.6h/8% fixing:0.4h/5% ci:0.2h/3% merge_wait:0.2h/3%\t240\t240\t12\t30\t0\t35\n"},
		{"review_wait's median and nearest-rank p90 over the window's merged PRs, a retry left out", "2026-10-03", "", with(
			"2026-10-03 r1 e1 o/r#31 T09:00 10 0 10 0 0 . . .",
			"2026-10-03 r2 e1 o/r#32 T09:00 10 0 20 0 0 . . .",
			"2026-10-03 r3 . o/r#33 T09:00 10 0 30 0 0 . . .",
			"2026-10-03 r4 . o/r#34 T09:00 10 0 40 0 0 . . .",
			"2026-10-03 r5 . o/r#35 T09:00 10 0 200 0 0 . . .",
			"2026-10-03 r5 . o/r#35 T09:15 0 0 195 0 0 . . ."),
			"e1\t2\t0.8\treview_wait:0.5h/60% building:0.3h/40% ci:0h/0% fixing:0h/0% merge_wait:0h/0% held:0h/0%\t\t\t\t\t15\t20\n" +
				"all\t5\t5.8\treview_wait:5h/86% building:0.8h/14% ci:0h/0% fixing:0h/0% merge_wait:0h/0% held:0h/0%\t\t\t\t\t30\t200\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := flowTimeInStateTestRun(t, c.since, c.epic, c.rows); got != head+c.want {
				t.Errorf("printed:\n%s\nwant:\n%s", got, head+c.want)
			}
		})
	}
}
