// Package usage is an estimate of this week's Claude usage from Claude Code's session logs, as a
// share of the week's limit and of Fable's own, and the --warn form that wait --lead polls through the
// binary's _usage-estimate entry (cmd/swarm/usage_estimate.go). It is the port of the removed
// bin/lib/usage_estimate.py. The time is always an argument, so a test can fix it.
//
// It did what usage_estimate.py did under Python 3.14, with these known differences:
//   - The logs are read in sorted path order. Python reads them in the order its glob lists them, so
//     when one message id is logged in two files, the two can count a different line of it.
//   - A message id that is a list or an object is skipped. Python stops with a TypeError there.
//   - A token count, a count times a price, or a sum of those past int64 is a float here. Python
//     keeps it an exact int.
//   - Python 3.9 to 3.13 sum floats a little differently from 3.14, so a sum can differ in its last
//     bit there. The shares print rounded, which hides it.
//   - A number in a state file or a reading is read in ASCII alone. Python's float() also reads
//     other scripts' digits.
//   - A time is read in the forms every supported python3 reads alike, as report.MergeTime reads
//     them, with no offset too. Python 3.11 and later also read other forms, such as a fraction of
//     a second that is not 3 or 6 digits, or an offset with no colon. Claude Code's logs use none.
//   - A time with no offset is local time, as Python has it, but in the hour a clock change skips or
//     repeats, Go and Python can pick a different instant.
package usage

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// Store is the part of iface.Store the estimate reads and writes through, with its signatures.
type Store interface {
	// WalkFiles gives every file under dir whose name ends in suffix, with its mtime, as Python's
	// glob.glob(os.path.join(glob.escape(dir), "**", "*"+suffix), recursive=True) lists them.
	WalkFiles(dir, suffix string) (map[string]time.Time, error)
	// ReadFile returns all of path's bytes, or the error the read returned.
	ReadFile(path string) ([]byte, error)
	// MkdirAll makes path and each missing folder above it, as mkdir -p does.
	MkdirAll(path string) error
	// WriteLine makes path hold line and a newline, and nothing else.
	WriteLine(path, line string) error
}

const (
	week        = 7 * 86400.0 // seconds in a usage week
	mondayEpoch = 4 * 86400.0 // 1970-01-05 00:00 UTC, a Monday: where the weeks run from with no reading
	fableFamily = "fable"
	logSuffix   = ".jsonl"
	// WeekUSD and FableUSD are the estimated USD the week's limit and Fable's own limit hold, with
	// no reading: a guess a reading replaces.
	WeekUSD  = 2000.0
	FableUSD = 800.0
	// FableWeekShare is the share of the week's limit that all of Fable's own limit takes. On
	// 2026-10-25 a night on Fable moved Fable's own limit 15 points and the week about 6.
	FableWeekShare = 6.0 / 15
	percent        = 100.0
	usdPerMillion  = 1e6 // a price is USD per million tokens
	shareDigits    = 1   // the shares are rounded to one decimal
	weightDigits   = 4   // the weights are rounded to four
)

// The files Warn reads and writes under its state folder.
const (
	warnedFile  = "usage-warned"  // the time the current week's line printed, which wait --lead writes
	atFile      = "usage-at"      // the time of the last read of the logs
	pendingFile = "usage-pending" // the time of the estimate a printed line came from
)

// readingForm is the warning for a reading that does not have the reading's form.
const readingForm = "expected '<read at> <resets at> <week %> <fable %>', so the usage estimate is uncalibrated"

// ErrNotText is the error for a reading file that is not UTF-8, where Python stops with a
// UnicodeDecodeError.
var ErrNotText = errors.New("not UTF-8")

// Reading is one /usage reading, as epoch seconds and percentages: when it was read, the next weekly
// reset, the week's share and Fable's share.
type Reading struct {
	ReadAt, Resets, Week, Fable float64
}

// Result is the estimate. WeekStart and Calibrated are UTC times to the minute, in Python's
// isoformat. Calibrated is "" when no reading calibrated the estimate, where the JSON form gives null.
type Result struct {
	Week, Fable              float64 // percent of the week's limit and of Fable's own, to one decimal
	WeekStart, Calibrated    string
	WeightFable, WeightOther float64 // percent of the week per estimated USD, to four decimals
}

// ReadReading reads the reading in path, from its first line that is not blank or a comment. It
// gives no reading and no warning when the file cannot be read, and a warning naming the line when
// that line is malformed, which the caller prints only when it reads the logs. Its one error is
// ErrNotText.
func ReadReading(s Store, path string) (*Reading, string, error) {
	data, err := s.ReadFile(path)
	if err != nil {
		return nil, "", nil
	}
	if !utf8.Valid(data) {
		return nil, "", fmt.Errorf("%s: %w", path, ErrNotText)
	}
	for i, line := range textLines(string(data)) {
		before, _, _ := strings.Cut(line, "#")
		fields := strings.FieldsFunc(before, pySpace)
		if len(fields) == 0 {
			continue
		}
		if r, ok := parseReading(fields); ok {
			return &r, "", nil
		}
		return nil, fmt.Sprintf("swarm: warning: %s:%d: %s", path, i+1, readingForm), nil
	}
	return nil, "", nil
}

// parseReading reads `<read at> <resets at> <week %> <fable %>`, each share from 0 to 100.
func parseReading(f []string) (Reading, bool) {
	if len(f) != 4 {
		return Reading{}, false
	}
	readAt, ok1 := epoch(f[0])
	resets, ok2 := epoch(f[1])
	weekShare, ok3 := pyFloat(f[2])
	fableShare, ok4 := pyFloat(f[3])
	inRange := func(p float64) bool { return 0 <= p && p <= percent }
	if !ok1 || !ok2 || !ok3 || !ok4 || !inRange(weekShare) || !inRange(fableShare) {
		return Reading{}, false
	}
	return Reading{readAt, resets, weekShare, fableShare}, true
}

// Estimate is the estimate at now over the logs under projects, calibrated by r when it is not nil.
func Estimate(s Store, projects string, r *Reading, now float64) Result {
	start := weekStart(now, resetsOf(r))
	since := start
	if r != nil {
		since = pyMin(start, weekStart(r.ReadAt, r.Resets))
	}
	rows := turns(s, projects, since)
	other, fable := spend(rows, start, now+1)
	wOther, wFable, kFable := percent/WeekUSD, percent/WeekUSD, percent/FableUSD
	res := Result{WeekStart: isoMinutes(start)}
	var o, f float64
	if r != nil {
		o, f = spend(rows, weekStart(r.ReadAt, r.Resets), r.ReadAt)
		if f > 0 && r.Fable > 0 { // a 0% reading fits no weight: it keeps the guess
			kFable = r.Fable / f
		}
		wFable = FableWeekShare * kFable
		if o > 0 && r.Week > float64(wFable*f) {
			wOther = (r.Week - float64(wFable*f)) / o
		}
		res.Calibrated = isoMinutes(r.ReadAt)
	}
	// Each product is converted on its own, so Go never fuses it into the add as Python never does.
	weekShare, fableShare := float64(wOther*other)+float64(wFable*fable), kFable*fable
	if r != nil && weekStart(r.ReadAt, r.Resets) == start && r.ReadAt <= now {
		// A reading of this week is the base, and only the spend since it is weighted.
		weekShare = r.Week + float64(wOther*(other-o)) + float64(wFable*(fable-f))
		fableShare = r.Fable + float64(kFable*(fable-f))
	}
	res.Week, res.Fable = pyRound(weekShare, shareDigits), pyRound(fableShare, shareDigits)
	res.WeightFable, res.WeightOther = pyRound(wFable, weightDigits), pyRound(wOther, weightDigits)
	return res
}

// WarnArgs are the --warn form's arguments.
type WarnArgs struct {
	Projects, State string
	Reading         *Reading
	Problem         string  // ReadReading's warning, or "" for none
	Percent         float64 // the share at or past which the line prints
	Every           float64 // the fewest seconds between two reads of the logs
}

// Warned is what one --warn poll prints: Line on stdout and Warning on stderr, each "" for none.
type Warned struct {
	Line, Warning string
}

// Warn is one --warn poll at now. It prints nothing and reads no log while usage-warned holds a time
// inside the current week, or while the last read was under Every seconds ago. Otherwise it records
// the read in usage-at, gives the reading's problem as a warning, and when either share is at or past
// Percent gives the line and leaves now, unrounded, in usage-pending, for wait --lead to move to
// usage-warned once it has printed the line. Its error is a write's, after which Warned still holds
// what Python printed before it stopped.
func Warn(s Store, a WarnArgs, now float64) (Warned, error) {
	start := weekStart(now, resetsOf(a.Reading))
	// The time the week's line printed, so a reading that moves the week's edges holds it too.
	if t, ok := readNumber(s, join(a.State, warnedFile)); ok && start <= t && t <= now {
		return Warned{}, nil
	}
	if t, ok := readNumber(s, join(a.State, atFile)); ok && now-t < a.Every {
		return Warned{}, nil
	}
	if err := s.MkdirAll(a.State); err != nil {
		return Warned{}, err
	}
	// Floored: rounded, a poll in a second's second half would leave a time up to 0.5 s ahead, and the
	// next poll would read as under Every, even 0, and skip its read.
	if err := s.WriteLine(join(a.State, atFile), fixed(math.Floor(now), 0)); err != nil {
		return Warned{}, err
	}
	w := Warned{Warning: a.Problem}
	e := Estimate(s, a.Projects, a.Reading, now)
	if pyMax(e.Week, e.Fable) < a.Percent {
		return w, nil
	}
	how := "uncalibrated, so it counts Fable low"
	if e.Calibrated != "" {
		how = "calibrated " + e.Calibrated
	}
	// The week's start in the line, so two weeks' lines never read as one in wait --lead's seen queue.
	w.Line = fmt.Sprintf("usage: estimate %s%% of the week from %s and %s%% of Fable's own limit, at or past usage_warn_percent %s "+
		"(%s; /usage is the truth), exit: check /usage, as nothing stops on this",
		fixed(e.Week, 0), utcTime(start).Format(time.DateOnly), fixed(e.Fable, 0), pyG(a.Percent), how)
	// Unrounded: a half-second before the reset rounds into the next week.
	return w, s.WriteLine(join(a.State, pendingFile), floatRepr(now))
}

// join is Python's os.path.join(dir, name) for a name with no slash: the two joined by one slash,
// never cleaned, as Python opens the path it joined.
func join(dir, name string) string {
	if dir == "" || strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// resetsOf is the reset the weeks run from: r's, or Monday 00:00 UTC with no reading.
func resetsOf(r *Reading) float64 {
	if r == nil {
		return mondayEpoch
	}
	return r.Resets
}

// weekStart is the start of the usage week holding now, the weeks running on from resets.
func weekStart(now, resets float64) float64 {
	return resets + float64(week*floorDiv(now-resets, week))
}

// floorDiv is Python's float a // b, which rounds differently from math.Floor(a / b) near a whole.
func floorDiv(a, b float64) float64 {
	mod := math.Mod(a, b)
	div := (a - mod) / b
	if mod != 0 && (b < 0) != (mod < 0) {
		div--
	}
	if div == 0 {
		return math.Copysign(0, a/b)
	}
	q := math.Floor(div)
	if div-q > 0.5 {
		q++
	}
	return q
}

// turn is one counted turn: its time, whether it ran on Fable, and its estimated USD.
type turn struct {
	at    float64
	fable bool
	usd   float64
}

// turns is each turn logged at or after since under projects, each message id once. A log whose
// mtime is before since is not read, and a line with no "usage" in it is not parsed.
func turns(s Store, projects string, since float64) []turn {
	files, _ := s.WalkFiles(projects, logSuffix) // a walk that fails reads what it found, as glob does
	seen := map[string]bool{}
	var out []turn
	for _, path := range slices.Sorted(maps.Keys(files)) {
		if mtimeSeconds(files[path]) < since {
			continue
		}
		data, err := s.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range textLines(pytext.DecodeIgnore(data)) {
			if !strings.Contains(line, `"usage"`) {
				continue
			}
			t, key, ok := turnOf(line)
			if !ok || t.at < since || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, t)
		}
	}
	return out
}

// turnOf is line's turn and its message id's key, or false where usage_estimate.py skipped the line
// whatever it has seen.
func turnOf(line string) (turn, string, bool) {
	v, err := pyjson.Decode([]byte(line))
	d, ok := v.(pyjson.Object)
	if err != nil || !ok {
		return turn{}, "", false
	}
	m := pyjson.Object{}
	if msg, _ := d.Get("message"); truthy(msg) {
		if m, ok = msg.(pyjson.Object); !ok {
			return turn{}, "", false
		}
	}
	u, _ := m.Get("usage")
	id, _ := m.Get("id")
	model, _ := m.Get("model")
	stamp, _ := d.Get("timestamp")
	text, isText := stamp.(string)
	usage, isObject := u.(pyjson.Object)
	key, hashable := idKey(id)
	if !isText || !isObject || !truthy(id) || !hashable {
		return turn{}, "", false
	}
	at, ok := epoch(text)
	price, found, ok2 := priceOf(model)
	isFable, _ := contains(model, fableFamily)
	if !ok || !ok2 || !found {
		return turn{}, "", false
	}
	usd, ok := cost(usage, price)
	return turn{at, isFable, usd / usdPerMillion}, key, ok
}

// priceOf is the price of the first report.Prices family model holds, as Python's `k in model`
// holds it. Its last result is false where that raises a TypeError.
func priceOf(model any) (report.Price, bool, bool) {
	for _, fp := range report.Prices {
		found, ok := contains(model, fp.Family)
		if !ok {
			return report.Price{}, false, false
		}
		if found {
			return fp.Price, true, true
		}
	}
	return report.Price{}, false, true
}

// contains is Python's `k in v` for a decoded JSON value: a substring of a string, an item of a list
// or a key of an object. Its second result is false for any other value, where Python raises.
func contains(v any, k string) (bool, bool) {
	switch v := v.(type) {
	case string:
		return strings.Contains(v, k), true
	case []any:
		return slices.Contains(v, any(k)), true
	case pyjson.Object:
		_, has := v.Get(k)
		return has, true
	}
	return false, false
}

// tokenKeys are the usage fields a turn's cost counts, in report.Price's order.
var tokenKeys = [4]string{"input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens", "output_tokens"}

// cost is the turn's tokens times price, summed as Python's sum() sums them: a missing count is 0,
// and false when a count is no number.
func cost(usage pyjson.Object, price report.Price) (float64, bool) {
	var sum pySum
	for i, k := range tokenKeys {
		x := pyNum{isInt: true}
		if v, has := usage.Get(k); has {
			var ok bool
			if x, ok = number(v); !ok {
				return 0, false
			}
		}
		sum.add(times(x, price[i]))
	}
	return sum.value(), true
}

// pyNum is a Python int or float.
type pyNum struct {
	isInt bool
	i     int64
	f     float64
}

// number is a decoded JSON value as a token count, and whether Python's isinstance(v, (int, float))
// holds for it. True is 1, as a Python bool is an int.
func number(v any) (pyNum, bool) {
	switch v := v.(type) {
	case bool:
		if v {
			return pyNum{isInt: true, i: 1}, true
		}
		return pyNum{isInt: true}, true
	case int64:
		return pyNum{isInt: true, i: v}, true
	case pyjson.BigInt:
		f, _ := strconv.ParseFloat(string(v), 64) // past float64's range it is ±Inf, where Python raises
		return pyNum{f: f}, true
	case float64:
		return pyNum{f: v}, true
	}
	return pyNum{}, false
}

// times is x * p. A whole price is an int in report.py's PRICES, as every whole one is there, so an
// int count times it stays an int, as in Python.
func times(x pyNum, p float64) pyNum {
	whole := p == math.Trunc(p) && math.Abs(p) < math.MaxInt32
	if x.isInt && whole && (p == 0 || math.Abs(float64(x.i)) < math.MaxInt64/math.Abs(p)) {
		return pyNum{isInt: true, i: x.i * int64(p)}
	}
	if x.isInt {
		return pyNum{f: float64(float64(x.i) * p)} // converted, so Go never fuses it into the sum's add
	}
	return pyNum{f: float64(x.f * p)}
}

// pySum is Python 3.14's sum() from a start of 0: ints add exactly until the first float, which is
// added plainly, and every item after it is added with Neumaier's compensation.
type pySum struct {
	isFloat bool
	i       int64
	f, c    float64
}

func (s *pySum) add(x pyNum) {
	overflows := x.i > 0 && s.i > math.MaxInt64-x.i || x.i < 0 && s.i < math.MinInt64-x.i
	if !s.isFloat && x.isInt && !overflows {
		s.i += x.i
		return
	}
	if !s.isFloat {
		v := x.f
		if x.isInt {
			v = float64(x.i) // an int sum past int64, which Python keeps exact
		}
		s.isFloat, s.f = true, float64(s.i)+v
		return
	}
	v := x.f
	if x.isInt {
		v = float64(x.i)
	}
	t := s.f + v
	if math.Abs(s.f) >= math.Abs(v) {
		s.c += (s.f - t) + v
	} else {
		s.c += (v - t) + s.f
	}
	s.f = t
}

func (s pySum) value() float64 {
	if !s.isFloat {
		return float64(s.i)
	}
	if s.c != 0 && !math.IsInf(s.c, 0) && !math.IsNaN(s.c) {
		return s.f + s.c
	}
	return s.f
}

// spend is the USD of the turns in [start, end): every other model's, then Fable's.
func spend(rows []turn, start, end float64) (float64, float64) {
	var other, fable pySum
	for _, r := range rows {
		if start <= r.at && r.at < end {
			if r.fable {
				fable.add(pyNum{f: r.usd})
			} else {
				other.add(pyNum{f: r.usd})
			}
		}
	}
	return other.value(), fable.value()
}

// mtimeSeconds is t as Python's os.path.getmtime gives it: seconds plus nanoseconds times 1e-9.
func mtimeSeconds(t time.Time) float64 {
	return float64(t.Unix()) + float64(float64(t.Nanosecond())*1e-9)
}

// epoch is s as usage_estimate.py's epoch read it: an ISO time, each Z as +00:00, local time when
// it has no offset, in epoch seconds. It reads the forms report.MergeTime reads, and those forms with
// no offset, or a date alone: the forms every supported python3 reads alike.
func epoch(s string) (float64, bool) {
	t, ok := report.MergeTime(s)
	if !ok {
		naive := s + "+00:00"
		if len(s) == len(time.DateOnly) {
			naive = s + "T00:00+00:00"
		}
		var wall time.Time
		if wall, ok = report.MergeTime(naive); !ok {
			return 0, false
		}
		y, mo, d := wall.Date()
		t = time.Date(y, mo, d, wall.Hour(), wall.Minute(), wall.Second(), wall.Nanosecond(), time.Local)
	}
	return float64(t.UnixMicro()) / 1e6, true
}

// utcTime is epoch seconds t as Python's datetime.fromtimestamp(t, timezone.utc) gives it, rounded
// to the microsecond.
func utcTime(t float64) time.Time {
	sec := math.Floor(t)
	micro := math.RoundToEven((t - sec) * 1e6)
	return time.Unix(int64(sec), int64(micro)*int64(time.Microsecond)).UTC()
}

// isoMinutes is t as usage_estimate.py's iso wrote it: a UTC time to the minute, with +00:00.
func isoMinutes(t float64) string {
	return utcTime(t).Format("2006-01-02T15:04") + "+00:00"
}

// textLines is text split into lines as Python's text mode splits a file: "\r\n" and a lone "\r"
// end a line as "\n" does. The line ends are dropped.
func textLines(text string) []string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return strings.Split(text, "\n")
}

// pySpace is what Python's str.isspace calls space: Go's unicode.IsSpace, and the four separators
// U+001C to U+001F.
func pySpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// floatSyntax is what Python's float() reads once its text is trimmed and without its underscores.
var floatSyntax = regexp.MustCompile(`(?i)^[+-]?(?:(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:e[+-]?[0-9]+)?|inf|infinity|nan)$`)

// pyFloat is Python's float(s) on ASCII text: space trimmed from each end, an underscore only
// between two digits, and false where Python raises a ValueError.
func pyFloat(s string) (float64, bool) {
	t := strings.TrimFunc(s, pySpace)
	for i := 0; i < len(t); i++ {
		if t[i] == '_' && (i == 0 || i+1 == len(t) || !isDigit(t[i-1]) || !isDigit(t[i+1])) {
			return 0, false
		}
	}
	t = strings.ReplaceAll(t, "_", "")
	if !floatSyntax.MatchString(t) {
		return 0, false
	}
	if strings.EqualFold(strings.TrimLeft(t, "+-"), "nan") { // Go's ParseFloat takes no sign on a NaN
		return math.NaN(), true
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, false
	}
	return f, true
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// readNumber is the number in path, as Python's float(open(path).read()) reads it, or false where
// that raises an OSError or a ValueError.
func readNumber(s Store, path string) (float64, bool) {
	data, err := s.ReadFile(path)
	if err != nil || !utf8.Valid(data) {
		return 0, false
	}
	return pyFloat(string(data))
}

// pyMin and pyMax are Python's min(a, b) and max(a, b): a, unless b is less or greater.
func pyMin(a, b float64) float64 {
	if b < a {
		return b
	}
	return a
}

func pyMax(a, b float64) float64 {
	if b > a {
		return b
	}
	return a
}

// pyRound is Python's round(x, digits): the decimal of that many places nearest x, ties to even.
func pyRound(x float64, digits int) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', digits, 64), 64)
	return r
}

// special is how Python's format writes a NaN or an infinity, and false for any other float.
func special(f float64) (string, bool) {
	switch {
	case math.IsNaN(f):
		return "nan", true
	case math.IsInf(f, 1):
		return "inf", true
	case math.IsInf(f, -1):
		return "-inf", true
	}
	return "", false
}

// fixed is Python's format(f, ".<digits>f").
func fixed(f float64, digits int) string {
	if s, ok := special(f); ok {
		return s
	}
	return strconv.FormatFloat(f, 'f', digits, 64)
}

// pyG is Python's format(f, "g"): six significant digits, trailing zeros dropped.
func pyG(f float64) string {
	if s, ok := special(f); ok {
		return s
	}
	return strconv.FormatFloat(f, 'g', 6, 64)
}

// floatRepr is Python's repr(f): the shortest digits that read back as f, with an exponent when the
// point would sit more than 16 places right of the first digit or 4 or more left of it, else with
// ".0" when f is whole.
func floatRepr(f float64) string {
	if s, ok := special(f); ok {
		return s
	}
	sign, e := "", strconv.FormatFloat(f, 'e', -1, 64)
	if e[0] == '-' {
		sign, e = "-", e[1:]
	}
	mant, exp, _ := strings.Cut(e, "e")
	digits := strings.Replace(mant, ".", "", 1)
	x, _ := strconv.Atoi(exp)
	switch point := x + 1; {
	case point <= -4 || point > 16:
		return sign + mant + "e" + fmt.Sprintf("%+03d", x)
	case point <= 0:
		return sign + "0." + strings.Repeat("0", -point) + digits
	case point >= len(digits):
		return sign + digits + strings.Repeat("0", point-len(digits)) + ".0"
	default:
		return sign + digits[:point] + "." + digits[point:]
	}
}

// truthy is Python's bool(v) for a decoded JSON value.
func truthy(v any) bool {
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
	return true // a BigInt is past int64, so never 0
}

// idKey is a message id's key in the seen set, equal for ids Python's set holds as one: a string by
// its text, and a number by its value, so 1, 1.0 and true share a key. It is false for a list or an
// object, which Python cannot hash.
func idKey(id any) (string, bool) {
	switch id := id.(type) {
	case string:
		return "s" + id, true
	case bool:
		if id {
			return "n1", true
		}
		return "n0", true
	case int64:
		return "n" + strconv.FormatInt(id, 10), true
	case pyjson.BigInt:
		return "n" + string(id), true
	case float64:
		if !math.IsInf(id, 0) && id == math.Trunc(id) {
			return "n" + strconv.FormatFloat(id, 'f', 0, 64), true
		}
		return "f" + strconv.FormatFloat(id, 'g', -1, 64), true
	}
	return "", false
}
