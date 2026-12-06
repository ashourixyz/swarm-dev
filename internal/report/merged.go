package report

// report.py's merged_prs (bin/lib/report.py:177,241-290): GITHUB, MERGED_DAYS, merged_prs and merged_pr,
// over the Go gh cache (internal/ghcache) and SearchMerged. Nothing runs them yet: until the switch,
// report.py's copy decides, and gh_cache.py stays beside the Go cache until report.py goes.

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"time"

	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// Github is report.py's GITHUB under re.match: a PR's URL, from its start, with owner/repo as its
// group. Python's \d, in a str pattern, is any decimal digit, so it is \p{Nd} here.
var Github = regexp.MustCompile(`^https://github\.com/([^/]+/[^/]+)/pull/\p{Nd}+`)

// MergedDays is report.py's MERGED_DAYS: MergedPRs keeps the PRs merged in the last this many days
// in the cache, or the window, if it starts earlier.
const MergedDays = 120

// mergedName is the name of a repo's merged-PR listing in the gh cache.
const mergedName = "merged"

// noDay is the day a cached PR whose mergedAt is no date keeps under: never old enough to drop.
const noDay = "9999-12-31"

// dayLen is the runes of a mergedAt's day, its YYYY-MM-DD.
const dayLen = len("YYYY-MM-DD")

// sinceBack is how many days before the newest cached day the next search starts, for a PR
// GitHub's search lists late.
const sinceBack = 1

// cutLine is the stderr line for a repo whose list came back GHLimit long: the repo and the oldest
// mergedAt of those lists, as Python's str of a datetime, or None when none of them parsed.
const cutLine = "rework: gh listed %d merged PRs of %s, its limit, so rework is unknown for its PRs merged before %s."

// mergedFields is the fields of a cached merged PR: mergedAt, title and body, paths.
const mergedFields = 3

// The years a Python datetime can hold: a cutoff whose UTC day is outside them raises OverflowError.
const (
	firstYear = 1
	lastYear  = 9999
)

// The seconds in an hour and a minute, for an offset as Python writes it.
const (
	secondsPerHour   = 60 * 60
	secondsPerMinute = 60
)

// noneText is Python's str(None), which cutLine names when no mergedAt of a cut list parsed.
const noneText = "None"

// errMerged starts every error MergedPRs gives: each is a point where report.py's merged_prs raises.
var errMerged = errors.New("report: merged_prs raises")

// Window is the days, YYYY-MM-DD and UTC as gh's merged: search reads them, MergedPRs lists the merged
// PRs of: Start to End, both included.
type Window struct {
	Start, End string
}

// Cutoff is the oldest mergedAt of a repo's lists that came back GHLimit long. Known is false where
// report.py keeps None: no mergedAt of those lists parsed.
type Cutoff struct {
	At    time.Time
	Known bool
}

// Merged is what MergedPRs gives. PRs is in the order merged_prs' dict holds them; Oldest is by the
// repo lowercased, as Python's str.lower lowers it. Notes are merged_prs' stderr lines, without their
// newline, for the caller to print, and hold what came before a gh failure or an error too.
type Merged struct {
	PRs    []MergedPR
	Oldest map[string]Cutoff
	Notes  []string
}

// IsMergedPR is report.py's merged_pr: whether a cached merged PR has what MergedPRs gives each, a
// list of its mergedAt, its title and body, and a list of paths. A cache with one that has not is
// rebuilt.
func IsMergedPR(v any) bool {
	l, ok := v.([]any)
	if !ok || len(l) != mergedFields {
		return false
	}
	_, okAt := l[0].(string)
	_, okText := l[1].(string)
	_, okPaths := l[2].([]any)
	return okAt && okText && okPaths
}

// MergedPRs is report.py's merged_prs: every PR of the repos the urls are in (Github), merged in w,
// with Oldest naming the repos whose list came back GHLimit long. A merged PR never changes, so each
// repo's are kept in cache (its ghcache Listing), and gh searches only from a day before the newest
// cached one's day. A list cut at GHLimit (the newest) leaves the days up to its oldest as the hole,
// searched again first on each run whose window reaches it, which notes the cut again while it is
// cut. The cache keeps MergedDays days, and a PR whose mergedAt is no date.
//
// It gives false when gh fails, as merged_prs gives None; the repos before that keep what they
// saved. It gives an error where merged_prs raises: a next in the cache that is no calendar day, a
// PR gh lists that is not an object or has no url, a hole dropped twice in one run (both searches
// are the hole and the first was not cut), a cutoff past a date's range in UTC, or a clock that does not read. Where merged_prs would format a title or
// body that is not a string, or keep a mergedAt or path that is not one, which gh never gives, it
// gives an error too.
func (g *GH) MergedPRs(cache ghcache.Cache, urls []string, w Window) (Merged, bool, error) {
	r := &mergedRun{gh: g, w: w, out: Merged{Oldest: map[string]Cutoff{}}, at: map[string]int{}}
	for _, repo := range repos(urls) {
		if ok, err := r.repo(cache, repo); !ok || err != nil {
			return r.out, false, err
		}
	}
	return r.out, true, nil
}

// mergedRun is one MergedPRs call: what it gives so far, and where each key is in out.PRs.
type mergedRun struct {
	gh  *GH
	w   Window
	out Merged
	at  map[string]int
}

// repo lists repo's merged PRs into r.out, as one turn of merged_prs' loop: false when gh fails.
func (r *mergedRun) repo(cache ghcache.Cache, repo string) (bool, error) {
	have := cache.Listing(ghcache.Key{Repo: repo, Name: mergedName}, r.w.Start, IsMergedPR)
	since, err := have.Since(sinceBack)
	if err != nil {
		return false, fmt.Errorf("%w: %w", errMerged, err)
	}
	hole, holeIn := have.HoleIn(r.w.End)
	var spans [][2]string
	if holeIn {
		spans = append(spans, hole)
	}
	if since <= r.w.End { // none when the cache holds every day up to the end
		spans = append(spans, [2]string{since, r.w.End})
	}
	lower := pyLower(repo)
	holeKept := holeIn // whether the cache has a hole for merged_prs' state.pop("hole") to drop
	for _, span := range spans {
		prs, ok := r.gh.SearchMerged(repo, span[0], span[1])
		if !ok {
			return false, nil
		}
		if holeIn && span == hole { // searched again: what it still leaves out is the hole now
			if !holeKept {
				return false, fmt.Errorf("%w: KeyError: the hole %s..%s is dropped twice", errMerged, hole[0], hole[1])
			}
			have.DropHole()
			holeKept = false
		}
		if err := keepListed(have, prs); err != nil {
			return false, err
		}
		if len(prs) >= GHLimit {
			if err := r.cut(have, lower, span, prs); err != nil {
				return false, err
			}
			holeKept = true
		}
	}
	if c, ok := r.out.Oldest[lower]; ok {
		before := noneText
		if c.Known {
			before = pyDatetime(c.At)
		}
		r.out.Notes = append(r.out.Notes, fmt.Sprintf(cutLine, GHLimit, repo, before))
	}
	if err := saveMerged(have); err != nil {
		return false, err
	}
	return true, r.inWindow(have)
}

// cut keeps the days a list GHLimit long left out (span's start up to its oldest mergedAt's UTC day,
// or all of span when none parsed) as the hole, and its oldest mergedAt in r.out.Oldest[lower].
func (r *mergedRun) cut(have *ghcache.Listing, lower string, span [2]string, prs []any) error {
	var cutoff time.Time
	found := false
	for _, p := range prs {
		at, _ := listedText(p.(pyjson.Object), "mergedAt") // keepListed has read every one
		if t, ok := MergeTime(at); ok && (!found || t.Before(cutoff)) {
			cutoff, found = t, true
		}
	}
	old := r.out.Oldest[lower]
	if !found {
		r.out.Oldest[lower] = old // None, as oldest.get gives it, when the repo had none
		have.LeftOut(span[0], span[1])
		return nil
	}
	if !old.Known || cutoff.Before(old.At) {
		r.out.Oldest[lower] = Cutoff{At: cutoff, Known: true}
	}
	utc := cutoff.UTC()
	if utc.Year() < firstYear || utc.Year() > lastYear {
		return fmt.Errorf("%w: OverflowError: %s in UTC is out of a date's range", errMerged, pyDatetime(cutoff))
	}
	have.LeftOut(span[0], max(span[0], utc.Format(time.DateOnly)))
	return nil
}

// inWindow adds the cached PRs merged in r.w, and every one whose mergedAt is no date, to r.out.PRs:
// a key already there keeps its place and takes this value, as dict.update does.
func (r *mergedRun) inWindow(have *ghcache.Listing) error {
	for _, m := range have.Items() {
		v := m.Value.([]any) // IsMergedPR, or keepListed, made it so
		if d, ok := itemDay(v); ok && (d < r.w.Start || d > r.w.End) {
			continue
		}
		files := []string{}
		for _, f := range v[2].([]any) {
			s, ok := f.(string)
			if !ok {
				return fmt.Errorf("%w: the cached paths of %s hold %#v, not a path", errMerged, m.Key, f)
			}
			files = append(files, s)
		}
		pr := MergedPR{Key: m.Key, MergedAt: v[0].(string), Text: v[1].(string), Files: files}
		if i, ok := r.at[pr.Key]; ok {
			r.out.PRs[i] = pr
			continue
		}
		r.at[pr.Key] = len(r.out.PRs)
		r.out.PRs = append(r.out.PRs, pr)
	}
	return nil
}

// keepListed keeps each PR gh listed in the cache, by its PRKey, as its mergedAt ("" for none), its
// title and body joined by a newline, and the paths it changed, sorted.
func keepListed(have *ghcache.Listing, prs []any) error {
	for _, p := range prs {
		o, ok := p.(pyjson.Object)
		if !ok {
			return fmt.Errorf("%w: gh listed %#v, not a PR", errMerged, p)
		}
		u, _ := o.Get("url")
		url, ok := u.(string)
		if !ok {
			return fmt.Errorf("%w: gh listed a PR whose url is %#v", errMerged, u)
		}
		var text [3]string
		for i, field := range [3]string{"mergedAt", "title", "body"} {
			s, err := listedText(o, field)
			if err != nil {
				return err
			}
			text[i] = s
		}
		paths, err := listedPaths(o)
		if err != nil {
			return err
		}
		have.SetItem(PRKey(url), []any{text[0], text[1] + "\n" + text[2], paths})
	}
	return nil
}

// listedText is a listed PR's field as merged_prs' p.get(field) or "" reads it: "" for one Python
// takes as false, such as null.
func listedText(o pyjson.Object, field string) (string, error) {
	v, _ := o.Get(field)
	if !pyTruthy(v) {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%w: gh listed a PR whose %s is %#v, not a string", errMerged, field, v)
	}
	return s, nil
}

// listedPaths is the path of each of a listed PR's files, "" for a file with none, sorted.
func listedPaths(o pyjson.Object) ([]any, error) {
	v, _ := o.Get("files")
	if !pyTruthy(v) {
		return []any{}, nil
	}
	files, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: gh listed a PR whose files are %#v, not a list", errMerged, v)
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		fo, ok := f.(pyjson.Object)
		if !ok {
			return nil, fmt.Errorf("%w: gh listed a file %#v, not an object", errMerged, f)
		}
		path := ""
		if pv, has := fo.Get("path"); has {
			if path, ok = pv.(string); !ok {
				return nil, fmt.Errorf("%w: gh listed a file whose path is %#v", errMerged, pv)
			}
		}
		paths = append(paths, path)
	}
	sort.Strings(paths) // byte order is code point order for UTF-8, as Python sorts a str
	out := make([]any, len(paths))
	for i, p := range paths {
		out[i] = p
	}
	return out, nil
}

// saveMerged saves have, its next the newest day of a cached mergedAt (or next, when later), keeping
// MergedDays days; a PR whose mergedAt is no date is kept under noDay.
func saveMerged(have *ghcache.Listing) error {
	next := have.Next()
	for _, m := range have.Items() {
		if d, ok := itemDay(m.Value.([]any)); ok && d > next {
			next = d
		}
	}
	day := func(v any) string {
		if d, ok := itemDay(v.([]any)); ok {
			return d
		}
		return noDay
	}
	if err := have.Save(next, day, MergedDays); err != nil {
		return fmt.Errorf("%w: %w", errMerged, err)
	}
	return nil
}

// itemDay is a cached PR's merge day, the first dayLen runes of its mergedAt, and whether they are
// a day as gh_cache.py's DAY.match reads one.
func itemDay(v []any) (string, bool) {
	at, _ := v[0].(string)
	d := firstRunes(at, dayLen)
	return d, ghcache.Day(d)
}

// firstRunes is s[:n] as Python slices a str: its first n code points, or all of s.
func firstRunes(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// repos is the owner/repo of each URL Github matches, each once, sorted as Python sorts a str.
func repos(urls []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, u := range urls {
		if m := Github.FindStringSubmatch(u); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	return out
}

// pyTruthy is Python's bool() of a pyjson value: false for null, false, 0, "" and an empty list or
// object.
func pyTruthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case int64:
		return v != 0
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case pyjson.Object:
		return len(v) > 0
	}
	return true // a BigInt, past int64, is never 0
}

// pyDatetime is Python's str of an aware datetime: YYYY-MM-DD HH:MM:SS, .ffffff when it has
// microseconds, and its offset as ±HH:MM, with :SS when it has seconds.
func pyDatetime(t time.Time) string {
	s := fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d", t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second())
	if us := t.Nanosecond() / int(time.Microsecond); us != 0 {
		s += fmt.Sprintf(".%06d", us)
	}
	_, off := t.Zone()
	sign := '+'
	if off < 0 {
		sign, off = '-', -off
	}
	s += fmt.Sprintf("%c%02d:%02d", sign, off/secondsPerHour, off%secondsPerHour/secondsPerMinute)
	if sec := off % secondsPerMinute; sec != 0 {
		s += fmt.Sprintf(":%02d", sec)
	}
	return s
}
