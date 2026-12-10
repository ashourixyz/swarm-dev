// Package flowcost holds the rules of flow's cost section that need no file, process or clock: the
// per-rung block's step-ups, how each one's build ended, and how many builds reached each rung, as
// bin/lib/flow_cost.py has them. The section reads the files and hands this package their values.
package flowcost

import (
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// Row is one of outcomes' rows by column name, as flow hands them. flow's rows always carry every
// column of outcomes' header, so a column Python would read as None never comes up: a key missing
// here reads as empty.
type Row map[string]string

// How a step-up's build ended: Ended's answers.
const (
	EndedMerged = "merged"
	EndedLead   = "lead"
	EndedFailed = "failed"
	EndedOpen   = "open"
)

// The events.tsv columns StepUps reads, and the count a line must have.
const (
	rungsColTime    = 0
	rungsColCommand = 1
	rungsColSlug    = 2
	rungsColumns    = 5
)

// The events.tsv commands StepUps reads.
const (
	rungsStory    = "story"
	rungsEscalate = "escalate"
	rungsOK       = "ok"
)

// rungsToLead are the commands that hand a story to the lead: flow_cost.py's LEAD.
var rungsToLead = []string{"held", "escalated", "close:impossible"}

// rungsRank is the ladder's order, lowest first; any other model sorts after these, by name.
var rungsRank = []string{"haiku", "sonnet", "opus", "fable"}

// The outcomes columns the rules read.
const (
	rungsDate        = "date"
	rungsSlugCol     = "slug"
	rungsModel       = "model"
	rungsAttempts    = "attempts"
	rungsPRState     = "pr_state"
	rungsStoryMerged = "story_merged"
	rungsCloses      = "closes"
	rungsCloseCause  = "close_cause"
)

// The values those columns hold that the rules test for.
const (
	rungsStepUpCause = "step-up:"
	rungsMerged      = "MERGED"
	rungsOpenPR      = "OPEN"
	rungsTrue        = "true"
	rungsNoCloses    = "0"
)

// rungsDay is one day: a rung may start the day before its step-up line, which can fall after midnight.
const rungsDay = 24 * time.Hour

// StepUp is one ok escalate line `ok (<trigger>: <from> -> <to>)`: its time as the line has it, and
// its story.
type StepUp struct {
	At, Slug, Trigger, From, To string
}

// rungsKey is a step-up's story, trigger and the rung it left.
type rungsKey struct{ slug, trigger, from string }

// Events is what the per-rung block reads from events.tsv: Ups, the step-ups whose local day is in the
// window, in the order Python's sorted() gives their (at, slug, trigger, from, to) tuples; and, by
// story, the times of every step-up, of each story line (a build's start, which a step-up never logs)
// and of each held, escalated or close:impossible line.
type Events struct {
	Ups    []StepUp
	every  map[rungsKey][]string
	starts map[string][]string
	toLead map[string][]string
}

// StepUps reads events.tsv's lines, as `for line in f` gives them, for the window since..until
// (local days, YYYY-MM-DD). A line counts only with 5 columns, an outcome starting ok and a time
// report.MergeTime reads. It fails with Python's OverflowError text when a step-up's local day leaves
// years 1..9999.
func StepUps(lines []string, since, until string) (Events, error) {
	ev := Events{every: map[rungsKey][]string{}, starts: map[string][]string{}, toLead: map[string][]string{}}
	for _, line := range lines {
		e := strings.Split(strings.TrimRight(line, "\n"), "\t")
		o := eventsoutcome.Outcome(e)
		if len(e) != rungsColumns || !strings.HasPrefix(o, rungsOK) {
			continue
		}
		at, ok := report.MergeTime(e[rungsColTime])
		if !ok {
			continue
		}
		t, cmd, slug := e[rungsColTime], e[rungsColCommand], e[rungsColSlug]
		if slices.Contains(rungsToLead, cmd) {
			ev.toLead[slug] = append(ev.toLead[slug], t)
		}
		if cmd == rungsStory {
			ev.starts[slug] = append(ev.starts[slug], t)
		}
		if cmd != rungsEscalate {
			continue
		}
		trigger, from, to, ok := report.StepUp(o)
		if !ok {
			continue
		}
		k := rungsKey{slug, trigger, from}
		ev.every[k] = append(ev.every[k], t)
		day, err := rungsLocalDay(at)
		if err != nil {
			return Events{}, err
		}
		if since <= day && day <= until {
			ev.Ups = append(ev.Ups, StepUp{At: t, Slug: slug, Trigger: trigger, From: from, To: to})
		}
	}
	slices.SortFunc(ev.Ups, rungsCompareUps)
	return ev, nil
}

// rungsCompareUps orders two step-ups as Python compares their (at, slug, trigger, from, to) tuples.
// Go compares strings byte by byte, which for UTF-8 is Python's order by code point.
func rungsCompareUps(a, b StepUp) int {
	for _, p := range [][2]string{{a.At, b.At}, {a.Slug, b.Slug}, {a.Trigger, b.Trigger}, {a.From, b.From}, {a.To, b.To}} {
		if c := strings.Compare(p[0], p[1]); c != 0 {
			return c
		}
	}
	return 0
}

// rungsLocalDay is local_day(t).isoformat() for an aware time: its day in time.Local, failing with
// Python's OverflowError text where t in UTC or in time.Local leaves years 1..9999.
func rungsLocalDay(t time.Time) (string, error) {
	return pyfmt.LocalDate(pyfmt.FromUTC(t))
}

// Paired maps each line of up's story, trigger and from rung to the attempt of the build it replaced,
// keyed by the line's time. outcomes closes that build with close_cause step-up:<trigger>, on from, and
// its rung is the next row, on up.To, started the day the line was logged or the day before. Newest
// line first, each takes the newest such row not yet taken, as outcomes pairs them in order. A line
// with none has no row yet and is left out. mine is the story's rows in outcomes' order. It fails with
// Python's OverflowError text where a line's time, or the day before it, leaves years 1..9999.
func (ev Events) Paired(mine []Row, up StepUp) (map[string]string, error) {
	type was struct{ attempts, date string }
	var free []was
	for i := 0; i+1 < len(mine); i++ {
		r, rung := mine[i], mine[i+1]
		if r[rungsCloseCause] == rungsStepUpCause+up.Trigger && r[rungsModel] == up.From && rung[rungsModel] == up.To {
			free = append(free, was{r[rungsAttempts], rung[rungsDate]})
		}
	}
	got := map[string]string{}
	lines := ev.every[rungsKey{up.Slug, up.Trigger, up.From}]
	for j := len(lines) - 1; j >= 0; j-- {
		days, err := rungsDays(lines[j])
		if err != nil {
			return nil, err
		}
		for i := len(free) - 1; i >= 0; i-- {
			if slices.Contains(days, free[i].date) {
				got[lines[j]] = free[i].attempts
				free = slices.Delete(free, i, i+1)
				break
			}
		}
	}
	return got, nil
}

// rungsDays is the local days of a step-up line's time and of the same time a day earlier. StepUps
// kept only lines whose time report.MergeTime reads.
func rungsDays(t string) ([]string, error) {
	at, _ := report.MergeTime(t)
	var days []string
	for d := range 2 {
		back := at.Add(-time.Duration(d) * rungsDay)
		if back.Year() < 1 {
			return nil, pyfmt.ErrDateRange // the subtraction in at's own offset, as Python's
		}
		day, err := rungsLocalDay(back)
		if err != nil {
			return nil, err
		}
		days = append(days, day)
	}
	return days, nil
}

// Ended is how up's build ended, from rows, all of outcomes' rows, and the events:
//   - merged: no later attempt, and a row of its build merged its PR or a row of the story says the
//     story merged, so a PR merged on GitHub or by another run counts;
//   - lead: a held, escalated or close:impossible line at or after up, and before the story's next
//     story line when there is a later attempt;
//   - failed: a later attempt (its close counted this one failed), or its last row closed, not by a
//     step-up, with gh's answer for the story known and no PR of the build open;
//   - open: anything else, and a step-up with no row yet.
//
// It fails as Paired does, and with int()'s ValueError text for an attempts value str.isdigit takes
// and int() refuses, such as a superscript digit.
func (ev Events) Ended(rows []Row, up StepUp) (string, error) {
	var mine []Row
	for _, r := range rows {
		if r[rungsSlugCol] == up.Slug {
			mine = append(mine, r)
		}
	}
	paired, err := ev.Paired(mine, up)
	if err != nil {
		return "", err
	}
	att, ok := paired[up.At]
	if !ok {
		return EndedOpen, nil
	}
	var build []Row
	for _, r := range mine {
		if r[rungsAttempts] == att {
			build = append(build, r)
		}
	}
	later, err := rungsLater(mine, att)
	if err != nil {
		return "", err
	}
	if !later && (rungsAny(build, rungsPRState, rungsMerged) || rungsAny(mine, rungsStoryMerged, rungsTrue)) {
		return EndedMerged, nil
	}
	if ev.toLeadAfter(up, later) {
		return EndedLead, nil
	}
	last := build[len(build)-1] // att is the attempts of a row in mine, which is in build
	closed := last[rungsCloses] != "" && last[rungsCloses] != rungsNoCloses
	// A close reads as failed only when gh answered for the story (story_merged is empty otherwise), so
	// an unknown PR state is never taken for no PR open.
	if later || (closed && !strings.HasPrefix(last[rungsCloseCause], rungsStepUpCause) &&
		last[rungsStoryMerged] != "" && !rungsAny(build, rungsPRState, rungsOpenPR)) {
		return EndedFailed, nil
	}
	return EndedOpen, nil
}

// toLeadAfter is whether a held, escalated or close:impossible line of up's story falls at or after
// up's line and, when a later attempt started, before that attempt's story line: a hold after it is
// that attempt's. Times compare as the lines write them, as strings.
func (ev Events) toLeadAfter(up StepUp, later bool) bool {
	next := ""
	if later {
		for _, t := range ev.starts[up.Slug] {
			if t > up.At && (next == "" || t < next) {
				next = t
			}
		}
	}
	for _, t := range ev.toLead[up.Slug] {
		if up.At <= t && (next == "" || t < next) {
			return true
		}
	}
	return false
}

// rungsLater is whether a row of mine has a higher attempt than att, each read as a number when
// str.isdigit takes it and as 0 otherwise. Like Python's any(), it stops at the first such row, so a
// digit int() refuses fails only where a row before it did not answer.
func rungsLater(mine []Row, att string) (bool, error) {
	for _, r := range mine {
		a, err := rungsNum(r[rungsAttempts])
		if err != nil {
			return false, err
		}
		b, err := rungsNum(att)
		if err != nil {
			return false, err
		}
		if a > b {
			return true, nil
		}
	}
	return false, nil
}

// rungsAny is whether a row of rows holds value in column col.
func rungsAny(rows []Row, col, value string) bool {
	return slices.ContainsFunc(rows, func(r Row) bool { return r[col] == value })
}

// rungsNum is int(a) if a.isdigit() else 0. Python reads digits past Go's int as a big int, where
// this fails.
func rungsNum(a string) (int, error) {
	if !rungsIsDigit(a) {
		return 0, nil
	}
	return pyfmt.Int(a)
}

// rungsIsDigit is Python's str.isdigit: s is not empty, and each of its characters is a decimal digit
// or one of rungsDigitOnly.
func rungsIsDigit(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.Is(unicode.Nd, r) && !unicode.Is(rungsDigitOnly, r) {
			return false
		}
	}
	return true
}

// rungsDigitOnly are the characters Python's str.isdigit takes that are no decimal digit (Unicode's
// Numeric_Type=Digit), as python3 3.14's Unicode 16.0 lists them: superscripts, subscripts, circled
// digits and the like. int() refuses each one.
var rungsDigitOnly = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x00b2, Hi: 0x00b3, Stride: 1}, {Lo: 0x00b9, Hi: 0x00b9, Stride: 1},
		{Lo: 0x1369, Hi: 0x1371, Stride: 1}, {Lo: 0x19da, Hi: 0x19da, Stride: 1},
		{Lo: 0x2070, Hi: 0x2070, Stride: 1}, {Lo: 0x2074, Hi: 0x2079, Stride: 1},
		{Lo: 0x2080, Hi: 0x2089, Stride: 1}, {Lo: 0x2460, Hi: 0x2468, Stride: 1},
		{Lo: 0x2474, Hi: 0x247c, Stride: 1}, {Lo: 0x2488, Hi: 0x2490, Stride: 1},
		{Lo: 0x24ea, Hi: 0x24ea, Stride: 1}, {Lo: 0x24f5, Hi: 0x24fd, Stride: 1},
		{Lo: 0x24ff, Hi: 0x24ff, Stride: 1}, {Lo: 0x2776, Hi: 0x277e, Stride: 1},
		{Lo: 0x2780, Hi: 0x2788, Stride: 1}, {Lo: 0x278a, Hi: 0x2792, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x10a40, Hi: 0x10a43, Stride: 1}, {Lo: 0x10e60, Hi: 0x10e68, Stride: 1},
		{Lo: 0x11052, Hi: 0x1105a, Stride: 1}, {Lo: 0x1f100, Hi: 0x1f10a, Stride: 1},
	},
	LatinOffset: 2,
}

// Rung is one row of the reach table: a model, the builds in the window that reached it and their
// share of all of them, a whole percent rounded half to even.
type Rung struct {
	Model  string
	Builds int
	Share  int
}

// Reach is the reach table over rows, outcomes' rows: a build is a story and attempt (a step-up's rung
// is the same attempt), in the window when any of its rows is, and a rung is reached when a row on it
// started by until. One Rung per model those builds reached, lowest first by rungsRank, then by name;
// none when no build is in the window.
func Reach(rows []Row, since, until string) ([]Rung, error) {
	type build struct{ slug, attempts string }
	models := map[build]map[string]bool{}
	inside := map[build]bool{}
	for _, r := range rows {
		date := r[rungsDate]
		if date > until {
			continue
		}
		k := build{r[rungsSlugCol], r[rungsAttempts]}
		if models[k] == nil {
			models[k] = map[string]bool{}
		}
		models[k][r[rungsModel]] = true
		if since <= date {
			inside[k] = true
		}
	}
	reached := map[string]int{}
	for k := range inside {
		for m := range models[k] {
			reached[m]++
		}
	}
	var out []Rung
	for _, m := range slices.SortedFunc(maps.Keys(reached), rungsCompareModels) {
		share, err := pyfmt.Round(100 * float64(reached[m]) / float64(len(inside)))
		if err != nil {
			return nil, err
		}
		out = append(out, Rung{Model: m, Builds: reached[m], Share: share})
	}
	return out, nil
}

// rungsCompareModels orders two models as flow_cost.py's by_rank: by rungsRank, any other model after
// those, then by name.
func rungsCompareModels(a, b string) int {
	if c := rungsRankOf(a) - rungsRankOf(b); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// rungsRankOf is a model's place in rungsRank, or one past its end for any other model.
func rungsRankOf(m string) int {
	if i := slices.Index(rungsRank, m); i >= 0 {
		return i
	}
	return len(rungsRank)
}
