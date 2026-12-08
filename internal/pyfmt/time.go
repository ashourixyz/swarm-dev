package pyfmt

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// timeDatetime is a Python datetime as the flow sections hold one. Python compares and subtracts
// two aware times by their instants and two naive times by their clock fields. A naive time has no
// instant until timestamp() or astimezone() reads its fields in time.Local, which can fail.
type timeDatetime struct {
	at     time.Time     // an aware time's instant, in UTC
	wall   time.Time     // the clock fields Python holds, in UTC so that no DST change moves them
	offset time.Duration // an aware time's offset east of UTC, to the microsecond as Python holds it
	aware  bool
	fold   int // a naive time's fold: 1 for the second reading of a clock that runs twice
}

// timeNaiveAware is a TypeError Python raises when one side of a comparison or a subtraction is
// naive and the other aware.
type timeNaiveAware string

func (e timeNaiveAware) Error() string { return string(e) }

// Python's two texts, which a section fails with where it compares, sorts or subtracts such a pair.
const (
	timeNaiveAwareCompare  timeNaiveAware = "can't compare offset-naive and offset-aware datetimes"
	timeNaiveAwareSubtract timeNaiveAware = "can't subtract offset-naive and offset-aware datetimes"
)

// The limits fromisoformat reads against.
const (
	timeMinChars  = 7 // CPython refuses a shorter string before it parses
	timeMinYear   = 1
	timeMaxYear   = 9999
	timeFracWidth = 6 // a fraction is cut, never rounded, to microseconds
	timeDay       = 24 * 60 * 60
	timeMaxFold   = timeDay // how far CPython probes for another reading of a naive time
	timeMicro     = 1_000_000
)

// timeFromISO is datetime.fromisoformat(s.replace("Z", "+00:00")) as python3 3.14 reads it, which
// is CPython's C parser translated rule by rule. It reads YYYY-MM-DD, YYYYMMDD and the ISO week
// forms, any one character, then HH[[:]MM[[:]SS[.|,fraction]]] with any number of fraction digits
// cut to microseconds, then an offset of HH[[:]MM[[:]SS]] under a day. A naive time has fold 0,
// and a date alone is midnight. It also takes what that parser lets through: T24:00 as the next midnight, offset
// minutes or seconds up to 99, and one stray character, or junk after a seventh fraction digit,
// before the offset. Earlier python3s differ: 3.11 to 3.13 refuse T24:00, and 3.12 reads a
// fraction of minutes. An offset may have a fraction of a second, which no Go zone holds, so an
// aware time keeps its offset apart from its instant.
func timeFromISO(s string) (timeDatetime, bool) {
	s = strings.ReplaceAll(s, "Z", "+00:00")
	if utf8.RuneCountInString(s) < timeMinChars {
		return timeDatetime{}, false
	}
	sep := timeSeparator(s)
	year, month, day, ok := timeDate(s, sep)
	if !ok {
		return timeDatetime{}, false
	}
	var clock [4]int // hour, minute, second, microsecond
	var offset time.Duration
	aware := false
	if sep < len(s) {
		_, size := utf8.DecodeRuneInString(s[sep:])
		if clock, offset, aware, ok = timeClock(s[sep+size:]); !ok {
			return timeDatetime{}, false
		}
	}
	wall, ok := timeWall(year, month, day, clock)
	if !ok {
		return timeDatetime{}, false
	}
	if !aware {
		return timeDatetime{wall: wall}, true
	}
	return timeDatetime{at: wall.Add(-offset), wall: wall, offset: offset, aware: true}, true
}

// timeAt is s[i], or 0 past its end, as CPython reads the NUL that ends its buffer.
func timeAt(s string, i int) byte {
	if i < len(s) {
		return s[i]
	}
	return 0
}

func timeIsDigit(c byte) bool { return c >= '0' && c <= '9' }

// timeDigits is the n ASCII digits of s from i as a number, as CPython's parse_digits reads them.
func timeDigits(s string, i, n int) (int, bool) {
	v := 0
	for k := i; k < i+n; k++ {
		if !timeIsDigit(timeAt(s, k)) {
			return 0, false
		}
		v = v*10 + int(s[k]-'0')
	}
	return v, true
}

// timeSeparator is where the date ends, as CPython's _find_isoformat_datetime_separator finds it
// from the characters at 4, 5, 8 and 10, or -1 for a string no date fits.
func timeSeparator(s string) int {
	n := len(s)
	switch {
	case n == timeMinChars:
		return n
	case s[4] == '-' && s[5] == 'W': // YYYY-Www or YYYY-Www-D
		if n > 8 && s[8] == '-' {
			if n == 9 {
				return -1
			}
			if n > 10 && timeIsDigit(s[10]) {
				return 8
			}
			return 10
		}
		return 8
	case s[4] == '-':
		return 10
	case s[4] == 'W': // YYYYWww or YYYYWwwD: the digits that run on decide
		idx := 7
		for idx < n && timeIsDigit(s[idx]) {
			idx++
		}
		if idx < 9 {
			return idx
		}
		if idx%2 == 0 {
			return 7
		}
		return 8
	}
	return 8
}

// timeDate reads the date before end, as CPython's parse_isoformat_date does.
func timeDate(s string, end int) (year, month, day int, ok bool) {
	if end < 0 {
		return 0, 0, 0, false
	}
	if year, ok = timeDigits(s, 0, 4); !ok {
		return 0, 0, 0, false
	}
	p := 4
	dashed := timeAt(s, p) == '-'
	if dashed {
		p++
	}
	if timeAt(s, p) == 'W' {
		week, ok := timeDigits(s, p+1, 2)
		p += 3
		weekday := 1
		if ok && p < end {
			if dashed && timeAt(s, p) != '-' {
				return 0, 0, 0, false
			}
			if dashed {
				p++
			}
			weekday, ok = timeDigits(s, p, 1)
		}
		if !ok {
			return 0, 0, 0, false
		}
		return timeWeekDate(year, week, weekday)
	}
	month, ok1 := timeDigits(s, p, 2)
	p += 2
	if dashed && timeAt(s, p) != '-' {
		return 0, 0, 0, false
	}
	if dashed {
		p++
	}
	day, ok2 := timeDigits(s, p, 2)
	return year, month, day, ok1 && ok2
}

// timeWeekDate is the date of ISO week week's weekday (1 is Monday) in year, as CPython's
// iso_to_ymd gives it. Week 53 exists only in a year that starts on a Thursday, or a leap year that
// starts on a Wednesday.
func timeWeekDate(year, week, weekday int) (int, int, int, bool) {
	if year < timeMinYear || year > timeMaxYear || weekday < 1 || weekday > 7 {
		return 0, 0, 0, false
	}
	jan1 := timeMidnight(year, 1, 1).Weekday()
	leap := timeMidnight(year, 2, 29).Month() == time.February
	if week < 1 || week > 53 || week == 53 && jan1 != time.Thursday && !(jan1 == time.Wednesday && leap) {
		return 0, 0, 0, false
	}
	jan4 := timeMidnight(year, 1, 4)
	monday := jan4.AddDate(0, 0, -((int(jan4.Weekday()) + 6) % 7))
	y, m, d := monday.AddDate(0, 0, (week-1)*7+weekday-1).Date()
	return y, int(m), d, true
}

func timeMidnight(year, month, day int) time.Time {
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
}

// timeClock reads the time after the separator, as CPython's parse_isoformat_time does: the clock
// up to the first + or -, then the offset east of UTC after it, which Python's timezone takes only
// strictly inside a day.
func timeClock(t string) (clock [4]int, offset time.Duration, aware, ok bool) {
	end := len(t)
	tz := 0
	for c := timeAt(t, 0); c != '+' && c != '-'; c = timeAt(t, tz) {
		if tz++; tz >= end {
			break
		}
	}
	clock, rv := timeHMS(t, 0, tz)
	if rv < 0 || tz >= end && rv == 1 {
		return clock, 0, false, false
	}
	if tz >= end {
		return clock, 0, false, true
	}
	off, rv := timeHMS(t, tz+1, end)
	offset = time.Duration(off[0])*time.Hour + time.Duration(off[1])*time.Minute +
		time.Duration(off[2])*time.Second + time.Duration(off[3])*time.Microsecond
	if rv != 0 || offset >= timeDay*time.Second {
		return clock, 0, false, false
	}
	if t[tz] == '-' {
		offset = -offset
	}
	return clock, offset, true, true
}

// timeHMS reads HH[[:]MM[[:]SS[.|,fraction]]] from t[start:end] as CPython's parse_hh_mm_ss_ff
// does. rv is 0 when the read ends at the string's end, 1 when something follows, and -1 when it
// fails. Like CPython it reads the character at end, which for the clock is the offset's sign, so
// one stray character there passes, unless it is a decimal mark.
func timeHMS(t string, start, end int) (v [4]int, rv int) {
	p := start
	colons := true
fields:
	for i := 0; i < 3; i++ {
		n, ok := timeDigits(t, p, 2)
		if !ok {
			return v, -1
		}
		v[i] = n
		c := timeAt(t, p+2)
		p += 3
		if i == 0 {
			colons = c == ':'
		}
		switch {
		case c == '.' || c == ',': // checked before the end, so a mark with no digits fails
			if i < 2 {
				return v, -1
			}
			break fields
		case p >= end:
			return v, timeRest(c)
		case colons && c == ':':
			if i == 2 {
				return v, -1
			}
		case !colons:
			p--
		default:
			return v, -1
		}
	}
	width := min(end-p, timeFracWidth)
	us, ok := timeDigits(t, p, width)
	if !ok || width < 1 {
		return v, -1
	}
	for k := width; k < timeFracWidth; k++ {
		us *= 10
	}
	v[3] = us
	for p += width; timeIsDigit(timeAt(t, p)); p++ {
	}
	return v, timeRest(timeAt(t, p))
}

// timeRest is CPython's "not the end of the string": 1 when c, the byte after a read, is not the
// NUL that ends its buffer.
func timeRest(c byte) int {
	if c != 0 {
		return 1
	}
	return 0
}

// timeWall is the clock fields as a time in UTC, or false where Python's datetime refuses them.
// Hour 24 with nothing after it is the next midnight, as 3.14 reads it.
func timeWall(year, month, day int, c [4]int) (time.Time, bool) {
	date := timeMidnight(year, month, day)
	if y, m, d := date.Date(); y != year || int(m) != month || d != day {
		return time.Time{}, false
	}
	if c[0] == 24 && c[1] == 0 && c[2] == 0 && c[3] == 0 {
		date, c[0] = date.AddDate(0, 0, 1), 0
	}
	if date.Year() < timeMinYear || date.Year() > timeMaxYear || c[0] > 23 || c[1] > 59 || c[2] > 59 {
		return time.Time{}, false
	}
	clock := time.Duration(c[0])*time.Hour + time.Duration(c[1])*time.Minute +
		time.Duration(c[2])*time.Second + time.Duration(c[3])*time.Microsecond
	return date.Add(clock), true
}

// timeYearError is Python's ValueError for a local year outside 1..9999.
func timeYearError(year int) error { return fmt.Errorf("year must be in 1..9999, not %d", year) }

// timePyError is an error whose text is Python's own, kept word for word, capitals included.
type timePyError string

func (e timePyError) Error() string { return string(e) }

// timeOutOfRange is Python's OverflowError for an astimezone() that leaves years 1..9999.
const timeOutOfRange timePyError = "date value out of range"

// timeLocal is CPython's local(u): the clock time.Local shows at the instant u, as seconds since
// the epoch read as UTC, or Python's error when that clock's year is outside 1..9999.
func timeLocal(u int64) (int64, error) {
	at := time.Unix(u, 0).In(time.Local)
	if y := at.Year(); y < timeMinYear || y > timeMaxYear {
		return 0, timeYearError(y)
	}
	_, off := at.Zone()
	return u + int64(off), nil
}

// timeLocalSeconds is CPython's local_to_seconds: the instant, in seconds, at which time.Local
// shows the naive clock wall. When the clock runs twice fold 0 takes the earlier reading and fold 1
// the later; when it skips wall, fold 0 takes the later instant and fold 1 the earlier. Go's
// time.Date picks either in a gap, so the instant is found as CPython finds it, probing a day to
// either side, and fails as CPython does when a probe's year is outside 1..9999.
func timeLocalSeconds(wall time.Time, fold int) (int64, error) {
	t := wall.Unix()
	lt, err := timeLocal(t)
	if err != nil {
		return 0, err
	}
	a := lt - t
	u1 := t - a
	t1, err := timeLocal(u1)
	if err != nil {
		return 0, err
	}
	b := t1 - u1
	if t1 == t {
		u2 := u1 - timeMaxFold
		if fold == 1 {
			u2 = u1 + timeMaxFold
		}
		lt, err := timeLocal(u2)
		if err != nil {
			return 0, err
		}
		if b = lt - u2; a == b {
			return u1, nil
		}
	}
	u2 := t - b
	t2, err := timeLocal(u2)
	switch {
	case err != nil:
		return 0, err
	case t2 == t:
		return u2, nil
	case t1 == t:
		return u1, nil
	case fold == 1:
		return min(u1, u2), nil
	}
	return max(u1, u2), nil
}

// timeCompare is Python's ordering of a and b, -1, 0 or 1, or the TypeError a mixed pair raises.
func timeCompare(a, b timeDatetime) (int, error) {
	switch {
	case a.aware != b.aware:
		return 0, timeNaiveAwareCompare
	case a.aware:
		return a.at.Compare(b.at), nil
	}
	return a.wall.Compare(b.wall), nil
}

// timeSub is a - b as Python's timedelta holds it, in whole microseconds, which span any two
// datetimes (a time.Duration stops at 292 years), or the TypeError a mixed pair raises.
// timeTotalSeconds gives its total_seconds().
func timeSub(a, b timeDatetime) (int64, error) {
	switch {
	case a.aware != b.aware:
		return 0, timeNaiveAwareSubtract
	case a.aware:
		return a.at.UnixMicro() - b.at.UnixMicro(), nil
	}
	return a.wall.UnixMicro() - b.wall.UnixMicro(), nil
}

// timeTimestamp is t.timestamp(). An aware time's microseconds since the epoch are divided by 1e6
// exactly and rounded once; a naive time's local seconds and its microseconds/1e6 are rounded
// apart and then added, so the same instant can give two floats (only within about 2**20 seconds
// of the epoch, where the float of the seconds still holds a millionth).
// A naive time fails where timeLocalSeconds does.
func timeTimestamp(t timeDatetime) (float64, error) {
	if t.aware {
		return timeTotalSeconds(t.at.UnixMicro()), nil
	}
	sec, err := timeLocalSeconds(t.wall, t.fold)
	if err != nil {
		return 0, err
	}
	frac := float64(t.wall.Nanosecond()/int(time.Microsecond)) / timeMicro
	return float64(sec) + frac, nil
}

// timeTotalSeconds is timedelta.total_seconds() of us microseconds: us/1e6 rounded once to the
// nearest float, as Python's int true division gives it. ParseFloat of the exact decimal rounds
// correctly, where float64(us)/1e6 would round us first once it passes 2**53.
func timeTotalSeconds(us int64) float64 {
	sign := ""
	if us < 0 {
		sign, us = "-", -us
	}
	f, err := strconv.ParseFloat(fmt.Sprintf("%s%d.%06d", sign, us/timeMicro, us%timeMicro), 64)
	if err != nil {
		panic(err) // the decimal is always well formed and far inside a float's range
	}
	return f
}

// timeLocalDate is t.astimezone().date().isoformat(): the day in time.Local. A naive time is first
// read in time.Local with its fold and then with the other fold, as CPython's astimezone() reads
// it, and fails where either read does. It fails as Python does when the time in UTC or in
// time.Local falls outside years 1..9999.
func timeLocalDate(t timeDatetime) (string, error) {
	at := t.at
	if !t.aware {
		sec, err := timeLocalSeconds(t.wall, t.fold)
		if err != nil {
			return "", err
		}
		if _, err := timeLocalSeconds(t.wall, 1-t.fold); err != nil {
			return "", err
		}
		at = time.Unix(sec, int64(t.wall.Nanosecond()))
	}
	for _, y := range []int{at.UTC().Year(), at.In(time.Local).Year()} {
		if y < timeMinYear || y > timeMaxYear {
			return "", timeOutOfRange
		}
	}
	return at.In(time.Local).Format(time.DateOnly), nil
}

// Python's texts for a timestamp it cannot read.
const (
	timeStampNaN   timePyError = "Invalid value NaN (not a number)"
	timeStampRange timePyError = "timestamp out of range for platform time_t" // outside a 64-bit time_t
	timeStampLimit             = 1 << 63
)

// timeFromTimestamp is datetime.datetime.fromtimestamp(ts), a naive local time: the fraction of a
// second becomes microseconds rounded half to even, which can carry into the next second and day.
// It fails as Python does on NaN, on a timestamp outside a time_t and on a local year outside
// 1..9999.
func timeFromTimestamp(ts float64) (timeDatetime, error) {
	sec, frac := math.Modf(ts)
	us := math.RoundToEven(frac * timeMicro)
	if us >= timeMicro {
		sec, us = sec+1, us-timeMicro
	} else if us < 0 {
		sec, us = sec-1, us+timeMicro
	}
	at, err := timeStampLocal(ts, sec, int64(us)*int64(time.Microsecond))
	if err != nil {
		return timeDatetime{}, err
	}
	y, m, d := at.Date()
	wall := time.Date(y, m, d, at.Hour(), at.Minute(), at.Second(), at.Nanosecond(), time.UTC)
	fold, err := timeFold(at.Unix(), wall.Unix())
	if err != nil {
		return timeDatetime{}, err
	}
	return timeDatetime{wall: wall, fold: fold}, nil
}

// timeFold is the fold CPython's fromtimestamp gives the clock shown, as seconds read as UTC, at
// the instant u: it probes a day back for a clock change, and the instant just after it, and fails
// where a probe's year is outside 1..9999.
func timeFold(u, shown int64) (int, error) {
	probe, err := timeLocal(u - timeMaxFold)
	if err != nil {
		return 0, err
	}
	transition := shown - probe - timeMaxFold
	if transition >= 0 {
		return 0, nil
	}
	if probe, err = timeLocal(u + transition); err != nil {
		return 0, err
	}
	if probe == shown {
		return 1, nil
	}
	return 0, nil
}

// timeDateFromTimestamp is datetime.date.fromtimestamp(ts).isoformat(). Unlike timeFromTimestamp
// it rounds ts down to the second, so just before a local midnight the two give different days.
// It fails as timeFromTimestamp does.
func timeDateFromTimestamp(ts float64) (string, error) {
	at, err := timeStampLocal(ts, math.Floor(ts), 0)
	if err != nil {
		return "", err
	}
	return at.Format(time.DateOnly), nil
}

// timeStampLocal is the local time sec seconds and nsec nanoseconds after the epoch, sec being ts
// cut to a whole number, or Python's error for ts. Far past year 9999 (1e17 seconds on the Mac
// time.json was recorded on), the platform's localtime fails and Python raises an OSError in the
// platform's words; this gives the year error there.
func timeStampLocal(ts, sec float64, nsec int64) (time.Time, error) {
	switch {
	case math.IsNaN(ts):
		return time.Time{}, timeStampNaN
	case sec < -timeStampLimit || sec >= timeStampLimit:
		return time.Time{}, timeStampRange
	}
	at := time.Unix(int64(sec), nsec).In(time.Local)
	if y := at.Year(); y < timeMinYear || y > timeMaxYear {
		return time.Time{}, timeYearError(y)
	}
	return at, nil
}

// The exported forms below are for the packages outside pyfmt that read times as a flow section's
// Python does. Each is the unexported rule above that its comment names.

// Datetime is a Python datetime, as FromISO, FromTimestamp and AddDays give one.
type Datetime = timeDatetime

// FromISO is timeFromISO: datetime.fromisoformat(s.replace("Z", "+00:00")), and false where Python
// raises its ValueError.
func FromISO(s string) (Datetime, bool) { return timeFromISO(s) }

// Timestamp is timeTimestamp: d.timestamp(), failing with Python's ValueError text where a naive
// time has no instant in years 1..9999.
func Timestamp(d Datetime) (float64, error) { return timeTimestamp(d) }

// FromTimestamp is timeFromTimestamp: datetime.datetime.fromtimestamp(ts), a naive local time.
func FromTimestamp(ts float64) (Datetime, error) { return timeFromTimestamp(ts) }

// Date is d.date().isoformat(): the day of d's own clock fields, in its own offset when it is aware.
func Date(d Datetime) string { return d.wall.Format(time.DateOnly) }

// AddDays is d + datetime.timedelta(days=days): the clock fields move by whole days, so no DST
// change moves the clock, an aware time keeps its offset, and a naive time's fold is 0 again. A
// result outside years 1..9999 fails with Python's OverflowError text.
func AddDays(d Datetime, days int) (Datetime, error) {
	wall := d.wall.AddDate(0, 0, days)
	if y := wall.Year(); y < timeMinYear || y > timeMaxYear {
		return Datetime{}, timeOutOfRange
	}
	if !d.aware {
		return Datetime{wall: wall}, nil
	}
	return Datetime{at: wall.Add(-d.offset), wall: wall, offset: d.offset, aware: true}, nil
}
