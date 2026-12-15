// Package outcomesjoin is the Go copy of bin/lib/outcomes_join.py, the join behind swarm.sh outcomes:
// one row per build, its PR's times beside its tokens and findings. internal/outcomes' Report
// runs it, and so does the binary's _outcomes-join entry. phases.go holds the per-PR time rules: which PR a build is on, the minutes
// between two times, the minutes of each phase from a build's start to its merge, the pieces its review wait is made of,
// and when its PR's head went green.
//
// outcomes_join.py runs its whole report at import, so its functions cannot be called alone. The
// tests pin each rule to the value the Python body gave over the same inputs, so they start no
// python3 and outlive the .py.
package outcomesjoin

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/report"
)

// PR is one PR in a build's meta column, as outcomes_join.py's parsed gives it. Checks is its head's
// status rollup entries as start/end/conclusion joined by ";" (a time gh does not give is empty, and a
// cached record from before conclusions has start/end alone); Commits is its commits' committedDate
// joined by ";". A stub may leave out every field past State.
type PR struct {
	URL, State, MergedAt, CreatedAt, MainMerges, Checks, Commits, ClosedAt string
}

// NoPR is NO_PR: a build with no PR, all its fields empty.
var NoPR = PR{}

// The separators the meta column and a PR's checks and commits use.
const (
	prSep    = ","
	fieldSep = " "
	listSep  = ";"
	runSep   = "/"
	timeSep  = "="
	noLog    = "-" // pulls for a build with no log
	utcZone  = "+00:00"
	midnight = "T00"
	dateLen  = len("YYYY-MM-DD")
)

// Parsed is parsed: each PR in a meta column of space-separated fields, one PR per comma. An entry
// with no space is no PR. Fields past the eighth are dropped, and a missing one is empty.
func Parsed(prs string) []PR {
	var out []PR
	for _, p := range strings.Split(prs, prSep) {
		if !strings.Contains(p, fieldSep) {
			continue
		}
		f := append(strings.Split(p, fieldSep), make([]string, 7)...)
		out = append(out, PR{f[0], f[1], f[2], f[3], f[4], f[5], f[6], f[7]}) // outcome-scan: ok a PR field of the meta column outcomes_report hands over, not events.tsv
	}
	return out
}

// pySpace reports whether Python's str.split() with no argument splits at r: Unicode's White_Space,
// and the four separators U+001C to U+001F, which Python counts by their bidirectional class.
func pySpace(r rune) bool {
	return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f
}

// PROf is pr_of: the PR of a build, or NoPR. pulls is the PRs its log names, space-separated, or "-"
// for no log. With "-" it is the meta's one PR, and NoPR when the meta holds none or several. Else it
// is the last PR pulls names that the meta holds, matched by report.PRKey; where two of the meta's PRs
// share a key, the later one stands.
func PROf(prs, pulls string) PR {
	parsed := Parsed(prs)
	if pulls == noLog {
		if len(parsed) == 1 {
			return parsed[0]
		}
		return NoPR
	}
	keyed := map[string]PR{}
	for _, p := range parsed {
		keyed[report.PRKey(p.URL)] = p
	}
	named := strings.FieldsFunc(pulls, pySpace)
	for i := len(named) - 1; i >= 0; i-- {
		if p, ok := keyed[report.PRKey(named[i])]; ok {
			return p
		}
	}
	return NoPR
}

// The microseconds in a second, and the largest whole number a float64 holds exactly.
const (
	microsPerSecond = 1_000_000
	exactFloat      = 1 << 53
)

// Secs is secs: a time in epoch seconds as python3's datetime.fromisoformat and timestamp give it,
// with every Z read as +00:00 first; false when it is empty or does not parse. An aware time reads as
// report.MergeTime reads one, and so refuses what MergeTime refuses. A naive time (no offset, or a
// date alone, which is its midnight) reads by the same rule and is a wall time in time.Local, as
// Python's is in the local zone. A wall time a daylight-saving change skips or repeats may differ:
// Go and the C library each pick their own answer there.
func Secs(t string) (float64, bool) {
	if at, ok := report.MergeTime(t); ok {
		return awareSecs(at), true
	}
	s := t
	if len(s) == dateLen {
		s += midnight
	}
	// A time with an offset of its own (a Z among them, which MergeTime reads as +00:00) fails here
	// too: the second offset cannot parse.
	wall, ok := report.MergeTime(s + utcZone)
	if !ok {
		return 0, false
	}
	local := time.Date(wall.Year(), wall.Month(), wall.Day(), wall.Hour(), wall.Minute(), wall.Second(), 0, time.Local)
	// CPython's naive timestamp: the whole seconds, plus the microseconds over 1e6.
	return float64(local.Unix()) + float64(wall.Nanosecond()/int(time.Microsecond))/microsPerSecond, true
}

// awareSecs is an aware time's timestamp as CPython gives it: its microseconds since the epoch over
// 10**6, rounded once to the nearest float64. That is exact here inside 2**53 microseconds (the years
// 1685 to 2255); outside it the seconds and microseconds are added, which can differ from Python in
// the last bit. Only gh's year-1 zero time sits there, and the rules read only its sign.
func awareSecs(at time.Time) float64 {
	micros := at.UnixMicro()
	if micros > -exactFloat && micros < exactFloat {
		return float64(micros) / microsPerSecond
	}
	return float64(at.Unix()) + float64(at.Nanosecond()/int(time.Microsecond))/microsPerSecond
}

// pyRound is Python's round() of a float to a whole number: halves go to the even neighbour.
func pyRound(x float64) int64 {
	return int64(math.RoundToEven(x))
}

// Minutes is minutes: the whole minutes from start to end, halves rounded to even as Python's round
// does; empty when either does not parse (Secs) or end comes first (a retry started after the PR it
// took over was created).
func Minutes(start, end string) string {
	a, okA := Secs(start)
	b, okB := Secs(end)
	if !okA || !okB || b < a {
		return ""
	}
	return strconv.FormatInt(pyRound((b-a)/60), 10)
}

// The phases' names, as report.Phases has them, and the tell kinds TimeInState reads.
const (
	building     = "building"
	ci           = "ci"
	reviewWait   = "review_wait"
	fixing       = "fixing"
	mergeWait    = "merge_wait"
	reviewKind   = "review"
	findingsKind = "tell:findings"
)

// Precedence is PRECEDENCE: the phases of a build's start-to-merge minutes, highest first. Where two
// cover the same minute the higher takes it, and a minute none covers is building. Each call returns a
// fresh slice.
func Precedence() []string {
	return []string{fixing, ci, reviewWait, mergeWait}
}

// FixedAt is fixed_at: where fixing findings told at t ends, the first after t of the PR's commits
// (gh leaves out one that merges the base in, which is no fix) and ends (each check start, review
// event and tell, and the merge). TimeInState always passes the merge, which is after t; with nothing
// after t, where Python raises, it is +Inf.
func FixedAt(t float64, commits, ends []float64) float64 {
	first := math.Inf(1)
	for _, x := range slices.Concat(commits, ends) {
		if x > t && x < first {
			first = x
		}
	}
	return first
}

// Span is one stretch of a phase, from A up to B, in epoch seconds (Secs).
type Span struct{ A, B float64 }

// Piece is one piece of a split by Pieces: the phase that took it, "" where no phase of the order
// covers it, and the whole minutes after the split's start where it starts and ends.
type Piece struct {
	Phase    string
	From, To int64
}

// event is one review or tell time, as TimeInState sorts them: by time, then kind.
type event struct {
	at   float64
	kind string
}

// TimeInState is time_in_state: report.Phases' minutes from start to merged, in that order, as
// strings that sum to Minutes(start, merged); all empty when start, merged or the PR's creation does
// not parse, or merged comes before start. times is the slug's review and tell times, each kind=time.
// CI runs over each check's start to end (a run cancelled while queued starts at gh's year-1 zero
// time and is no CI); review wait from the PR's creation to its first review event at or after it
// (handed to the merger), or the merge; merge wait from that to the merge; fixing from each
// tell:findings at or after the PR's creation and before the merge (FixedAt), so a tell on an earlier
// PR of the slug is not this one's. Pieces gives each stretch between two cuts to a phase, by
// Precedence, and a stretch no phase covers is building.
func TimeInState(start, merged string, pr PR, times []string) []string {
	phases := report.Phases()
	pieces, ok := phasePieces(start, merged, pr, times)
	if !ok {
		return make([]string, len(phases))
	}
	got := map[string]int64{}
	for _, p := range pieces {
		phase := p.Phase
		if phase == "" {
			phase = building
		}
		got[phase] += p.To - p.From
	}
	out := make([]string, len(phases))
	for i, p := range phases {
		out[i] = strconv.FormatInt(got[p], 10)
	}
	return out
}

// The separators of ReviewWaitSpans: between a piece's two ends, and between two pieces.
const (
	spanEnds = "-"
	spanSep  = ";"
)

// ReviewWaitSpans is outcomes' review_wait_spans column: each piece of the same cut TimeInState
// makes that went to review wait, as <from>-<to> in whole minutes after start, joined by ";". The
// pieces sum to TimeInState's review wait minutes. It is empty where those are empty (TimeInState
// could not split the build) and where they are 0.
func ReviewWaitSpans(start, merged string, pr PR, times []string) string {
	pieces, _ := phasePieces(start, merged, pr, times)
	var out []string
	for _, p := range pieces {
		if p.Phase == reviewWait {
			out = append(out, strconv.FormatInt(p.From, 10)+spanEnds+strconv.FormatInt(p.To, 10))
		}
	}
	return strings.Join(out, spanSep)
}

// phasePieces is the cut TimeInState and ReviewWaitSpans both read: Pieces of start to merged over
// each phase's spans, by Precedence. False, with no pieces, when start, merged or the PR's creation
// does not parse, or merged comes before start.
func phasePieces(start, merged string, pr PR, times []string) ([]Piece, bool) {
	s, okS := Secs(start)
	c, okC := Secs(pr.CreatedAt)
	m, okM := Secs(merged)
	if !okS || !okC || !okM || m < s {
		return nil, false
	}
	runs := ciRuns(pr.Checks)
	events := sortedEvents(times)
	handed := m
	for _, e := range events {
		if e.kind == reviewKind && e.at >= c && e.at < handed {
			handed = e.at
		}
	}
	var ends []float64
	for _, r := range runs {
		ends = append(ends, r.A)
	}
	for _, e := range events {
		ends = append(ends, e.at)
	}
	ends = append(ends, m)
	spans := map[string][]Span{ci: runs, reviewWait: {{c, handed}}, mergeWait: {{handed, m}}}
	commits := commitTimes(pr.Commits)
	for _, e := range events {
		if e.kind == findingsKind && c <= e.at && e.at < m {
			spans[fixing] = append(spans[fixing], Span{e.at, FixedAt(e.at, commits, ends)})
		}
	}
	return Pieces(s, m, spans, Precedence()), true
}

// ciRuns is each check's start to end that both parse, with a start after the epoch and an end not
// before it: a run cancelled while queued starts at gh's year-1 zero time, and is no CI.
func ciRuns(checks string) []Span {
	var runs []Span
	for _, r := range strings.Split(checks, listSep) {
		if n := strings.Count(r, runSep); n != 1 && n != 2 {
			continue
		}
		f := strings.Split(r, runSep)
		a, okA := Secs(f[0])
		b, okB := Secs(f[1])
		if okA && okB && 0 < a && a <= b {
			runs = append(runs, Span{a, b})
		}
	}
	return runs
}

// commitTimes is each commit time that parses.
func commitTimes(commits string) []float64 {
	var out []float64
	for _, t := range strings.Split(commits, listSep) {
		if x, ok := Secs(t); ok {
			out = append(out, x)
		}
	}
	return out
}

// sortedEvents is each kind=time whose time parses, by time and then kind. A time with no "=" is all
// kind and no time, so it is dropped.
func sortedEvents(times []string) []event {
	var events []event
	for _, t := range times {
		kind, at, _ := strings.Cut(t, timeSep)
		if x, ok := Secs(at); ok {
			events = append(events, event{x, kind})
		}
	}
	slices.SortStableFunc(events, func(p, q event) int {
		if p.at != q.at {
			if p.at < q.at {
				return -1
			}
			return 1
		}
		return strings.Compare(p.kind, q.kind)
	})
	return events
}

// Pieces is the allocator TimeInState splits a build with. It cuts s to m (epoch seconds) at every
// span's ends, held inside s to m, and gives each stretch between two cuts to the first phase in
// order whose spans cover its middle, or to "" where none does. Each cut is rounded to whole minutes
// from s, halves to even as Python's round does, so a piece's minutes are To less From and all the
// pieces sum to the rounded whole. A stretch that rounds to no minutes is left out, and two touching
// pieces of one phase join, so the pieces come in time order and never touch one of their own phase.
func Pieces(s, m float64, spans map[string][]Span, order []string) []Piece {
	cuts := []float64{s, m}
	for _, v := range spans {
		for _, sp := range v {
			cuts = append(cuts, math.Min(math.Max(sp.A, s), m), math.Min(math.Max(sp.B, s), m))
		}
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	var out []Piece
	for i := 1; i < len(cuts); i++ {
		a, b := cuts[i-1], cuts[i]
		from, to := pyRound((a-s)/60), pyRound((b-s)/60)
		if from == to {
			continue
		}
		mid := (a + b) / 2
		phase := ""
		for _, p := range order {
			if covers(spans[p], mid) {
				phase = p
				break
			}
		}
		if n := len(out); n > 0 && out[n-1].Phase == phase {
			out[n-1].To = to
			continue
		}
		out = append(out, Piece{Phase: phase, From: from, To: to})
	}
	return out
}

// covers reports whether any span holds x, from its start up to but not including its end.
func covers(spans []Span, x float64) bool {
	for _, sp := range spans {
		if sp.A <= x && x < sp.B {
			return true
		}
	}
	return false
}

// Green is GREEN: the conclusions a head's check run may end in for the head to be green. Each call
// returns a fresh slice.
func Green() []string {
	return []string{"SUCCESS", "NEUTRAL", "SKIPPED"}
}

// RunEnd is run_end, given a status rollup entry's start and end: when it ended, its end, else its
// start, which for a commit status is the time it was set (gh exports its createdAt as startedAt, and
// it has no completedAt). False with neither, or when the one it reads is at or before the epoch, as
// gh's year-1 zero time is; an end at year 1 does not fall back to the start.
func RunEnd(start, end string) (float64, bool) {
	t, ok := Secs(end)
	if !ok {
		t, ok = Secs(start)
	}
	if !ok || t <= 0 {
		return 0, false
	}
	return t, true
}

// GreenAt is green_at: when the PR's head went green (Secs), the latest end (RunEnd) of the entries in
// its status rollup, once every entry concluded Green. False with no entry, or one that failed, is
// still running or has no conclusion (a cached record from before conclusions were read is unknown,
// never green), or a green one with no end: the data does not say when the head went green, so no
// other entry's end stands in. gh gives the latest head's entries alone, so an earlier head that
// failed is no green, and a later one counts from its own.
func GreenAt(checks string) (float64, bool) {
	var runs [][]string
	for _, r := range strings.Split(checks, listSep) {
		if r != "" {
			runs = append(runs, strings.Split(r, runSep))
		}
	}
	if len(runs) == 0 {
		return 0, false
	}
	green := Green()
	for _, r := range runs {
		if len(r) != 3 || !slices.Contains(green, r[2]) {
			return 0, false
		}
	}
	latest := math.Inf(-1)
	for _, r := range runs {
		t, ok := RunEnd(r[0], r[1])
		if !ok {
			return 0, false
		}
		latest = math.Max(latest, t)
	}
	return latest, true
}
