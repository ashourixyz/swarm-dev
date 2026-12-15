package outcomesjoin

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/report"
)

// Every want below is the value bin/lib/outcomes_join.py's own functions gave over the same inputs,
// under TZ=<-07>7 (the zone pinned in zoneForTests), with python3 3.9 and 3.14 alike. outcomes_join.py
// runs its whole report at import, so the run exec'd the module's source up to its report (the
// "# outcomes_rows' columns" line) and called the functions it defined.

// testZone is the local zone the naive times read in: a fixed seven hours west, as TZ=<-07>7.
var testZone = time.FixedZone("<-07>7", -7*60*60)

// zoneForTests sets time.Local to testZone until the test ends.
func zoneForTests(t *testing.T) {
	saved := time.Local
	time.Local = testZone
	t.Cleanup(func() { time.Local = saved })
}

// The day every case's times sit on, and the PRs the meta cases name.
const (
	day  = "2026-03-01T"
	pr1  = "https://github.com/o/r/pull/1"
	pr2  = "https://github.com/o/r/pull/2"
	year = "0001-01-01T00:00:00Z" // gh's zero time
)

// at is day's HH:MM or HH:MM:SS in UTC.
func at(clock string) string {
	if len(clock) == len("HH:MM") {
		clock += ":00"
	}
	return day + clock + "Z"
}

// run is one status rollup entry, start/end/conclusion.
func run(start, end, conclusion string) string {
	return start + "/" + end + "/" + conclusion
}

// prWith is a merged PR created at created, with those checks and commits.
func prWith(created, checks, commits string) PR {
	return PR{URL: pr1, State: "MERGED", MergedAt: at("11:00"), CreatedAt: created, Checks: checks, Commits: commits}
}

type secsCase struct {
	in   string
	want float64
	ok   bool
}

var secsCases = []secsCase{
	{"", 0, false},
	{"garbage", 0, false},
	{at("10:00"), 1772359200, true},
	{"2026-03-01T10:00:00.250+00:00", 1772359200.25, true},
	{"2026-03-01T15:30:00+05:30", 1772359200, true},
	{"2026-03-01T10:00:00-07:00", 1772384400, true},
	{"2026-03-01T03:00:00", 1772359200, true}, // naive: local, seven hours west
	{"2026-03-01 03:00:00.500000", 1772359200.5, true},
	{"2026-03-01", 1772348400, true}, // a date alone: its local midnight
	{"2026-03-01T", 0, false},
	{"2026-03-01T10:00:00+24:00", 0, false},
	{"2026-03-01T10:00:00ZZ", 0, false},
	{year, -62135596800, true},
	{"1970-01-01T00:00:00Z", 0, true},
}

type minutesCase struct{ start, end, want string }

var minutesCases = []minutesCase{
	{at("10:00"), at("11:00"), "60"},
	{at("10:00"), at("10:01:30"), "2"}, // 1.5 rounds to 2
	{at("10:00"), at("10:02:30"), "2"}, // 2.5 rounds to 2, halves to even
	{at("10:00"), at("10:00"), "0"},
	{at("10:05"), at("10:00"), ""},
	{"", at("10:00"), ""},
	{at("10:00"), "not a time", ""},
	{"2026-03-01T03:00:00", at("10:30"), "30"}, // a naive start against a UTC end
}

type parsedCase struct {
	in   string
	want []PR
}

var parsedCases = []parsedCase{
	{"", nil},
	{pr1 + " OPEN", []PR{PR{URL: pr1, State: "OPEN"}}},
	{"a b c d e f g h i j", []PR{PR{URL: "a", State: "b", MergedAt: "c", CreatedAt: "d", MainMerges: "e", Checks: "f", Commits: "g", ClosedAt: "h"}}},
	{"nospace," + pr2 + " MERGED " + at("11:00"), []PR{PR{URL: pr2, State: "MERGED", MergedAt: "2026-03-01T11:00:00Z"}}},
	{" lead", []PR{PR{State: "lead"}}},
	{"a  b", []PR{PR{URL: "a", MergedAt: "b"}}},
}

type prOfCase struct{ prs, pulls string }

type prOfWant struct {
	prOfCase
	want PR
}

var prOfCases = []prOfWant{
	{prOfCase{pr1 + " OPEN", "-"}, PR{URL: pr1, State: "OPEN"}},
	{prOfCase{pr1 + " OPEN," + pr2 + " OPEN", "-"}, NoPR},
	{prOfCase{"", "-"}, NoPR},
	{prOfCase{pr1 + " OPEN," + pr2 + " MERGED", "https://github.com/O/R/pull/1 " + pr2}, PR{URL: pr2, State: "MERGED"}},
	{prOfCase{pr1 + " OPEN," + pr2 + " MERGED", pr2 + " https://github.com/o/r/pull/9"}, PR{URL: pr2, State: "MERGED"}},
	{prOfCase{pr1 + " OPEN," + pr2 + " MERGED", "o/r#1"}, PR{URL: pr1, State: "OPEN"}},
	{prOfCase{pr1 + " OPEN," + pr2 + " MERGED", ""}, NoPR},
	{prOfCase{pr1 + " OPEN,https://github.com/O/R/pull/1 MERGED", "o/r#1"}, PR{URL: "https://github.com/O/R/pull/1", State: "MERGED"}},
	{prOfCase{pr1 + " OPEN," + pr2 + " MERGED", pr1 + "\u2003" + pr2}, PR{URL: pr2, State: "MERGED"}},
	{prOfCase{pr1 + " OPEN," + pr2 + " MERGED", pr2 + "\x1c" + pr1}, PR{URL: pr1, State: "OPEN"}},
}

type fixedAtCase struct {
	t             float64
	commits, ends []float64
	want          float64
}

var fixedAtCases = []fixedAtCase{
	{10, []float64{5, 12, 20}, []float64{8, 15, 30}, 12},
	{10, nil, []float64{10, 30}, 30},
	{10, []float64{10}, []float64{10, 11}, 11},
	{10, []float64{25}, []float64{9, 14}, 14},
}

type phaseCase struct {
	name          string
	start, merged string
	pr            PR
	times         []string
	want          []string // building, ci, review_wait, fixing, merge_wait
	minutes       string   // Minutes(start, merged)
	spans         string   // ReviewWaitSpans: no Python gave these, they were checked by hand
}

var phaseCases = []phaseCase{
	{name: "a check that ends after the merge", start: at("10:00"), merged: at("11:00"),
		pr:   prWith(at("10:10"), run(at("10:50"), at("11:10"), "SUCCESS"), ""),
		want: []string{"10", "10", "40", "0", "0"}, minutes: "60", spans: "10-50"},
	{name: "two overlapping phases: fixing inside a check run", start: at("10:00"), merged: at("11:00"),
		pr:    prWith(at("10:10"), run(at("10:15"), at("10:40"), "SUCCESS"), at("10:30")),
		times: []string{"tell:findings=" + at("10:20")},
		want:  []string{"10", "15", "25", "10", "0"}, minutes: "60", spans: "10-15;40-60"},
	{name: "a tell before the PR opened", start: at("10:00"), merged: at("11:00"),
		pr:    prWith(at("10:10"), "", at("10:07")),
		times: []string{"tell:findings=" + at("10:05")},
		want:  []string{"10", "0", "50", "0", "0"}, minutes: "60", spans: "10-60"},
	{name: "a commit after a tell ends its fixing", start: at("10:00"), merged: at("11:00"),
		pr:    prWith(at("10:10"), run(at("10:30"), at("10:35"), "SUCCESS"), at("10:12")+";"+at("10:27")),
		times: []string{"tell:findings=" + at("10:20"), "review=" + at("10:45")},
		want:  []string{"10", "5", "23", "7", "15"}, minutes: "60", spans: "10-20;27-30;35-45"},
	{name: "a check start ends fixing before the next commit", start: at("10:00"), merged: at("11:00"),
		pr:    prWith(at("10:10"), run(at("10:25"), at("10:35"), "FAILURE"), at("10:50")),
		times: []string{"tell:findings=" + at("10:20")},
		want:  []string{"10", "10", "35", "5", "0"}, minutes: "60", spans: "10-20;35-60"},
	{name: "a run cancelled while queued starts at year 1", start: at("10:00"), merged: at("11:00"),
		pr:   prWith(at("10:10"), run(year, at("10:30"), "CANCELLED")+";"+run(at("10:40"), at("10:45"), "SUCCESS"), ""),
		want: []string{"10", "5", "45", "0", "0"}, minutes: "60", spans: "10-40;45-60"},
	{name: "rounding from the start keeps the rounded whole", start: at("10:00"), merged: at("10:02:30"),
		pr:   prWith(at("10:01:30"), "", ""),
		want: []string{"2", "0", "0", "0", "0"}, minutes: "2", spans: ""},
	{name: "odd seconds over every phase", start: at("10:00:20"), merged: at("10:58:41"),
		pr:    prWith(at("10:07:31"), run(at("10:12:44"), at("10:21:29"), "SUCCESS")+";"+run(at("10:19:10"), at("10:33:52"), "SUCCESS"), at("10:26:15")),
		times: []string{"tell:findings=" + at("10:17:05"), "review=" + at("10:40:59"), "tell:findings=" + at("10:44:30")},
		want:  []string{"7", "20", "12", "16", "3"}, minutes: "58", spans: "7-12;34-41"},
	{name: "a retry that started after its PR opened", start: at("10:15"), merged: at("11:00"),
		pr:    prWith(at("10:10"), "", ""),
		times: []string{"review=" + at("10:05"), "review=" + at("10:40"), "review=" + at("11:30")},
		want:  []string{"0", "0", "25", "0", "20"}, minutes: "45", spans: "0-25"},
	{name: "a first review after the merge", start: at("10:00"), merged: at("11:00"),
		pr:    prWith(at("10:10"), "", ""),
		times: []string{"review=" + at("11:30")},
		want:  []string{"10", "0", "50", "0", "0"}, minutes: "60", spans: "10-60"},
	{name: "a tell at the merge is no fixing", start: at("10:00"), merged: at("11:00"),
		pr:    prWith(at("10:10"), "", ""),
		times: []string{"tell:findings=" + at("11:00")},
		want:  []string{"10", "0", "50", "0", "0"}, minutes: "60", spans: "10-60"},
	{name: "unparsed times, checks and commits are dropped", start: at("10:00"), merged: at("11:00"),
		pr:    prWith(at("10:10"), "bad/also-bad/SUCCESS;onlyone;"+run(at("10:20"), at("10:15"), "SUCCESS"), ";bad"),
		times: []string{"nonsense", "review=", "tell:findings=not-a-time"},
		want:  []string{"10", "0", "50", "0", "0"}, minutes: "60", spans: "10-60"},
	{name: "times with offsets and fractions", start: "2026-03-01T11:00:00.250+01:00", merged: "2026-03-01T03:30:00-07:00",
		pr:    prWith("2026-03-01T10:05:00.750000Z", "2026-03-01T05:20:00+05:00/2026-03-01T10:25:00Z", "2026-03-01T03:12:00"),
		times: []string{"tell:findings=2026-03-01T10:10:00+00:00"},
		want:  []string{"0", "23", "5", "2", "0"}, minutes: "30", spans: "25-30"},
	{name: "no creation time: a stub PR, as Parsed gives it", start: at("10:00"), merged: at("11:00"), pr: PR{URL: pr1, State: "OPEN"},
		want: []string{"", "", "", "", ""}, minutes: "60", spans: ""},
	{name: "merged before the start", start: at("10:00"), merged: at("09:50"), pr: prWith(at("10:10"), "", ""),
		want: []string{"", "", "", "", ""}, minutes: "", spans: ""},
	{name: "a merge at the start", start: at("10:00"), merged: at("10:00"), pr: prWith(at("10:10"), "", ""),
		want: []string{"0", "0", "0", "0", "0"}, minutes: "0", spans: ""},
}

type runEndCase struct {
	start, end string
	want       float64
	ok         bool
}

var runEndCases = []runEndCase{
	{at("10:00"), at("10:05"), 1772359500, true},
	{at("10:00"), "", 1772359200, true}, // a commit status: no completedAt
	{"", "", 0, false},
	{year, "", 0, false},
	{"1970-01-01T00:00:00Z", "", 0, false},
	{at("10:00"), year, 0, false},
	{"bad", at("10:05"), 1772359500, true},
}

type greenCase struct {
	name, checks string
	want         float64
	ok           bool
}

var greenCases = []greenCase{
	{"no entry", "", 0, false},
	{"every entry green", run(at("10:00"), at("10:05"), "SUCCESS") + ";" + run(at("10:01"), at("10:07"), "NEUTRAL"), 1772359620, true},
	{"a cached record with no conclusion", at("10:00") + "/" + at("10:05"), 0, false},
	{"an empty conclusion", run(at("10:00"), at("10:05"), ""), 0, false},
	{"a commit status with no completedAt", run(at("10:03"), "", "SUCCESS") + ";" + run(at("10:00"), at("10:02"), "SKIPPED"), 1772359380, true},
	{"one entry failed", run(at("10:00"), at("10:05"), "SUCCESS") + ";" + run(at("10:00"), at("10:06"), "FAILURE"), 0, false},
	{"a green entry with no end", run(year, "", "SUCCESS") + ";" + run(at("10:00"), at("10:05"), "SUCCESS"), 0, false},
	{"no time at all", run("", "", "SUCCESS"), 0, false},
	{"a head green before its PR opened", run(at("09:20"), at("09:30"), "SUCCESS"), 1772357400, true},
	{"a conclusion in lower case", run(at("10:00"), at("10:05"), "success"), 0, false},
	{"a trailing separator", run(at("10:00"), at("10:05"), "SUCCESS") + ";", 1772359500, true},
	{"four fields", run(at("10:00"), at("10:05"), "SUCCESS") + "/x", 0, false},
}

// If someone changes how a time reads (the Z, a naive time's zone, the rounding to a float), this
// goes red.
func TestSecs(t *testing.T) {
	zoneForTests(t)
	for _, c := range secsCases {
		got, ok := Secs(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("Secs(%q) = %v, %v; want %v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

// If someone rounds halves away from zero, or lets an end before the start through, this goes red.
func TestMinutes(t *testing.T) {
	zoneForTests(t)
	for _, c := range minutesCases {
		if got := Minutes(c.start, c.end); got != c.want {
			t.Errorf("Minutes(%q, %q) = %q; want %q", c.start, c.end, got, c.want)
		}
	}
}

// If someone keeps an entry with no space, or stops padding a stub, this goes red.
func TestParsed(t *testing.T) {
	for _, c := range parsedCases {
		if got := Parsed(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Parsed(%q) = %q; want %q", c.in, got, c.want)
		}
	}
}

// If someone takes the first PR pulls names, splits pulls only at ASCII spaces, or lets the first of
// two PRs with one key stand, this goes red.
func TestPROf(t *testing.T) {
	for _, c := range prOfCases {
		if got := PROf(c.prs, c.pulls); got != c.want {
			t.Errorf("PROf(%q, %q) = %q; want %q", c.prs, c.pulls, got, c.want)
		}
	}
}

// If someone lets a time at t end its own fixing, this goes red.
func TestFixedAt(t *testing.T) {
	for _, c := range fixedAtCases {
		if got := FixedAt(c.t, c.commits, c.ends); got != c.want {
			t.Errorf("FixedAt(%v, %v, %v) = %v; want %v", c.t, c.commits, c.ends, got, c.want)
		}
	}
}

// If someone reorders Precedence (ci above fixing), keeps a run that starts at year 1, or rounds each
// piece on its own, this goes red. Each case's parts also sum to Minutes(start, merged), or are all
// empty.
func TestTimeInState(t *testing.T) {
	zoneForTests(t)
	for _, c := range phaseCases {
		got := TimeInState(c.start, c.merged, c.pr, c.times)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: TimeInState = %q; want %q", c.name, got, c.want)
		}
		if m := Minutes(c.start, c.merged); m != c.minutes {
			t.Errorf("%s: Minutes = %q; want %q", c.name, m, c.minutes)
		}
		if sum, ok := sumOf(got); ok && strconv.Itoa(sum) != Minutes(c.start, c.merged) {
			t.Errorf("%s: parts %q sum to %d, not Minutes %q", c.name, got, sum, Minutes(c.start, c.merged))
		} else if !ok && !slices.Equal(got, make([]string, len(got))) {
			t.Errorf("%s: parts %q are neither all whole numbers nor all empty", c.name, got)
		}
	}
}

// If someone drops a review-wait piece, cuts the spans apart from TimeInState's cut, or fills them
// where review_wait_min is empty, this goes red: on every phase case the spans are the hand-checked
// ones, and their pieces sum to the case's review_wait_min to the minute.
func TestReviewWaitSpans(t *testing.T) {
	zoneForTests(t)
	review := slices.Index(report.Phases(), reviewWait)
	for _, c := range phaseCases {
		got := ReviewWaitSpans(c.start, c.merged, c.pr, c.times)
		if got != c.spans {
			t.Errorf("%s: ReviewWaitSpans = %q; want %q", c.name, got, c.spans)
		}
		if c.want[review] == "" {
			if got != "" {
				t.Errorf("%s: review_wait_min is empty, but the spans are %q", c.name, got)
			}
			continue
		}
		if sum, ok := phasesSpansSum(got); !ok || strconv.Itoa(sum) != c.want[review] {
			t.Errorf("%s: spans %q sum to %d (read %v), not review_wait_min %q", c.name, got, sum, ok, c.want[review])
		}
	}
}

// If the spans and review_wait_min came from two cuts, moving a review event could move one and not
// the other, and this goes red: the review at 10:45 moves to 10:50, and both gain the same 5 minutes.
func TestReviewWaitSpansMoveWithTheReview(t *testing.T) {
	zoneForTests(t)
	review := slices.Index(report.Phases(), reviewWait)
	pr := prWith(at("10:10"), run(at("10:30"), at("10:35"), "SUCCESS"), at("10:12")+";"+at("10:27"))
	for _, c := range []struct{ review, minutes, spans string }{
		{at("10:45"), "23", "10-20;27-30;35-45"},
		{at("10:50"), "28", "10-20;27-30;35-50"},
	} {
		times := []string{"tell:findings=" + at("10:20"), "review=" + c.review}
		if got := TimeInState(at("10:00"), at("11:00"), pr, times)[review]; got != c.minutes {
			t.Errorf("review at %s: review_wait_min = %q; want %q", c.review, got, c.minutes)
		}
		if got := ReviewWaitSpans(at("10:00"), at("11:00"), pr, times); got != c.spans {
			t.Errorf("review at %s: ReviewWaitSpans = %q; want %q", c.review, got, c.spans)
		}
	}
}

// If someone gives a piece to a phase lower in the order, keeps a piece that rounds to no minutes,
// or stops joining touching pieces of one phase, this goes red. Over 0 to 10 minutes: a covers 0 to
// 5, b covers 4:10 to 4:20 (which rounds to no minutes) and c covers 0 to 1, below a in the order.
func TestPieces(t *testing.T) {
	spans := map[string][]Span{"a": {{0, 300}}, "b": {{250, 260}}, "c": {{0, 60}}}
	got := Pieces(0, 600, spans, []string{"b", "a", "c"})
	if want := []Piece{{"a", 0, 5}, {"", 5, 10}}; !slices.Equal(got, want) {
		t.Errorf("Pieces = %v; want %v", got, want)
	}
}

// phasesSpansSum is the minutes of a review_wait_spans value: each <from>-<to> piece's to less its
// from, false when a piece does not read or runs backwards. An empty value is no pieces.
func phasesSpansSum(spans string) (int, bool) {
	if spans == "" {
		return 0, true
	}
	sum := 0
	for _, p := range strings.Split(spans, ";") {
		from, to, ok := strings.Cut(p, "-")
		a, errA := strconv.Atoi(from)
		b, errB := strconv.Atoi(to)
		if !ok || errA != nil || errB != nil || b <= a {
			return 0, false
		}
		sum += b - a
	}
	return sum, true
}

// sumOf is the sum of parts, false when any is not a whole number.
func sumOf(parts []string) (int, bool) {
	sum := 0
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, false
		}
		sum += n
	}
	return sum, true
}

// If someone lets an end at year 1 fall back to the start, or takes a time at the epoch, this goes
// red.
func TestRunEnd(t *testing.T) {
	for _, c := range runEndCases {
		got, ok := RunEnd(c.start, c.end)
		if got != c.want || ok != c.ok {
			t.Errorf("RunEnd(%q, %q) = %v, %v; want %v, %v", c.start, c.end, got, ok, c.want, c.ok)
		}
	}
}

// If someone counts an entry with no conclusion as green, or lets another entry's end stand in for a
// green one with none, this goes red.
func TestGreenAt(t *testing.T) {
	for _, c := range greenCases {
		got, ok := GreenAt(c.checks)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: GreenAt(%q) = %v, %v; want %v, %v", c.name, c.checks, got, ok, c.want, c.ok)
		}
	}
}

// If someone changes Precedence's or Green's names or order from PRECEDENCE's and GREEN's, this goes
// red.
func TestPrecedenceAndGreen(t *testing.T) {
	if got, want := Precedence(), []string{"fixing", "ci", "review_wait", "merge_wait"}; !slices.Equal(got, want) {
		t.Errorf("Precedence() = %q; want %q", got, want)
	}
	if got, want := Green(), []string{"SUCCESS", "NEUTRAL", "SKIPPED"}; !slices.Equal(got, want) {
		t.Errorf("Green() = %q; want %q", got, want)
	}
}
