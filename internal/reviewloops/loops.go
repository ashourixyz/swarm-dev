// Package reviewloops builds flow's review_loops section's loops, as flow_review_loops.py:10-164
// builds them: one loop per build of a story, each with its review rounds, its step-ups, how it
// ended and its PR, then the rounds counted per PR and each finding given to the build whose rounds
// hold it. It reads only the lines and rows the section hands it, and
// internal/sections/flow_review_loops.go prints what it builds.
package reviewloops

// loops.go is loops() and the rounds per PR, as flow_review_loops.py:54-142 and :152-164 give them.
// lines.go reads the lines they take.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// loopsAttempt is an escalate build's ok \(attempt \d+\), as fullmatch reads it.
var loopsAttempt = regexp.MustCompile(`^ok \(attempt \p{Nd}+\)$`)

// loopsRoundOf is a decline-only line's ok \(round (\d+)\), as fullmatch reads it.
var loopsRoundOf = regexp.MustCompile(`^ok \(round (\p{Nd}+)\)$`)

// The commands, outcomes and words loops() reads, and the loop's last close.
const (
	loopsStory       = "story"
	loopsReviewAgent = "review-agent"
	loopsMerge       = "merge"
	loopsEscalated   = "escalated"
	loopsDeclineOnly = "decline-only"
	loopsTell        = "tell"    // a findings tell, or a findings step-up that went through, closed it
	loopsPartway     = "partway" // a findings step-up that failed partway closed it
	loopsNoModel     = "?"       // the model of a build agents.tsv has no line for
)

// loopsMaxPad is the most rounds a decline-only line may add. Python would build a list that long,
// and the review rounds a story runs never come near it.
const loopsMaxPad = 1 << 20

// Columns of a findings row, as finding_rows gives it at width 8: the PR, the outcome and the round.
const (
	loopsColPR      = 2
	loopsColVerdict = 4
	loopsColRound   = 7
	loopsFindWidth  = 8
)

// Round is one review round: the model its builder ran on, when its review agent started (nil when
// no line says) and when it closed (nil while it is open, or for a round a decline-only line adds),
// and its step-ups.
type Round struct {
	Model      string
	Start, End *time.Time
	Steps      []Step
}

// FindingKey is a finding's round and outcome (fixed or declined), as a loop counts them.
type FindingKey struct {
	Round   int
	Verdict string
}

// Loop is one build of a story, as loops() gives it.
type Loop struct {
	Rounds []*Round
	Pre    []Step // the step-ups before its first round
	Held   bool   // an ok escalated line: the lead holds it
	Merged bool   // a merge line ended it
	// Last is how its last round closed: "review", "merge", "tell", "partway" or "decline-only", ""
	// for none. Python's None.
	Last string
	// Verdict is its last review-finished line's verdict=, "" for none or since a review agent started
	// again. Python has None for none, which every reader takes as it takes "".
	Verdict string
	Model   string    // the model at its end
	PR      string    // its review line's PR, else its outcomes row's; "" for none
	In      bool      // a review-agent, tell:findings or escalate line of it is in the window
	T0      time.Time // when it started
	Base    int       // the rounds closed since the story line before it started, where review_rounds counts from
	Off     int       // the rounds of the builds before it on its PR
	Found   map[FindingKey]int
}

// Story is a slug's loops, in log order.
type Story struct {
	Slug  string
	Loops []*Loop
}

// Input is what the section hands Build: outcomes' rows by column name, events.tsv's and
// agents.tsv's lines as log_lines yields them, the builder roles (space-separated), the window's days
// and findings.tsv's rows as finding_rows gives them at width 8.
type Input struct {
	Rows           []map[string]string
	Events, Agents []string
	Roles          string
	Since, Until   string
	Findings       [][]string
}

// Result is what Build gives the section: each slug's loops, the slugs in the order their first
// line came; each slug's epic; and the PR keys outcomes' rows call merged.
type Result struct {
	Stories []Story
	EpicOf  map[string]string
	Merged  map[string]bool
}

// Build is flow_review_loops.py:10-164: the lines, each slug's loops, the rounds per PR and the
// findings given to the loops. It fails where the Python raises, with str() of its exception: a row
// with no slug, epic or pr column (KeyError), a window line whose local day Python cannot give
// (OverflowError), a finding round str.isdigit takes and int() does not (ValueError), and a
// findings row not 8 wide (ValueError, which finding_rows at width 8 never gives). It fails too where
// the Python would not: on a round number past Go's int (pyfmt.Int's text) and on a decline-only
// line that would add more than loopsMaxPad rounds.
func Build(in Input) (Result, error) {
	rd, err := linesRows(in.Rows)
	if err != nil {
		return Result{}, err
	}
	evs := linesEvents(in.Events, rd.slugOf)
	started := linesStarted(in.Agents, in.Roles)
	order, by := linesBySlug(evs, rd.slugOf)
	res := Result{EpicOf: rd.epicOf, Merged: rd.merged}
	for _, slug := range order {
		run := loopsRun{since: in.Since, until: in.Until, models: started[report.AgentName(slug)], prs: rd.rowPRs[slug]}
		loops, err := run.loops(by[slug])
		if err != nil {
			return Result{}, err
		}
		res.Stories = append(res.Stories, Story{slug, loops})
	}
	if err := loopsFindings(res.Stories, in.Findings); err != nil {
		return Result{}, err
	}
	return res, nil
}

// loopsRun is one slug's loops() as it reads the slug's lines.
type loopsRun struct {
	since, until  string
	models        []string // its builder's agents.tsv models, in order
	prs           []string // its outcomes rows' PRs, one per builder line
	nxt           int      // the models taken so far
	model         string
	out           []*Loop
	lp            *Loop
	cur           *Round // the round open, if any
	paired, ended bool   // an escalate build's start line came last; a merge line ended the loop
	counted       int    // rounds closed since the last ok story line
}

// take is take(): the builder's next model, else model.
func (r *loopsRun) take(model string) string {
	r.nxt++
	if r.nxt <= len(r.models) {
		return r.models[r.nxt-1]
	}
	return model
}

// newLoop is new(t): a loop that starts at t on the model now.
func (r *loopsRun) newLoop(t time.Time) *Loop {
	return &Loop{Model: r.model, T0: t, Found: map[FindingKey]int{}}
}

// shown is shown_: whether the loop has anything to show.
func (r *loopsRun) shown() bool {
	lp := r.lp
	return len(lp.Rounds) > 0 || r.cur != nil || len(lp.Pre) > 0 || lp.Held || lp.Merged
}

// done is done(): the loop with its open round as its last, and its PR: its review line's, else the
// outcomes row of its builder's latest agents.tsv line (a loop before any start line is the first
// build's). The loop is not read again, so done keeps it in place of Python's copy.
func (r *loopsRun) done() *Loop {
	lp := r.lp
	if r.cur != nil {
		lp.Rounds = append(lp.Rounds, r.cur)
	}
	if i := max(r.nxt-1, 0); lp.PR == "" && i < len(r.prs) {
		lp.PR = r.prs[i]
	}
	return lp
}

// inWindow is inwin: a review-agent, tell:findings or escalate line whose local day is in the window.
// Only those lines read their local day, so only they can fail on it.
func (r *loopsRun) inWindow(l Line) (bool, error) {
	if !slices.Contains(linesWindowCmds, l.Cmd) {
		return false, nil
	}
	day, err := pyfmt.LocalDate(pyfmt.FromUTC(l.T))
	return r.since <= day && day <= r.until, err
}

// loops is loops(slug, lines): the slug's loops, one per build, in log order.
//
// A review-agent start opens a round (a restarted one moves its start); a findings tell, a findings
// step-up (which takes the tell's place), or the review or merge after the last tell closes it,
// opening it first when no review agent started it (start then nil). A decline-only line closes a
// round still open, makes the review or merge after it close no new round, and adds the rounds its
// ok (round N) names past the loop's base and rounds, with no times. A step-up goes on the round open
// or last closed, or before the first, and one that went through moves the build to its model; a
// findings step-up resumed after one that failed partway goes on the round that failure closed. A
// review-finished line keeps its verdict until a review agent starts again. A build starts at an ok
// story or agent line, or an escalate build's ok (attempt N), whose story line follows as the same
// start. Each start and each step-up takes the builder's next agents.tsv model. A merge line ends
// its loop: the lines after it count for none until the next start.
func (r *loopsRun) loops(lines []Line) ([]*Loop, error) {
	r.model = loopsNoModel
	if len(r.models) > 0 {
		r.model = r.models[0]
	}
	r.lp = r.newLoop(lines[0].T)
	for _, l := range lines {
		s, isStep := linesStepUp(l.Cmd, l.Out)
		inwin, err := r.inWindow(l)
		if err != nil {
			return nil, err
		}
		if l.Cmd == loopsStory && l.Out == linesOK || l.Cmd == linesAgent && l.Out == linesOK ||
			l.Cmd == linesEscalate && loopsAttempt.MatchString(l.Out) {
			r.start(l, inwin)
			continue
		}
		r.paired = false
		if r.ended {
			continue
		}
		r.lp.In = r.lp.In || inwin
		if err := r.line(l, s, isStep); err != nil {
			return nil, err
		}
	}
	if r.shown() {
		r.out = append(r.out, r.done())
	}
	return r.out, nil
}

// start is a build's start line: a new loop, on the builder's next model, unless it is the story line
// of the escalate build just started.
func (r *loopsRun) start(l Line, inwin bool) {
	if !(l.Cmd == loopsStory && r.paired) {
		if r.shown() {
			r.out = append(r.out, r.done())
		}
		if r.cur != nil {
			r.counted++ // done keeps a round still open as one of the loop's
		}
		r.lp, r.cur, r.ended = r.newLoop(l.T), nil, false
		r.model = r.take(r.model)
		r.lp.Model = r.model
	}
	if l.Cmd == loopsStory {
		r.counted = 0
	}
	r.lp.Base = r.counted
	r.lp.In = r.lp.In || inwin
	r.paired = l.Cmd == linesEscalate
}

// closes is whether a line closes the round: a findings tell; a findings step-up, unless it resumes
// one that failed partway with no round open; or a review or merge with a round open, or after no
// close, a tell or a partway step-up.
func (r *loopsRun) closes(l Line, s Step, isStep bool) bool {
	lp := r.lp
	if FindingsEnd(l.Cmd, l.Out) {
		return !(isStep && r.cur == nil && lp.Last == loopsPartway)
	}
	return (l.Cmd == linesReview || l.Cmd == loopsMerge) && strings.HasPrefix(l.Out, linesOK) &&
		(r.cur != nil || slices.Contains([]string{"", loopsTell, loopsPartway}, lp.Last))
}

// FindingsEnd is whether an events.tsv line (its command and its outcome without the ~~ tail) hands a
// review round's findings to the builder, which ends the round: an ok tell:findings, or a findings
// step-up, as escalate's `ok (findings-<n>: <from> -> <to>)` or a tell:findings whose step-up failed
// partway. internal/reviewwait ends its rounds on the same lines.
func FindingsEnd(cmd, out string) bool {
	if cmd == linesFindings && out == linesOK {
		return true
	}
	s, isStep := linesStepUp(cmd, out)
	return isStep && strings.HasPrefix(s.Trigger, linesFindingsWhy)
}

// line is one line of a loop that is not a start.
func (r *loopsRun) line(l Line, s Step, isStep bool) error {
	lp := r.lp
	switch {
	case l.Cmd == loopsReviewAgent && l.Out == linesOK:
		if r.cur == nil {
			r.cur = &Round{Model: r.model}
		}
		r.cur.Start = &l.T
		lp.Verdict = ""
	case l.Cmd == linesFinished:
		lp.Verdict = l.Out
	case r.closes(l, s, isStep):
		if r.cur == nil {
			r.cur = &Round{Model: r.model}
		}
		r.closeRound(l.T)
		switch {
		case l.Cmd == linesReview || l.Cmd == loopsMerge:
			lp.Last = l.Cmd
		case isStep && !s.OK():
			lp.Last = loopsPartway
		default:
			lp.Last = loopsTell
		}
	case l.Cmd == loopsDeclineOnly && strings.HasPrefix(l.Out, linesOK):
		if err := r.declineOnly(l); err != nil {
			return err
		}
	}
	lp.Held = lp.Held || l.Cmd == loopsEscalated && strings.HasPrefix(l.Out, linesOK)
	if u, ok := linesReviewOf(l.Cmd, l.Out); ok {
		lp.PR = u
	}
	if isStep {
		switch {
		case r.cur != nil:
			r.cur.Steps = append(r.cur.Steps, s)
		case len(lp.Rounds) > 0:
			last := lp.Rounds[len(lp.Rounds)-1]
			last.Steps = append(last.Steps, s)
		default:
			lp.Pre = append(lp.Pre, s)
		}
		if s.OK() {
			r.take(r.model)
			r.model, lp.Model = s.To, s.To
		}
	}
	if l.Cmd == loopsMerge && l.Out == linesOK {
		lp.Merged, r.ended = true, true
	}
	return nil
}

// closeRound closes the open round at t.
func (r *loopsRun) closeRound(t time.Time) {
	r.cur.End = &t
	r.lp.Rounds = append(r.lp.Rounds, r.cur)
	r.cur = nil
	r.counted++
}

// declineOnly is a decline-only line: it closes a round still open (its findings went by a line this
// reader does not close on), then adds the rounds its ok (round N) names that the loop lacks. N is
// review_rounds' count since the story line, so the loop's base and rounds come off it.
func (r *loopsRun) declineOnly(l Line) error {
	if r.cur != nil {
		r.closeRound(l.T)
	}
	n := 0
	if m := loopsRoundOf.FindStringSubmatch(l.Out); m != nil {
		var err error
		if n, err = pyfmt.Int(m[1]); err != nil {
			return err
		}
	}
	want := n - r.lp.Base - len(r.lp.Rounds)
	if want > loopsMaxPad {
		return fmt.Errorf("decline-only line %s names %d more rounds than the build has, past the %d review_loops adds", pyfmt.Repr(l.Out), want, loopsMaxPad)
	}
	for range max(want, 0) {
		r.lp.Rounds = append(r.lp.Rounds, &Round{Model: r.model})
	}
	r.counted += max(want, 0)
	r.lp.Last = loopsDeclineOnly
	return nil
}

// loopsFindings counts the rounds per PR (the n-th review of a PR is its round n, as log-finding
// --round numbers them) and gives each finding to its build. Each build with a PR starts after the
// rounds of the builds on that PR before it, by start time. A finding with a round goes to the last
// build on its PR whose rounds start before it, so the last build takes any later round; one with no
// round, or on a PR no build has, is left out.
func loopsFindings(stories []Story, findings [][]string) error {
	var withPR []*Loop
	for _, st := range stories {
		for _, lp := range st.Loops {
			if lp.PR != "" {
				withPR = append(withPR, lp)
			}
		}
	}
	slices.SortStableFunc(withPR, func(a, b *Loop) int { return a.T0.Compare(b.T0) })
	onPR := map[string][]*Loop{}
	for _, lp := range withPR {
		k := report.PRKey(lp.PR)
		for _, o := range onPR[k] {
			lp.Off += len(o.Rounds)
		}
		onPR[k] = append(onPR[k], lp)
	}
	for _, f := range findings {
		if len(f) != loopsFindWidth { // finding_rows at width 8 gives no other; Python's unpack fails so
			much := "not enough"
			if len(f) > loopsFindWidth {
				much = "too many"
			}
			return fmt.Errorf("%s values to unpack (expected %d, got %d)", much, loopsFindWidth, len(f))
		}
		n, verdict := f[loopsColRound], f[loopsColVerdict] // outcome-scan: ok findings.tsv's outcome, not events.tsv's
		var took *Loop
		for _, lp := range onPR[report.PRKey(f[loopsColPR])] {
			if !loopsIsDigit(n) {
				break
			}
			round, err := pyfmt.Int(n)
			if err != nil {
				return err
			}
			if lp.Off < round {
				took = lp
			}
		}
		if took != nil {
			round, _ := pyfmt.Int(n) // it read above
			took.Found[FindingKey{round, verdict}]++
		}
	}
	return nil
}

// loopsDigitOnly is the characters Python 3.14's str.isdigit() takes that are not decimal digits
// (Unicode 16's Numeric_Type=Digit): superscripts, subscripts, circled digits and the like. int()
// refuses them.
var loopsDigitOnly = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0xb2, Hi: 0xb3, Stride: 1}, {Lo: 0xb9, Hi: 0xb9, Stride: 1}, {Lo: 0x1369, Hi: 0x1371, Stride: 1},
		{Lo: 0x19da, Hi: 0x19da, Stride: 1}, {Lo: 0x2070, Hi: 0x2070, Stride: 1}, {Lo: 0x2074, Hi: 0x2079, Stride: 1},
		{Lo: 0x2080, Hi: 0x2089, Stride: 1}, {Lo: 0x2460, Hi: 0x2468, Stride: 1}, {Lo: 0x2474, Hi: 0x247c, Stride: 1},
		{Lo: 0x2488, Hi: 0x2490, Stride: 1}, {Lo: 0x24ea, Hi: 0x24ea, Stride: 1}, {Lo: 0x24f5, Hi: 0x24fd, Stride: 1},
		{Lo: 0x24ff, Hi: 0x24ff, Stride: 1}, {Lo: 0x2776, Hi: 0x277e, Stride: 1}, {Lo: 0x2780, Hi: 0x2788, Stride: 1},
		{Lo: 0x278a, Hi: 0x2792, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x10a40, Hi: 0x10a43, Stride: 1}, {Lo: 0x10e60, Hi: 0x10e68, Stride: 1}, {Lo: 0x11052, Hi: 0x1105a, Stride: 1},
		{Lo: 0x1f100, Hi: 0x1f10a, Stride: 1},
	},
}

// loopsIsDigit is str.isdigit(): s is not empty and each character is a decimal digit or one of
// loopsDigitOnly.
func loopsIsDigit(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !unicode.Is(unicode.Nd, c) && !unicode.Is(loopsDigitOnly, c) {
			return false
		}
	}
	return true
}
