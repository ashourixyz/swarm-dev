package ghcache

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// dayPattern is gh_cache.py's DAY under fullmatch. Python's \d, in a str pattern, is any Unicode
// decimal digit, so it is \p{Nd} here.
const dayPattern = `^\p{Nd}{4}-\p{Nd}{2}-\p{Nd}{2}$`

var dayRE = regexp.MustCompile(dayPattern)

// isoLayout is a day as date.isoformat writes it.
const isoLayout = "2006-01-02"

// The years a Python date can hold: outside them date arithmetic raises OverflowError.
const (
	firstYear = 1
	lastYear  = 9999
)

// lastDay stands for a window with no end, as gh_cache.py's hole_in does.
const lastDay = "9999-12-31"

// The members of a listing's file.
const (
	fromKey  = "from"
	nextKey  = "next"
	itemsKey = "items"
	holeKey  = "hole"
)

// Day reports whether s is a day as gh_cache.py's DAY.fullmatch reads one: four, two and two
// decimal digits, joined by hyphens. It does not check the day is in the calendar.
func Day(s string) bool {
	return dayRE.MatchString(s)
}

// IsHole reports whether h is a hole as gh_cache.py's is_hole reads one: a list of two days, the
// first no later than the second.
func IsHole(h any) bool {
	lo, hi, ok := holeBounds(h)
	return ok && Day(lo) && Day(hi) && lo <= hi
}

// holeBounds returns h's two strings when h is a list of exactly two.
func holeBounds(h any) (lo, hi string, ok bool) {
	l, isList := h.([]any)
	if !isList || len(l) != 2 {
		return "", "", false
	}
	lo, okLo := l[0].(string)
	hi, okHi := l[1].(string)
	return lo, hi, okLo && okHi
}

// Listing is an incremental listing's cache (a repo's merged PRs, its runs), one file, as
// gh_cache.py's Listing: its records (items, by key), the first day they hold whole (from), the
// newest day listed (next), and the days a listing cut at GitHub's limit left out (hole, while
// there is one). A file that does not read, starts after start, or holds a record valid rejects
// starts afresh (Fresh) from start. The state keeps the file's member order, and any member it
// does not know, so a save writes them back as gh_cache.py does.
type Listing struct {
	// Fresh is true when the listing started afresh rather than from the file.
	Fresh bool

	cache   Cache
	key     Key
	start   string
	state   pyjson.Object
	read    []byte // the state as read, sorted, so a save that changes nothing writes nothing
	readErr error  // set when the state as read does not encode; a save then always writes
}

// Listing reads k's listing for a window starting at start, keeping each record valid accepts.
func (c Cache) Listing(k Key, start string, valid func(any) bool) *Listing {
	l := &Listing{cache: c, key: k, start: start}
	if got, ok := c.Get(k).(pyjson.Object); ok && whole(got, start, valid) {
		l.state = got
	} else {
		l.Fresh = true
		l.state = pyjson.Object{{Key: fromKey, Value: start}, {Key: nextKey, Value: start}, {Key: itemsKey, Value: pyjson.Object{}}}
	}
	l.read, l.readErr = sortedJSON(l.state)
	return l
}

// whole reports whether got is a listing's file that start can carry on from, in gh_cache.py's order.
func whole(got pyjson.Object, start string, valid func(any) bool) bool {
	items, ok := member(got, itemsKey).(pyjson.Object)
	if !ok {
		return false
	}
	from, okFrom := member(got, fromKey).(string)
	next, okNext := member(got, nextKey).(string)
	if !okFrom || !Day(from) || !okNext || !Day(next) || from > start {
		return false
	}
	for _, m := range items {
		if !valid(m.Value) {
			return false
		}
	}
	h := member(got, holeKey)
	return h == nil || IsHole(h)
}

// Items returns the records, by key, in the order they were listed. Change them with SetItem and
// PopItem.
func (l *Listing) Items() pyjson.Object {
	items, _ := member(l.state, itemsKey).(pyjson.Object)
	return items
}

// SetItem keeps v as key's record, in key's place when it has one, as a dict assignment does.
func (l *Listing) SetItem(key string, v any) {
	l.state = setMember(l.state, itemsKey, setMember(l.Items(), key, v))
}

// PopItem drops key's record, if there is one.
func (l *Listing) PopItem(key string) {
	l.state = setMember(l.state, itemsKey, dropMember(l.Items(), key))
}

// Next is the newest day listed.
func (l *Listing) Next() string {
	return l.day(nextKey)
}

// DropHole forgets the hole, once the days it held are listed whole.
func (l *Listing) DropHole() {
	l.state = dropMember(l.state, holeKey)
}

// Since returns the day to list from: back days before next (for records listed late, or changed
// since), never before from; when the window starts after next, the cache then holds from start
// (the days between are never listed). It fails, as date.fromisoformat and date arithmetic raise,
// for a next that is no calendar day or a day out of a date's range.
func (l *Listing) Since(back int) (string, error) {
	next := l.Next()
	if l.start > next {
		l.state = setMember(l.state, fromKey, l.start)
	}
	d, err := parseDay(next)
	if err != nil {
		return "", err
	}
	day, err := addDays(d, -back)
	if err != nil {
		return "", err
	}
	return maxString(day, l.day(fromKey)), nil
}

// HoleIn returns the hole, to be listed again, when the window (start to end; an empty end has
// none) reaches it; false when there is none or it does not.
func (l *Listing) HoleIn(end string) ([2]string, bool) {
	lo, hi, ok := holeBounds(member(l.state, holeKey))
	if end == "" {
		end = lastDay
	}
	if !ok || lo > end || hi < l.start {
		return [2]string{}, false
	}
	return [2]string{lo, hi}, true
}

// LeftOut keeps lo to hi (days) as the hole, with any hole already kept: listed again on each run
// that reaches it.
func (l *Listing) LeftOut(lo, hi string) {
	holeLo, holeHi := lo, hi
	if a, b, ok := holeBounds(member(l.state, holeKey)); ok {
		holeLo, holeHi = a, b
	}
	l.state = setMember(l.state, holeKey, []any{minString(lo, holeLo), maxString(hi, holeHi)})
}

// Save writes the records and next, the day the next listing starts from (never before from),
// unless nothing changed, compared as json.dumps(sort_keys=True) compares. With keepDays not 0,
// it first drops the records whose day (day of the record) is older than keepDays days before
// clock.UTCNow's day, and older than start, moves from up past them, and drops a hole that ends
// before them. It fails only when the clock does or the day so far back is out of a date's range.
func (l *Listing) Save(next string, day func(any) string, keepDays int) error {
	if keepDays != 0 {
		if err := l.keep(day, keepDays); err != nil {
			return err
		}
	}
	l.state = setMember(l.state, nextKey, maxString(next, l.day(fromKey)))
	now, err := sortedJSON(l.state)
	if l.readErr != nil || err != nil || !bytes.Equal(now, l.read) {
		l.cache.Put(l.key, l.state)
	}
	return nil
}

// keep drops what Save's keepDays drops.
func (l *Listing) keep(day func(any) string, keepDays int) error {
	now, err := clock.UTCNow()
	if err != nil {
		return err
	}
	now = now.UTC()
	cut, err := addDays(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), -keepDays)
	if err != nil {
		return err
	}
	cut = minString(cut, l.start)
	kept := pyjson.Object{}
	for _, m := range l.Items() {
		if day(m.Value) >= cut {
			kept = append(kept, m)
		}
	}
	l.state = setMember(l.state, itemsKey, kept)
	l.state = setMember(l.state, fromKey, maxString(l.day(fromKey), cut))
	if _, hi, ok := holeBounds(member(l.state, holeKey)); ok && hi < cut {
		l.state = dropMember(l.state, holeKey)
	}
	return nil
}

// day returns the state's key member, a day string once the listing has started.
func (l *Listing) day(key string) string {
	s, _ := member(l.state, key).(string)
	return s
}

// parseDay reads s as date.fromisoformat reads a YYYY-MM-DD day: a calendar day in years 1 to 9999.
func parseDay(s string) (time.Time, error) {
	d, err := time.Parse(isoLayout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("ghcache: %q is no ISO day: %w", s, err)
	}
	if d.Year() < firstYear {
		return time.Time{}, fmt.Errorf("ghcache: %q is before year %d", s, firstYear)
	}
	return d, nil
}

// addDays returns d moved n days, as an ISO day, failing as Python's date arithmetic does outside
// years 1 to 9999.
func addDays(d time.Time, n int) (string, error) {
	got := d.AddDate(0, 0, n)
	if got.Year() < firstYear || got.Year() > lastYear {
		return "", fmt.Errorf("ghcache: %d days from %s is out of a date's range", n, d.Format(isoLayout))
	}
	return got.Format(isoLayout), nil
}

// sortedJSON is v as json.dumps(v, sort_keys=True) writes it: an Object's keys sorted at every level.
func sortedJSON(v any) ([]byte, error) {
	return pyjson.Encode(sortKeys(v))
}

// sortKeys copies v with each Object's keys in Python's sorted order. Go orders strings by their
// bytes, which for UTF-8 (and a lone surrogate's three-byte form) is the code point order Python
// sorts a str by.
func sortKeys(v any) any {
	switch v := v.(type) {
	case pyjson.Object:
		o := make(pyjson.Object, len(v))
		for i, m := range v {
			o[i] = pyjson.Member{Key: m.Key, Value: sortKeys(m.Value)}
		}
		sort.SliceStable(o, func(i, j int) bool { return o[i].Key < o[j].Key })
		return o
	case []any:
		l := make([]any, len(v))
		for i, x := range v {
			l[i] = sortKeys(x)
		}
		return l
	}
	return v
}

// member returns key's value in o, nil when o has none.
func member(o pyjson.Object, key string) any {
	v, _ := o.Get(key)
	return v
}

// setMember returns o with key holding v: in key's place when o has it, as a dict assignment
// keeps it, else last.
func setMember(o pyjson.Object, key string, v any) pyjson.Object {
	out := make(pyjson.Object, 0, len(o)+1)
	found := false
	for _, m := range o {
		if m.Key == key {
			m.Value, found = v, true
		}
		out = append(out, m)
	}
	if !found {
		out = append(out, pyjson.Member{Key: key, Value: v})
	}
	return out
}

// dropMember returns o without key.
func dropMember(o pyjson.Object, key string) pyjson.Object {
	out := make(pyjson.Object, 0, len(o))
	for _, m := range o {
		if m.Key != key {
			out = append(out, m)
		}
	}
	return out
}

func minString(a, b string) string {
	if b < a {
		return b
	}
	return a
}

func maxString(a, b string) string {
	if b > a {
		return b
	}
	return a
}
