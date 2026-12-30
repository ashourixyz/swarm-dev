package sections

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// flowReviewLoopsTestURLs writes a PR's #<n> in a fixture or an expected text as its URL.
var flowReviewLoopsTestURLs = strings.NewReplacer("#", "https://github.com/o/r/pull/")

// flowReviewLoopsTestScene is a project's logs and outcomes' rows. Each line's cells are split on spaces,
// "." for an empty one: rows are slug, epic, PR and state; agents are slug and model, a builder line each;
// events are the time to the minute, the command, the slug and the outcome (the rest of the line);
// findings are the PR, the outcome, the reason, the round and the text (the rest of the line).
type flowReviewLoopsTestScene struct{ rows, agents, events, findings []string }

// flowReviewLoopsTestCells is line's first n cells, the last one the rest of the line.
func flowReviewLoopsTestCells(line string, n int) []string {
	cells := strings.SplitN(flowReviewLoopsTestURLs.Replace(line), " ", n)
	for i, c := range cells {
		if c == "." {
			cells[i] = ""
		}
	}
	return cells
}

// flowReviewLoopsTestRun runs the section over s from since to until, with --epic when epic is not empty
// and ladder as escalate_ladder, with days read in UTC.
func flowReviewLoopsTestRun(t *testing.T, s flowReviewLoopsTestScene, since, until, epic, ladder string) string {
	t.Helper()
	t.Setenv("SWARM_FINDING_REVIEWERS", "codex escaped")
	saved := time.Local
	time.Local = time.UTC
	defer func() { time.Local = saved }()
	rows := "slug\tepic\tpr\tpr_state\tmerged_at"
	for _, r := range s.rows {
		rows += "\n" + strings.Join(flowReviewLoopsTestCells(r, 4), "\t") + "\t"
	}
	var agents, events, findings string
	for _, a := range s.agents {
		c := flowReviewLoopsTestCells(a, 2)
		agents += "2026-10-01\tcode\t" + c[0] + "\tclaude\t" + c[1] + "\thigh\t-\n"
	}
	for _, e := range s.events {
		c := flowReviewLoopsTestCells(e, 4)
		events += "2026-" + c[0] + ":00Z\t" + c[1] + "\t" + c[2] + "\t-\t" + c[3] + "\n"
	}
	for _, f := range s.findings {
		c, reviewer := flowReviewLoopsTestCells(f, 5), "codex"
		if c[1] == "escaped" {
			reviewer = "escaped"
		}
		findings += "2026-10-01\tbug\t" + c[0] + "\t" + c[4] + "\t" + c[1] + "\t" + reviewer + "\t" + c[2] + "\t" + c[3] + "\n"
	}
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[2], args[3], args[4], args[5], args[7] = since, until, epic, "/s/agents.tsv", "/s/events.tsv", "/s/findings.tsv", "code"
	env := map[string]string{envRows: rows, flowReviewLoopsEnvLadder: ladder}
	store := eventsStore{fsys: fstest.MapFS{"s/agents.tsv": &fstest.MapFile{Data: []byte(agents)},
		"s/events.tsv": &fstest.MapFile{Data: []byte(events)}, "s/findings.tsv": &fstest.MapFile{Data: []byte(findings)}}}
	var out, errOut bytes.Buffer
	code := flowReviewLoops(Input{Name: flowReviewLoopsName, Args: args, Getenv: func(k string) string { return env[k] },
		Store: store, Stdout: &out, Stderr: &errOut})
	if code != 0 || errOut.Len() != 0 {
		t.Fatalf("exit %d, stderr %q; want exit 0 and no stderr", code, errOut.String())
	}
	return out.String()
}

// flowReviewLoopsTestLoops is the scene of the rounds, the window and --epic.
//   - s-loop (e1): three rounds of findings on opus, 10, 20 and 30 minutes long, the third a step-up to
//     fable, then a round that fixes nothing, and a merge.
//   - s-held (e2): two rounds, a step-up that failed on the second, then the lead holds it.
//   - s-retry: stepped up before its first review, on PR #4; then an escalate build on fable, on 10-02,
//     with a PR of its own that is handed over and never merged.
//   - s-nor: stepped up, never reviewed.
//   - s-esc: an escalate build started late on 10-04 and reviewed on 10-05.
var flowReviewLoopsTestLoops = flowReviewLoopsTestScene{
	rows: []string{"s-loop e1 #1 OPEN", "s-loop e1 #1 OPEN", "s-held e2 #2 OPEN", "s-retry . #4 CLOSED", "s-retry . #4 CLOSED", "s-retry . #3 OPEN"},
	agents: []string{"s-loop opus", "s-loop fable", "s-held opus", "s-retry sonnet", "s-retry opus", "s-retry fable",
		"s-nor sonnet", "s-nor opus", "s-esc opus", "s-esc fable"},
	events: []string{
		"10-01T10:00 story s-loop ok",
		"10-01T11:00 review-agent s-loop ok", "10-01T11:10 tell:findings s-loop ok",
		"10-01T12:00 review-agent s-loop ok", "10-01T12:20 tell:findings s-loop ok",
		"10-01T13:00 review-agent s-loop ok", "10-01T13:30 escalate s-loop ok (findings-3: opus -> fable)",
		"10-01T15:00 review-agent s-loop ok", "10-01T15:15 review s-loop ok (#1)", "10-01T15:16 merge s-loop ok",
		"10-01T10:00 review-agent s-held ok", "10-01T10:05 tell:findings s-held ok",
		"10-01T11:00 review-agent s-held ok", "10-01T11:20 tell:findings s-held ok",
		"10-01T11:30 step-up:resume s-held step-up: s-held's opus builder is closed, but the fable builder did not start (see above)",
		"10-01T12:00 escalated s-held ok (attempts 2, 1 PRs)",
		"10-01T09:00 story s-retry ok", "10-01T09:30 escalate s-retry ok (no-pr: sonnet -> opus)",
		"10-01T10:30 review-agent s-retry ok", "10-01T10:40 tell:findings s-retry ok",
		"10-02T11:00 escalate s-retry ok (attempt 2)", "10-02T11:00 story s-retry ok",
		"10-02T12:00 review-agent s-retry ok", "10-02T12:05 review s-retry ok (#3)",
		"10-01T21:00 escalate s-nor ok (no-pr: sonnet -> opus)",
		"10-01T06:00 story s-esc ok",
		"10-04T23:50 escalate s-esc ok (attempt 2)", "10-04T23:50 story s-esc ok",
		"10-05T00:10 review-agent s-esc ok", "10-05T00:20 tell:findings s-esc ok",
	},
	findings: []string{"#1 fixed . 1 x", "#1 fixed . 1 x", "#1 declined nit 1 x", "#1 fixed . 2 x", "#1 fixed . 3 x", "#1 declined nit 3 x",
		"#1 declined wrong 3 x", "#2 fixed . 1 x", "#2 fixed . 2 x", "#3 fixed . 1 x", "#4 fixed . 1 x"},
}

// flowReviewLoopsTestEnds is a story for each way a loop ends that flowReviewLoopsTestLoops has not: merged
// after its last round fixed one; merged in outcomes with no merge line; a decline-only line, and a
// decline-only verdict with no such line, then a merge; and a held verdict with no escalated line, whose PR
// is open and whose PR merged since.
var flowReviewLoopsTestEnds = flowReviewLoopsTestScene{
	rows: []string{"e-merged . #13 MERGED"},
	events: []string{
		"10-01T08:00 review-agent e-fix ok", "10-01T08:10 review e-fix ok (#12)", "10-01T08:11 merge e-fix ok",
		"10-01T08:00 review-agent e-merged ok", "10-01T08:10 review e-merged ok (#13)",
		"10-01T08:00 review-agent e-dec ok", "10-01T08:10 tell:findings e-dec ok", "10-01T08:20 decline-only e-dec ok (round 1)",
		"10-01T08:20 review e-dec ok (#14)", "10-01T08:21 merge e-dec ok",
		"10-01T08:00 review-agent e-vdec ok", "10-01T08:10 review e-vdec ok (#15)",
		"10-01T08:10 review-finished e-vdec ok ~~ round=1 verdict=decline-only", "10-01T08:11 merge e-vdec ok",
		"10-01T08:00 review-agent e-vheld ok", "10-01T08:10 tell:findings e-vheld ok", "10-01T08:20 review-finished e-vheld ok ~~ round=2 verdict=held",
		"10-01T08:00 review-agent e-vheldm ok", "10-01T08:10 tell:findings e-vheldm ok",
		"10-01T08:20 review-finished e-vheldm ok ~~ round=2 verdict=held", "10-01T08:40 merge e-vheldm ok",
	},
	findings: []string{"#12 fixed . 1 x"},
}

// flowReviewLoopsTestDeferred is two PRs, of one round and four. #41 has two findings declined as deferred:
// an escaped row there has the first's text, and one the start of the second's. The second's whole text
// escaped on #42 alone.
var flowReviewLoopsTestDeferred = flowReviewLoopsTestScene{
	events: []string{
		"10-01T09:00 review-agent s-r1 ok", "10-01T09:01 review s-r1 ok (#42)", "10-01T09:02 merge s-r1 ok",
		"10-01T09:00 review-agent s-r4 ok", "10-01T09:01 tell:findings s-r4 ok", "10-01T09:02 review-agent s-r4 ok", "10-01T09:03 tell:findings s-r4 ok",
		"10-01T09:04 review-agent s-r4 ok", "10-01T09:05 tell:findings s-r4 ok", "10-01T09:06 review-agent s-r4 ok",
		"10-01T09:07 review s-r4 ok (#41)", "10-01T09:08 merge s-r4 ok",
	},
	findings: []string{"#41 declined deferred 1 the cap is never read", "#41 declined deferred 1 the round count resets on a kept close",
		"#41 escaped . 1 the cap is never read", "#41 escaped . 1 the round count resets", "#42 escaped . 1 the round count resets on a kept close"},
}

// The section's whole text. If a held loop read as a pass, or a verdict, a merge or a last round's fix
// stopped ending its loop, an end row changes. If a deferred finding were proved real by any escaped row on
// its PR, or by its text on another PR, 1 of 2 becomes 2 of 2. If --epic were ignored, s-loop joins e2's
// table. If an escalate build went by its review alone, 10-04's window would be empty.
func TestFlowReviewLoops(t *testing.T) {
	const (
		rounds = "story\tpr\tround\tmodel\tminutes\tfixed\tdeclined\tstep_up\n"
		ends   = "\nstory\tpr\trounds\tend\n"
		totals = "\nprs\trounds_median\trounds_p90\tmin_round3_on\tfixes\tround1\tround2\tround3_on\ttop_rung\tstepped_up\t" +
			"fixes_per_round_before\tfixes_per_round_after\tfailed_step_ups\tdeferred\tdeferred_proved_real\tprs_4plus_rounds\n"
		held = "s-held\t#2\t1\topus\t5\t1\t0\t-\ns-held\t#2\t2\topus\t20\t1\t0\t?: opus -> fable failed\n"
	)
	for _, c := range []struct {
		name               string
		scene              flowReviewLoopsTestScene
		since, until, epic string
		want               string
	}{
		// 8 fixes: 5, 2 and 1 by round, one of them on fable; 4 over the 3 rounds up to a step-up, and 1 over
		// the 2 after it.
		{"rounds, end states and totals", flowReviewLoopsTestLoops, "2026-10-01", "2026-10-03", "", rounds + held +
			"s-loop\t#1\t1\topus\t10\t2\t1\t-\ns-loop\t#1\t2\topus\t20\t1\t0\t-\n" +
			"s-loop\t#1\t3\topus\t30\t1\t2\tfindings-3: opus -> fable ok\ns-loop\t#1\t4\tfable\t15\t0\t0\t-\n" +
			"s-nor\t-\t-\topus\t-\t0\t0\tno-pr: sonnet -> opus ok before review\n" +
			"s-retry\t#4\t1\topus\t10\t1\t0\tno-pr: sonnet -> opus ok before review\ns-retry\t#3\t1\tfable\t5\t1\t0\t-\n" +
			ends + "s-held\t#2\t2\theld-for-lead\ns-loop\t#1\t4\tpass\ns-retry\t#4\t1\topen\ns-retry\t#3\t1\topen\n" +
			totals + "4\t1.5\t4\t45\t8\t63%\t25%\t13%\t13%\t2\t1.3\t0.5\t1\t0\t-\t25% (1 of 4)\n"},
		{"the other end states", flowReviewLoopsTestEnds, "2026-10-01", "2026-10-01", "", rounds +
			"e-dec\t#14\t1\t?\t10\t0\t0\t-\ne-fix\t#12\t1\t?\t10\t1\t0\t-\ne-merged\t#13\t1\t?\t10\t0\t0\t-\n" +
			"e-vdec\t#15\t1\t?\t10\t0\t0\t-\ne-vheld\t-\t1\t?\t10\t0\t0\t-\ne-vheldm\t-\t1\t?\t10\t0\t0\t-\ne-vheldm\t-\t2\t?\t-\t0\t0\t-\n" +
			ends + "e-dec\t#14\t1\tdecline-only\ne-fix\t#12\t1\tmerged-after-fixes\ne-merged\t#13\t1\tpass\n" +
			"e-vdec\t#15\t1\tdecline-only\ne-vheld\t-\t1\theld-for-lead\ne-vheldm\t-\t2\tpass\n" +
			totals + "4\t1\t1\t0\t1\t100%\t0%\t0%\t0%\t0\t-\t-\t0\t0\t-\t0% (0 of 4)\n"},
		{"deferred findings, and those an escaped row proved real", flowReviewLoopsTestDeferred, "2026-10-01", "2026-10-01", "", rounds +
			"s-r1\t#42\t1\t?\t1\t0\t0\t-\ns-r4\t#41\t1\t?\t1\t0\t2\t-\ns-r4\t#41\t2\t?\t1\t0\t0\t-\ns-r4\t#41\t3\t?\t1\t0\t0\t-\ns-r4\t#41\t4\t?\t1\t0\t0\t-\n" +
			ends + "s-r1\t#42\t1\tpass\ns-r4\t#41\t4\tpass\n" +
			totals + "2\t2.5\t4\t2\t0\t-\t-\t-\t-\t0\t-\t-\t0\t2\t1 of 2\t50% (1 of 2)\n"},
		{"--epic keeps that epic's stories", flowReviewLoopsTestLoops, "2026-10-01", "2026-10-03", "e2", rounds + held +
			ends + "s-held\t#2\t2\theld-for-lead\n" + totals + "1\t2\t2\t0\t2\t50%\t50%\t0%\t0%\t0\t-\t-\t1\t0\t-\t0% (0 of 1)\n"},
		{"the window keeps a story's loops with a line in it", flowReviewLoopsTestLoops, "2026-10-02", "2026-10-03", "", rounds +
			"s-retry\t#3\t1\tfable\t5\t1\t0\t-\n" + ends + "s-retry\t#3\t1\topen\n" +
			totals + "1\t1\t1\t0\t1\t100%\t0%\t0%\t100%\t0\t-\t-\t0\t0\t-\t0% (0 of 1)\n"},
		{"an escalate build's start line puts its loop in the window", flowReviewLoopsTestLoops, "2026-10-04", "2026-10-04", "", rounds +
			"s-esc\t-\t1\tfable\t10\t0\t0\t-\n" + ends + "s-esc\t-\t1\topen\n" +
			totals + "0\t-\t-\t0\t0\t-\t-\t-\t-\t0\t-\t-\t0\t0\t-\t-\n"},
		{"no loop in the window", flowReviewLoopsTestLoops, "2026-10-06", "2026-10-07", "", "no review loop in the window\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := flowReviewLoopsTestURLs.Replace(c.want)
			if got := flowReviewLoopsTestRun(t, c.scene, c.since, c.until, c.epic, "sonnet,opus,fable"); got != want {
				t.Errorf("printed:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// top_rung is the share of the fixes made on the ladder's last model, and - with no ladder: of
// flowReviewLoopsTestLoops' 8, 1 was on fable and 7 on opus. If the first model were the top rung, the
// whole ladder would give sonnet's 0%.
func TestFlowReviewLoopsTopRung(t *testing.T) {
	const topRung = 8 // the totals row's column
	for ladder, want := range map[string]string{"": "-", "sonnet,opus,fable": "13%", "sonnet,opus": "88%"} {
		out := strings.TrimSuffix(flowReviewLoopsTestRun(t, flowReviewLoopsTestLoops, "2026-10-01", "2026-10-03", "", ladder), "\n")
		row := strings.Split(out[strings.LastIndex(out, "\n")+1:], "\t")
		if len(row) <= topRung || row[topRung] != want {
			t.Errorf("escalate_ladder %q: the totals row is %q; want top_rung %s", ladder, row, want)
		}
	}
}
