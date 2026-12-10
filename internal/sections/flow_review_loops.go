package sections

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/reviewloops"
)

// flowReviewLoopsName is the review_loops section's name: its marker is bin/sections/flow/review_loops.
const flowReviewLoopsName = "review_loops"

func init() {
	Register(FlowRunner, flowReviewLoopsName, Section{Run: flowReviewLoops})
}

// flowReviewLoopsEnvLadder is escalate_ladder, as bin/lib/reports.sh's flow_sections sets it: the
// models a struggling build steps up through, its last the top rung.
const flowReviewLoopsEnvLadder = "SWARM_LADDER"

// The findings.tsv outcomes and reason the totals read, and the width they read its rows at.
const (
	flowReviewLoopsFixed    = "fixed"
	flowReviewLoopsDeclined = "declined"
	flowReviewLoopsEscaped  = "escaped"
	flowReviewLoopsDeferred = "deferred"
	flowReviewLoopsWidth    = 8
	flowReviewLoopsColPR    = 2
	flowReviewLoopsColText  = 3
	flowReviewLoopsColOut   = 4
	flowReviewLoopsColWhy   = 6
)

// The end states a build's loop shows, and the cell of a missing value.
const (
	flowReviewLoopsHeld        = "held-for-lead"
	flowReviewLoopsOpen        = "open"
	flowReviewLoopsDeclineOnly = "decline-only"
	flowReviewLoopsAfterFixes  = "merged-after-fixes"
	flowReviewLoopsPass        = "pass"
	flowReviewLoopsVerdictHeld = "held"
	flowReviewLoopsNone        = "-"
)

// The section's three table headers.
const (
	flowReviewLoopsRoundHead = "story\tpr\tround\tmodel\tminutes\tfixed\tdeclined\tstep_up"
	flowReviewLoopsEndHead   = "story\tpr\trounds\tend"
	flowReviewLoopsTotalHead = "prs\trounds_median\trounds_p90\tmin_round3_on\tfixes\tround1\tround2\tround3_on\ttop_rung\tstepped_up" +
		"\tfixes_per_round_before\tfixes_per_round_after\tfailed_step_ups\tdeferred\tdeferred_proved_real\tprs_4plus_rounds"
)

// flowReviewLoopsFourPlus is the rounds from which a PR counts in prs_4plus_rounds.
const flowReviewLoopsFourPlus = 4

// flowReviewLoopsThird is the first round round3_on and min_round3_on count.
const flowReviewLoopsThird = 3

// flowReviewLoopsTally is what the totals row sums over the shown builds.
type flowReviewLoopsTally struct {
	prRounds                      map[string]int // each PR key's rounds, the most any shown build gives it
	round1, round2, round3On, top int            // the findings fixed in each round group, and on the top rung
	round3Min, failed             int            // minutes from round 3 on, and step-ups that failed
	stepped                       int            // the builds with a step-up that went through
	roundsBefore, roundsAfter     int            // their rounds up to and after the first such step-up
	fixedBefore, fixedAfter       int            // and the findings fixed in those rounds
}

// flowReviewLoops is flow's review_loops section, which flow_review_loops.py was: per story PR, each
// review round's builder model, minutes, findings fixed and declined and step-ups, then how each
// build's loop ended, then the totals that tune the stop and escalation rules. It reads events.tsv,
// agents.tsv and findings.tsv, and outcomes' rows, and makes no gh call. internal/reviewloops builds
// the loops; this prints them.
//   - A build shows when a review-agent, tell:findings or escalate line of it falls in the window, and
//     --epic keeps its epic's. With none it prints one line saying so.
//   - A round's minutes run from its review agent's start to its close, rounded as int(x + 0.5); "-"
//     when either time is unknown. A build with step-ups and no round prints one row for them.
//   - A build ends held-for-lead (an escalated line, or a held verdict on an unmerged PR), open
//     (not merged), decline-only, merged-after-fixes (its last round fixed one) or pass.
//   - The totals count each PR once, at the most rounds a shown build gives it: the rounds' median
//     (:g) and nearest-rank p90, minutes from round 3 on, each round group's share of the fixes and
//     the top rung's (the last SWARM_LADDER model, split on commas and spaces), the stepped-up builds'
//     fixes per round before and after the step-up (round(x, 1) as :g), failed step-ups, findings
//     declined as deferred, those an escaped row on the same PR repeats word for word, and the PRs
//     of four or more rounds.
//
// Where the Python raises it fails through in.Fail with str() of the exception, in the Python's
// order: a row with no slug, epic or pr column, a window line whose local day is out of range, a
// finding round Python's int() refuses, then a findings.tsv that is there and cannot be read, with
// Go's error text. flow always sets the findings reviewer list, so report.Findings' error for an
// unset one never shows. The wrong number of arguments exits 2.
func flowReviewLoops(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowReviewLoopsName+": "+err.Error())
		return 2
	}
	text, err := flowReviewLoopsReport(in, f)
	if err != nil {
		return in.Fail(err.Error())
	}
	if _, err := io.WriteString(in.Stdout, text); err != nil {
		return 1
	}
	return 0
}

// flowReviewLoopsReport is the section's text, or the error it fails with.
func flowReviewLoopsReport(in Input, f Flow) (string, error) {
	arg := func(k string) string { return flowLeadQueueArg(f, k) }
	logs, finds := report.Logs{Store: in.Store}, report.Findings{Store: in.Store}
	read, readErr := finds.FindingRows(arg("findings"), nil, flowReviewLoopsWidth)
	res, err := reviewloops.Build(reviewloops.Input{
		Rows:     flowReviewLoopsRows(f.Rows),
		Events:   logs.LogLines(arg("events")),
		Agents:   logs.LogLines(arg("agents")),
		Roles:    arg("roles"),
		Since:    arg("since"),
		Until:    arg("until"),
		Findings: read,
	})
	// The Python reads findings.tsv after it builds the loops, so a loop's error comes first.
	if err != nil {
		return "", err
	}
	if readErr != nil {
		return "", readErr
	}
	shown := flowReviewLoopsShown(res, arg("epic"))
	if len(shown) == 0 {
		line := "no review loop in the window"
		if e := arg("epic"); e != "" {
			line += " for epic " + e
		}
		return line + "\n", nil
	}
	escapedRows, err := finds.FindingRows(arg("findings"), []string{flowReviewLoopsEscaped}, flowReviewLoopsEscWidth)
	if err != nil {
		return "", err
	}
	ladder := pyFields(strings.ReplaceAll(in.Getenv(flowReviewLoopsEnvLadder), ",", " "))
	top, hasTop := "", len(ladder) > 0
	if hasTop {
		top = ladder[len(ladder)-1]
	}
	var b strings.Builder
	t := flowReviewLoopsTally{prRounds: map[string]int{}}
	b.WriteString(flowReviewLoopsRoundHead + "\n")
	var ends []string
	for _, st := range shown {
		for _, lp := range st.Loops {
			if end, ok := t.build(&b, st.Slug, lp, res.Merged, top); ok {
				ends = append(ends, end)
			}
		}
	}
	b.WriteString("\n" + flowReviewLoopsEndHead + "\n" + strings.Join(ends, "\n") + "\n")
	b.WriteString("\n" + flowReviewLoopsTotalHead + "\n")
	b.WriteString(t.totals(read, escapedRows, hasTop) + "\n")
	return b.String(), nil
}

// flowReviewLoopsEscWidth is finding_rows' default width, which the escaped rows are read at.
const flowReviewLoopsEscWidth = 6

// flowReviewLoopsRows is outcomes' rows as the dicts Python's sections get.
func flowReviewLoopsRows(rows [][]Field) []map[string]string {
	out := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		m := make(map[string]string, len(row))
		for _, c := range row {
			m[c.Key] = c.Value
		}
		out = append(out, m)
	}
	return out
}

// flowReviewLoopsShown is shown: each slug's builds in the window, in slug order, the slugs of epic
// alone when epic is set, and no slug with none.
func flowReviewLoopsShown(res reviewloops.Result, epic string) []reviewloops.Story {
	var shown []reviewloops.Story
	for _, st := range res.Stories {
		if e, ok := res.EpicOf[st.Slug]; epic != "" && (!ok || e != epic) {
			continue
		}
		var in []*reviewloops.Loop
		for _, lp := range st.Loops {
			if lp.In {
				in = append(in, lp)
			}
		}
		if len(in) > 0 {
			shown = append(shown, reviewloops.Story{Slug: st.Slug, Loops: in})
		}
	}
	slices.SortStableFunc(shown, func(a, b reviewloops.Story) int { return strings.Compare(a.Slug, b.Slug) })
	return shown
}

// flowReviewLoopsSteps is each step-up as `<trigger>: <from> -> <to> <ok or failed><suffix>`.
func flowReviewLoopsSteps(steps []reviewloops.Step, suffix string) []string {
	out := make([]string, 0, len(steps))
	for _, s := range steps {
		out = append(out, s.Trigger+": "+s.From+" -> "+s.To+" "+s.Result+suffix)
	}
	return out
}

// flowReviewLoopsAnyOK is whether a step-up among steps went through, and their failed count.
func flowReviewLoopsAnyOK(steps []reviewloops.Step) (bool, int) {
	ok, failed := false, 0
	for _, s := range steps {
		ok = ok || s.OK()
		if !s.OK() {
			failed++
		}
	}
	return ok, failed
}

// flowReviewLoopsBefore is the suffix of a step-up before the build's first review.
const flowReviewLoopsBefore = " before review"

// build writes one shown build's round rows to b and adds it to the tally. It gives the build's end
// row, and false for a build with no round, which has none.
func (t *flowReviewLoopsTally) build(b *strings.Builder, slug string, lp *reviewloops.Loop, merged map[string]bool, top string) (string, bool) {
	pr := lp.PR
	if pr == "" {
		pr = flowReviewLoopsNone
	}
	c, off := lp.Found, lp.Off
	n := off + len(lp.Rounds) // the PR's last round in this build
	for k := range c {
		n = max(n, k.Round)
	}
	for len(lp.Rounds) < n-off {
		lp.Rounds = append(lp.Rounds, &reviewloops.Round{Model: lp.Model})
	}
	preOK, preFailed := flowReviewLoopsAnyOK(lp.Pre)
	t.failed += preFailed
	if len(lp.Rounds) == 0 { // no round: its step-ups alone, on a row with no round, and no end state
		if steps := flowReviewLoopsSteps(lp.Pre, flowReviewLoopsBefore); len(steps) > 0 {
			b.WriteString(strings.Join([]string{slug, pr, flowReviewLoopsNone, lp.Model, flowReviewLoopsNone, "0", "0", strings.Join(steps, ", ")}, "\t") + "\n")
		}
		return "", false
	}
	up, stepped := off, preOK
	fixed := func(i int) int { return c[reviewloops.FindingKey{Round: i, Verdict: flowReviewLoopsFixed}] }
	for j, r := range lp.Rounds {
		i := off + 1 + j
		mins := flowReviewLoopsNone
		if r.Start != nil && r.End != nil {
			m := int(float64(r.End.Unix()-r.Start.Unix())/60 + 0.5)
			mins = strconv.Itoa(m)
			if i >= flowReviewLoopsThird {
				t.round3Min += m
			}
		}
		switch i {
		case 1:
			t.round1 += fixed(i)
		case 2:
			t.round2 += fixed(i)
		default:
			t.round3On += fixed(i)
		}
		if top != "" && r.Model == top {
			t.top += fixed(i)
		}
		rOK, rFailed := flowReviewLoopsAnyOK(r.Steps)
		t.failed += rFailed
		if !stepped && rOK {
			up, stepped = i, true
		}
		var steps []string
		if i == 1 {
			steps = flowReviewLoopsSteps(lp.Pre, flowReviewLoopsBefore)
		}
		steps = append(steps, flowReviewLoopsSteps(r.Steps, "")...)
		cell := flowReviewLoopsNone
		if len(steps) > 0 {
			cell = strings.Join(steps, ", ")
		}
		declined := c[reviewloops.FindingKey{Round: i, Verdict: flowReviewLoopsDeclined}]
		b.WriteString(strings.Join([]string{slug, pr, strconv.Itoa(i), r.Model, mins, strconv.Itoa(fixed(i)), strconv.Itoa(declined), cell}, "\t") + "\n")
	}
	if stepped {
		t.stepped++
		t.roundsBefore += up - off
		t.roundsAfter += n - up
		for i := off + 1; i <= up; i++ {
			t.fixedBefore += fixed(i)
		}
		for i := up + 1; i <= n; i++ {
			t.fixedAfter += fixed(i)
		}
	}
	// A review-finished verdict adds what the lines alone may miss: held until the PR merges, and
	// decline-only once it has. A pass goes by the lines, so open stays open and fixes still show.
	landed := lp.Merged || merged[report.PRKey(pr)]
	var end string
	switch {
	case lp.Held || lp.Verdict == flowReviewLoopsVerdictHeld && !landed:
		end = flowReviewLoopsHeld
	case !landed:
		end = flowReviewLoopsOpen
	case lp.Last == flowReviewLoopsDeclineOnly || lp.Verdict == flowReviewLoopsDeclineOnly:
		end = flowReviewLoopsDeclineOnly
	case fixed(n) > 0:
		end = flowReviewLoopsAfterFixes
	default:
		end = flowReviewLoopsPass
	}
	if pr != flowReviewLoopsNone {
		k := report.PRKey(pr)
		t.prRounds[k] = max(t.prRounds[k], n)
	}
	return strings.Join([]string{slug, pr, strconv.Itoa(n), end}, "\t"), true
}

// flowReviewLoopsPair is a finding's PR key and its text.
type flowReviewLoopsPair struct{ pr, text string }

// totals is the totals row, over the PRs the shown builds gave rounds: read is findings.tsv's fixed
// and declined rows at width 8, escaped its escaped rows. A deferred finding is declined with the
// reason deferred on one of those PRs; it is proved real when an escaped row on the same PR has its
// exact text, and counts once however many do.
func (t *flowReviewLoopsTally) totals(read, escapedRows [][]string, hasTop bool) string {
	s := make([]int, 0, len(t.prRounds))
	for _, n := range t.prRounds {
		s = append(s, n)
	}
	slices.Sort(s)
	escaped := map[flowReviewLoopsPair]bool{}
	for _, f := range escapedRows {
		escaped[flowReviewLoopsPair{report.PRKey(f[flowReviewLoopsColPR]), f[flowReviewLoopsColText]}] = true
	}
	deferred, real := 0, 0
	for _, f := range read {
		k := report.PRKey(f[flowReviewLoopsColPR])
		if _, on := t.prRounds[k]; f[flowReviewLoopsColOut] != flowReviewLoopsDeclined || f[flowReviewLoopsColWhy] != flowReviewLoopsDeferred || !on { // outcome-scan: ok findings.tsv's outcome, not events.tsv's
			continue
		}
		deferred++
		if escaped[flowReviewLoopsPair{k, f[flowReviewLoopsColText]}] {
			real++
		}
	}
	four := 0
	for _, n := range s {
		if n >= flowReviewLoopsFourPlus {
			four++
		}
	}
	total := t.round1 + t.round2 + t.round3On
	share := func(x int) string {
		if total == 0 {
			return flowReviewLoopsNone
		}
		return strconv.Itoa(int(100*float64(x)/float64(total)+0.5)) + "%"
	}
	rate := func(f, r int) string {
		if r == 0 {
			return flowReviewLoopsNone
		}
		return pyfmt.G(pyfmt.RoundTo(float64(f)/float64(r), 1))
	}
	median, p90, fourCell := flowReviewLoopsNone, flowReviewLoopsNone, flowReviewLoopsNone
	if len(s) > 0 {
		fs := make([]float64, len(s))
		for i, n := range s {
			fs[i] = float64(n)
		}
		m, _ := pyfmt.Median(fs) // s is not empty and holds no NaN
		p, _ := pyfmt.P90(s)
		median, p90 = pyfmt.G(m), strconv.Itoa(p)
		fourCell = fmt.Sprintf("%d%% (%d of %d)", int(100*float64(four)/float64(len(s))+0.5), four, len(s))
	}
	topCell := flowReviewLoopsNone
	if hasTop {
		topCell = share(t.top)
	}
	realCell := flowReviewLoopsNone
	if deferred > 0 {
		realCell = fmt.Sprintf("%d of %d", real, deferred)
	}
	return strings.Join([]string{strconv.Itoa(len(s)), median, p90, strconv.Itoa(t.round3Min), strconv.Itoa(total),
		share(t.round1), share(t.round2), share(t.round3On), topCell,
		strconv.Itoa(t.stepped), rate(t.fixedBefore, t.roundsBefore), rate(t.fixedAfter, t.roundsAfter),
		strconv.Itoa(t.failed), strconv.Itoa(deferred), realCell, fourCell}, "\t")
}
