// Package recurring holds bin/lib/recurring.py's counting rules and retro_recurring.py's list as Go:
// the kinds of finding fixed (or escaped) on many distinct PRs in a window of days, outcomes' recurring
// block and retro's recurring section. git.go holds recurring.py's git half, the board log and the
// check story lookup, through iface.Repo. Nothing runs it yet. outcomes_join.py, recurring.py and
// retro_recurring.py move to it together, and the Python goes then. Its test holds the answers the
// Python gave, recorded once, so it needs no python3 and outlives the .py files.
//
// A day here is a time.Time at midnight UTC, as FindingDay gives one, and today is always an argument.
package recurring

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/report"
)

// fold is recurring.py's FOLD: one kind under several names, each counting as the kind it maps to.
// retro's recurring section folds by it; outcomes' block does not.
var fold = map[string]string{
	"docs-misstate-code": "docs", "stale-docs": "docs", "docs-stale": "docs",
	"test-coverage": "test-gap", "missing-case": "test-gap",
}

// Fold is fold(kind): the kind a finding's kind counts as, its fold entry or itself.
func Fold(kind string) string {
	if k, ok := fold[kind]; ok {
		return k
	}
	return kind
}

// FoldGroup is fold_group(kind): every name that folds into the kind, the kind itself among them, in
// name order.
func FoldGroup(kind string) []string {
	names := []string{kind}
	for k, v := range fold {
		if v == kind && k != kind {
			names = append(names, k)
		}
	}
	slices.Sort(names)
	return names
}

// dayLen is the length of a YYYY-MM-DD day, and dayDashes where its dashes sit.
const dayLen = len(time.DateOnly)

var dayDashes = []int{4, 7}

// minYear is the first year Python's date takes; time.Parse also takes year 0.
const minYear = 1

// FindingDay is finding_day(s, today): the day s names, and false when s is not YYYY-MM-DD in ASCII
// digits, names no real day (2026-02-30, year 0) or names a day after today. Python's \d matches any
// Unicode digit, but date.fromisoformat then refuses one that is not ASCII, so both refuse it.
func FindingDay(s string, today time.Time) (time.Time, bool) {
	if len(s) != dayLen {
		return time.Time{}, false
	}
	for i := 0; i < dayLen; i++ {
		if slices.Contains(dayDashes, i) != (s[i] == '-') || (s[i] != '-' && (s[i] < '0' || s[i] > '9')) {
			return time.Time{}, false
		}
	}
	d, err := time.Parse(time.DateOnly, s)
	if err != nil || d.Year() < minYear || d.After(today) {
		return time.Time{}, false
	}
	return d, true
}

// Fix is one fixed or escaped finding: its day, its kind and its PR's key (report.PRKey).
type Fix struct {
	Day  time.Time
	Kind string
	PR   string
}

// DatedFixes is dated_fixes(findings, today): path's fixed and escaped rows (report's FixedRows) as
// fixes, leaving out a row whose day FindingDay refuses. A read's error is FixedRows' own.
func DatedFixes(r report.Findings, path string, today time.Time) ([]Fix, error) {
	rows, err := r.FixedRows(path)
	if err != nil {
		return nil, err
	}
	var fixes []Fix
	for _, f := range rows {
		if d, ok := FindingDay(f[0], today); ok {
			fixes = append(fixes, Fix{Day: d, Kind: f[1], PR: report.PRKey(f[2])})
		}
	}
	return fixes, nil
}

// Span is the days from Since up to, not including, Until.
type Span struct {
	Since, Until time.Time
}

// holds is whether day d is in the span.
func (s Span) holds(d time.Time) bool { return !d.Before(s.Since) && d.Before(s.Until) }

// Through is the span from since through today, today among its days.
func Through(since, today time.Time) Span { return Span{Since: since, Until: today.AddDate(0, 0, 1)} }

// PRsBetween is prs_between(fixes, kind, since, until): the distinct PRs the kind was fixed on in s.
func PRsBetween(fixes []Fix, kind string, s Span) int {
	prs := map[string]bool{}
	for _, f := range fixes {
		if f.Kind == kind && s.holds(f.Day) {
			prs[f.PR] = true
		}
	}
	return len(prs)
}

// Count is a kind and the distinct PRs it was fixed on.
type Count struct {
	Kind string
	PRs  int
}

// Recurring is recurring(fixes, since, until, min_prs): every kind fixed on minPRs or more distinct
// PRs in s, most PRs first, then by kind.
func Recurring(fixes []Fix, s Span, minPRs int) []Count {
	prs := map[string]map[string]bool{}
	var kinds []string
	for _, f := range fixes {
		if !s.holds(f.Day) {
			continue
		}
		if prs[f.Kind] == nil {
			prs[f.Kind] = map[string]bool{}
			kinds = append(kinds, f.Kind)
		}
		prs[f.Kind][f.PR] = true
	}
	var out []Count
	for _, k := range kinds {
		if n := len(prs[k]); n >= minPRs {
			out = append(out, Count{Kind: k, PRs: n})
		}
	}
	slices.SortFunc(out, func(a, b Count) int { return cmp.Or(cmp.Compare(b.PRs, a.PRs), strings.Compare(a.Kind, b.Kind)) })
	return out
}

// Check is a kind's check story, as check_story gives it: the merged story with `checks: <kind>` and
// the day a merge deleted it from the board.
type Check struct {
	Slug string
	Day  time.Time
}

// Lookup is check_story(board, kind) over one board: the kind's check story, and false when it has none.
type Lookup func(kind string) (Check, bool)

// Window is the block's window: the days days that end on Today, and the fewest PRs a kind needs.
type Window struct {
	Today  time.Time
	Days   int
	MinPRs int
}

// secondsPerDay turns a gap in Unix seconds between two days into days.
const secondsPerDay = 24 * 60 * 60

// daysFrom is (b - a).days for days a and b. Unix seconds hold every year a day can name, where
// time.Sub saturates past 292 years.
func daysFrom(a, b time.Time) int { return int((b.Unix() - a.Unix()) / secondsPerDay) }

// Block is block(fixes, board, today, days, min_prs), with check in place of the board: outcomes'
// recurring block as lines. A header, then every kind fixed on MinPRs or more PRs in the last Days
// days (today among them), most PRs first. Once a kind's check story merged, its PRs in the Days
// before that day and in the Days from it follow, the second as <n>/<covered>d while fewer days than
// that have passed. Nil when no kind recurs.
func Block(fixes []Fix, check Lookup, w Window) []string {
	kinds := Recurring(fixes, Through(w.Today.AddDate(0, 0, 1-w.Days), w.Today), w.MinPRs)
	if len(kinds) == 0 {
		return nil
	}
	days := strconv.Itoa(w.Days)
	lines := []string{strings.Join([]string{"recurring", "prs_" + days + "d", "check", "check_merged", "before_" + days + "d", "since_" + days + "d"}, "\t")}
	for _, k := range kinds {
		row := []string{k.Kind, strconv.Itoa(k.PRs), "", "", "", ""}
		if c, ok := check(k.Kind); ok {
			since := strconv.Itoa(PRsBetween(fixes, k.Kind, Span{Since: c.Day, Until: c.Day.AddDate(0, 0, w.Days)}))
			if covered := max(0, daysFrom(c.Day, w.Today)+1); covered < w.Days {
				since = fmt.Sprintf("%s/%dd", since, covered)
			}
			before := PRsBetween(fixes, k.Kind, Span{Since: c.Day.AddDate(0, 0, -w.Days), Until: c.Day})
			row = []string{k.Kind, strconv.Itoa(k.PRs), c.Slug, c.Day.Format(time.DateOnly), strconv.Itoa(before), since}
		}
		lines = append(lines, strings.Join(row, "\t"))
	}
	return lines
}

// retroMinPRs is retro_recurring.py's MIN_PRS: the fewest PRs a folded kind needs to be listed.
const retroMinPRs = 3

// RetroRows is retro_recurring.py's body: retro's recurring section as lines, over fixes from
// DatedFixes and the span from the window's day through today (Through). The fixes from that day on
// are folded (Fold), and each folded kind on retroMinPRs or more PRs is listed, most PRs first, unless
// check finds a check story for a name in its group (FoldGroup). A line is `<kind>: <n> PRs, as <the
// names seen>`. With none, it is the one line that says so.
func RetroRows(fixes []Fix, check Lookup, s Span) []string {
	names := map[string]map[string]bool{}
	var folded []Fix
	for _, f := range fixes {
		if f.Day.Before(s.Since) {
			continue
		}
		k := Fold(f.Kind)
		if names[k] == nil {
			names[k] = map[string]bool{}
		}
		names[k][f.Kind] = true
		folded = append(folded, Fix{Day: f.Day, Kind: k, PR: f.PR})
	}
	var lines []string
	for _, c := range Recurring(folded, s, retroMinPRs) {
		if !hasCheck(check, FoldGroup(c.Kind)) {
			lines = append(lines, fmt.Sprintf("%s: %d PRs, as %s", c.Kind, c.PRs, strings.Join(slices.Sorted(maps.Keys(names[c.Kind])), ", ")))
		}
	}
	if len(lines) == 0 {
		return []string{fmt.Sprintf("no recurring kind without a check: none was fixed on %d or more PRs since %s and lacks a merged checks: story", retroMinPRs, s.Since.Format(time.DateOnly))}
	}
	return lines
}

// hasCheck is whether check finds a check story for any of names.
func hasCheck(check Lookup, names []string) bool {
	for _, n := range names {
		if _, ok := check(n); ok {
			return true
		}
	}
	return false
}
