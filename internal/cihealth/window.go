package cihealth

// window.go is flow_ci_health.py's run listing for the flaky tests: WindowRuns (window_runs), the
// repo's completed runs created in the window, kept in the gh cache's runs listing; ListRange
// (list_range); and ListRuns (list_runs). Every gh call goes through Capped, so a Stop comes back
// from each of them as Python raises it.
//
// Two errors are not Python's text: a cached next that is no calendar day (ghcache's Since, where
// date.fromisoformat raises a ValueError of its own words), and a pinned time the clock refuses
// (clock's, where float() raises). Neither comes from gh.

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// windowListing is the name of the runs listing in each repo's cache folder.
const windowListing = "runs"

// windowNoEnd stands for a window with no end, as window_runs' "9999-12-31".
const windowNoEnd = "9999-12-31"

// windowDayLen is how many characters of a created time make its day, as [:10] cuts it.
const windowDayLen = 10

// windowStaleAfter is how long a run may sit queued or waiting before it holds nothing: a runner
// that never came.
const windowStaleAfter = 24 * time.Hour

// windowStamp is a time as list_range's strftime("%Y-%m-%dT%H:%M:%SZ") writes it.
const windowStamp = "2006-01-02T15:04:05Z"

// windowQueued are the statuses a run waits in before it starts.
var windowQueued = map[string]bool{"queued": true, "waiting": true, "requested": true, "pending": true}

// The members of a run as GitHub's REST API gives it, and the hole's member of the listing.
const (
	windowID         = "id"
	windowRunAttempt = "run_attempt"
	windowCreated    = "created_at"
	windowHeadSha    = "head_sha"
	windowName       = "name"
	windowRuns       = "workflow_runs"
	windowTotal      = "total_count"
	windowHole       = "hole"
)

// Window is what WindowRuns gives: the window's completed runs, by gh run list's names, and whether
// that is all of them.
type Window struct {
	Runs  []pyjson.Object
	Whole bool
}

// Listed is what one WindowRuns run lists into: the repo, its runs listing, the days of the runs
// still running that the listings met (held), and the lines that say what gh left out.
type Listed struct {
	Repo  string
	Have  *ghcache.Listing
	Held  []string
	Lines *[]string
}

// Range is the days ListRange lists, Lo to Hi (no Hi: on), and Ask, gh's syntax for its first call,
// or "" to build it from the days.
type Range struct {
	Lo, Hi, Ask string
}

// RunList is one paginated listing's runs, those with a created time, and how many GitHub has
// (Total, an int, a big int or a bool as json.loads read it, the largest of the pages' counts and
// the runs' own count, the first of equals).
type RunList struct {
	Runs  []pyjson.Object
	Total any
}

// WindowRuns is the repo's completed runs created in the window (created, gh's syntax: >=<day> or
// <day>..<day>), by gh run list's names, with a run's last conclusion, and whether that is all of
// them; a line in lines when gh cannot list them all, and nil when gh cannot list them.
//
// Completed runs are kept in the cache's runs listing, RunDays of them. With nothing cached the
// window is listed; after that only from RelistDays before the newest cached day (a run rerun since
// then is read again; a rerun keeps its run's created day, so one created before that is not), or
// from the oldest day with a run still running. The window is served from the cache. What a listing
// cut at GitHub's 1000 left out (ListRange) is kept as the cache's hole, and listed again first on
// each run whose window reaches it, saying so again while it is cut.
//
// What was listed is saved, after a Stop too, which comes back as its error. A listing left part
// way (a hole) moves the next listing's day on by nothing.
func (s *State) WindowRuns(repo, created string, lines *[]string) (*Window, error) {
	start, end, _ := strings.Cut(strings.TrimPrefix(created, ">="), "..")
	have := s.Cache.Listing(ghcache.Key{Repo: repo, Name: windowListing}, start, CachedRun)
	lo := start
	if !have.Fresh {
		var err error
		if lo, err = have.Since(RelistDays); err != nil {
			return nil, err
		}
	}
	l := &Listed{Repo: repo, Have: have, Lines: lines}
	last := have.Next()
	got, finished, err := s.windowList(l, created, lo, end)
	served := windowServed(have, start, end)
	if saveErr := have.Save(windowNext(l.Held, have, last, finished), windowRunDay, RunDays); saveErr != nil {
		return nil, saveErr
	}
	if err != nil || got == nil {
		return nil, err
	}
	got.Runs = served
	return got, nil
}

// windowList lists the hole the window reaches, then lo to end, as window_runs' try block does: the
// Window with its whole alone (nil when gh cannot list a range), and whether it got to the end.
func (s *State) windowList(l *Listed, created, lo, end string) (*Window, bool, error) {
	hole, isHole := l.Have.HoleIn(end) // first, so a hole the listing below cuts again is kept
	var ranges []Range
	if isHole {
		ranges = append(ranges, Range{Lo: hole[0], Hi: hole[1]})
	}
	if end == "" || lo <= end {
		ask := ""
		if l.Have.Fresh {
			ask = created
		}
		ranges = append(ranges, Range{Lo: lo, Hi: end, Ask: ask})
	}
	got, holeKept := &Window{Whole: true}, isHole
	for _, r := range ranges {
		left, ok, err := s.ListRange(l, r)
		if err != nil || !ok {
			return nil, false, err
		}
		if isHole && r.Lo == hole[0] && r.Hi == hole[1] { // listed again: what it still leaves out is the hole now
			if !holeKept { // Python's state.pop("hole") raises once a range equal to it dropped it
				return nil, false, readsKeyError(windowHole)
			}
			l.Have.DropHole()
			holeKept = false
		}
		if len(left) > 0 {
			l.Have.LeftOut(left[0], left[1])
			holeKept, got.Whole = true, false
		}
	}
	return got, true, nil
}

// windowServed is the cached runs created from start to end (no end: on), in the listing's order.
func windowServed(have *ghcache.Listing, start, end string) []pyjson.Object {
	if end == "" {
		end = windowNoEnd
	}
	served := []pyjson.Object{}
	for _, m := range have.Items() {
		r := m.Value.(pyjson.Object) // CachedRun or ListRange made each one
		if day := windowRunDay(r); start <= day && day <= end {
			served = append(served, r)
		}
	}
	return served
}

// windowNext is the day the next listing starts from: the oldest day held by a run still running,
// else the newest of the cached days and last (the newest day listed before); and no later than
// last when the listing did not finish.
func windowNext(held []string, have *ghcache.Listing, last string, finished bool) string {
	var newest string
	if len(held) > 0 {
		newest = held[0]
		for _, d := range held[1:] {
			newest = min(newest, d)
		}
	} else {
		newest = last
		for _, m := range have.Items() {
			newest = max(newest, windowRunDay(m.Value))
		}
	}
	if !finished {
		return min(newest, last)
	}
	return newest
}

// windowRunDay is a cached run's created day.
func windowRunDay(r any) string {
	created, _ := r.(pyjson.Object).Get(readsCreatedAt) // CachedRun said it is a string
	return windowDay(created.(string))
}

// windowDay is the first windowDayLen characters of s, as Python's s[:10] counts them: a lone
// surrogate's three-byte form, as pyjson decodes one, is one.
func windowDay(s string) string {
	i := 0
	for n := 0; n < windowDayLen && i < len(s); n++ {
		_, size := utf8.DecodeRuneInString(s[i:])
		if size == 1 && len(s) >= i+3 && s[i] == 0xed && s[i+1] >= 0xa0 && s[i+1] <= 0xbf {
			size = 3
		}
		i += size
	}
	return s[:i]
}

// ListRange lists the runs created r.Lo to r.Hi into l's listing (r.Ask, gh's syntax, for its first
// call), adding to l.Held the days of runs still running. A listing cut at GitHub's 1000 (the newest)
// is listed again up to the oldest day it reached, until whole: it then gives no days. When a day
// holds more than the 1000, or a call gets no further, a line in l.Lines says so and it gives
// [r.Lo, that day], the days left out. It gives false when gh cannot list them.
func (s *State) ListRange(l *Listed, r Range) ([]string, bool, error) {
	now, err := clock.UTCNow()
	if err != nil {
		return nil, false, err
	}
	// A run queued or waiting for over a day (a runner that never came) holds nothing.
	stale := now.Add(-windowStaleAfter).Format(windowStamp)
	lo, hi, top := r.Lo, r.Hi, r.Hi
	for {
		call := r.Ask
		if call == "" || hi != top {
			call = ">=" + lo
			if hi != "" {
				call = lo + ".." + hi
			}
		}
		got, err := s.ListRuns(l.Repo, call, l.Lines)
		if err != nil || got == nil {
			return nil, false, err
		}
		windowKeep(l, got.Runs, stale)
		if windowAtLeast(len(got.Runs), got.Total) {
			return []string{}, true, nil
		}
		oldest := lo
		for i, run := range got.Runs {
			day := windowCreatedDay(run)
			if i == 0 || day < oldest {
				oldest = day
			}
		}
		if oldest <= lo || (hi != "" && oldest >= hi) { // a day of over 1000 runs, or no way on
			total, _ := readsStr(got.Total) // an int or a bool: readsStr writes each
			said := "flaky tests: gh listed " + strconv.Itoa(len(got.Runs)) + " of the " + total + " runs of " + l.Repo +
				" created " + call + ", the newest; the rest are left out"
			if !windowHas(*l.Lines, said) {
				*l.Lines = append(*l.Lines, said)
			}
			return []string{lo, max(lo, oldest)}, true, nil
		}
		hi = oldest
	}
}

// windowKeep keeps one listing's runs in l's listing: each run not completed is dropped (a run listed
// again while a rerun of it runs is no longer done), each completed one with an int id and attempt
// kept by gh run list's names, and the day of each still running that is not stale added to l.Held.
func windowKeep(l *Listed, runs []pyjson.Object, stale string) {
	for _, r := range runs {
		if !readsIsCompleted(r) {
			id, _ := r.Get(windowID)
			// A list or object id, which GitHub never sends, drops nothing, where Python drops its repr.
			if key, err := readsStr(id); err == nil {
				l.Have.PopItem(key)
			}
		}
	}
	for _, r := range runs {
		id, _ := r.Get(windowID)
		attempt, _ := r.Get(windowRunAttempt)
		if !readsIsCompleted(r) || !readsIsInt(id) || !readsIsInt(attempt) {
			continue
		}
		key, _ := readsStr(id) // an int or a bool: readsStr writes each
		created, _ := r.Get(windowCreated)
		sha, _ := r.Get(windowHeadSha)
		name, _ := r.Get(windowName)
		event, _ := r.Get(readsEvent)
		conclusion, _ := r.Get(readsConclusion)
		l.Have.SetItem(key, pyjson.Object{
			{Key: readsIDKey, Value: id}, {Key: readsHeadSha, Value: sha}, {Key: readsWorkflow, Value: name},
			{Key: readsEvent, Value: event}, {Key: readsConclusion, Value: conclusion}, {Key: readsAttemptKey, Value: attempt},
			{Key: readsCreatedAt, Value: created},
		})
	}
	for _, r := range runs {
		if readsIsCompleted(r) {
			continue
		}
		status, _ := r.Get(readsStatus)
		text, _ := status.(string)
		created, _ := r.Get(windowCreated)
		if windowQueued[text] && created.(string) < stale { // ListRuns kept only runs with a created string
			continue
		}
		l.Held = append(l.Held, windowCreatedDay(r))
	}
}

// windowCreatedDay is a listed run's created day; ListRuns kept only runs whose created time is a
// string.
func windowCreatedDay(r pyjson.Object) string {
	created, _ := r.Get(windowCreated)
	return windowDay(created.(string))
}

// windowHas reports whether lines holds line.
func windowHas(lines []string, line string) bool {
	for _, l := range lines {
		if l == line {
			return true
		}
	}
	return false
}

// ListRuns is one paginated listing of the runs created ask (gh's syntax), through Capped under
// LogSeconds: its runs and how many GitHub has, or nil and a line in lines when gh cannot list them.
// It fails as Python's iteration does for a page whose workflow_runs is a number or true.
func (s *State) ListRuns(repo, ask string, lines *[]string) (*RunList, error) {
	answer, err := s.Capped(LogSeconds, report.JSON, "api", "--paginate", "--slurp",
		"repos/"+repo+"/actions/runs?created="+windowQuote(ask)+"&per_page=100")
	if err != nil {
		return nil, err
	}
	list, ok := answer.([]any)
	if !ok {
		*lines = append(*lines, "flaky tests: left out the runs of "+repo+" created "+ask+": "+
			report.Control.ReplaceAllString(s.GH.Error, ""))
		return nil, nil
	}
	got := &RunList{Runs: []pyjson.Object{}}
	var totals []any
	for _, p := range list {
		page, isPage := p.(pyjson.Object)
		if !isPage {
			continue
		}
		runs, err := windowPageRuns(page)
		if err != nil {
			return nil, err
		}
		for _, r := range runs {
			if o, isRun := r.(pyjson.Object); isRun {
				if created, _ := o.Get(windowCreated); windowIsString(created) {
					got.Runs = append(got.Runs, o)
				}
			}
		}
		if t, _ := page.Get(windowTotal); readsIsInt(t) {
			totals = append(totals, t)
		}
	}
	totals = append(totals, int64(len(got.Runs)))
	got.Total = totals[0]
	for _, t := range totals[1:] { // the first of equals, as max gives it
		if windowCmp(t, got.Total) > 0 {
			got.Total = t
		}
	}
	return got, nil
}

// windowPageRuns is a page's workflow_runs as `p.get("workflow_runs") or []` iterates: nothing for an
// empty value, a list's items, a string's characters and an object's keys (none of them a run), and
// an error for any other value, which Python cannot iterate.
func windowPageRuns(page pyjson.Object) ([]any, error) {
	v, _ := page.Get(windowRuns)
	if !readsTruthy(v) {
		return nil, nil
	}
	switch x := v.(type) {
	case []any:
		return x, nil
	case string, pyjson.Object:
		return nil, nil
	}
	return nil, errors.New("'" + readsTypeName(v) + "' object is not iterable")
}

func windowIsString(v any) bool {
	_, ok := v.(string)
	return ok
}

// windowAtLeast reports whether n >= total, an int, a big int or a bool.
func windowAtLeast(n int, total any) bool {
	return windowCmp(int64(n), total) >= 0
}

// windowCmp compares two ints as json.loads reads them (an int64, a big int's digits, or a bool):
// -1, 0 or 1 as a is less than, equal to or more than b.
func windowCmp(a, b any) int {
	x, _ := readsNumber(a) // each is an int: its decimal digits, with a - when negative
	y, _ := readsNumber(b)
	negX, negY := strings.HasPrefix(x, "-"), strings.HasPrefix(y, "-")
	if negX != negY {
		if negX {
			return -1
		}
		return 1
	}
	x, y = strings.TrimPrefix(x, "-"), strings.TrimPrefix(y, "-")
	c := cmp.Compare(len(x), len(y))
	if c == 0 {
		c = strings.Compare(x, y)
	}
	if negX {
		return -c
	}
	return c
}

// windowSafe are the bytes urllib.parse.quote leaves as they are, with its default safe "/".
const windowSafe = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_.-~/"

// windowQuote is urllib.parse.quote(s): each byte of s's UTF-8 not in windowSafe as %XX.
func windowQuote(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; strings.IndexByte(windowSafe, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
