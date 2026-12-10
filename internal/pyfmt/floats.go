package pyfmt

// floats.go has the Python rules the review sections print through that numbers.go and time.go
// lack: float() of a str, round(x, n), statistics.mean of ints, repr() of a str and
// date.fromisoformat.

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// Python's messages where Mean raises. A mean that is a whole number is an int in Python, and
// float() of one past float64 raises the int message; any other mean raises the division one.
const (
	fltErrNoMean    numError = "mean requires at least one data point"
	fltErrIntTooBig numError = "int too large to convert to float"
	fltErrQuoTooBig numError = "integer division result too large for a float"
	fltErrNotAnInt  numError = "pyfmt: Mean takes ints, each an int64 or a pyjson.BigInt"
	fltErrBadBigInt numError = "pyfmt: Mean was given a pyjson.BigInt that is not an int's digits"
)

// fltRoundExactMax is the most places round(x, n) rounds to: past it, Python gives x itself
// (CPython's NDIGITS_MAX).
const fltRoundExactMax = 323

// fltSpace is the ASCII whitespace float() strips from either end (CPython's Py_ISSPACE).
const fltSpace = " \t\n\v\f\r"

// fltASCIIEnd is the first code point float() does not keep as it is: from here on, a character is
// white space, a decimal digit or a failure.
const fltASCIIEnd = 0x7f

// fltMantBits is the bits a float64 holds, with the leading one its form leaves out.
const fltMantBits = 53

// fltQuoGuard is the bits past fltMantBits that fltQuo keeps before it rounds: one for the half,
// and the rest so the bits below it, with the division's remainder, tell a tie from a near-tie.
const fltQuoGuard = 13

// Float is float() of a str: whitespace either side, a + or - sign, then decimal digits with an
// optional point and exponent, or inf, infinity or nan in any case. Single underscores may stand
// between digits. As in Python, any Unicode white space reads as a space and any Unicode decimal
// digit as its ASCII digit first. ok is false where Python raises ValueError. A value past float64
// is an infinity, as in Python. s is UTF-8.
func Float(s string) (float64, bool) {
	t, ok := fltToASCII(s)
	if !ok {
		return 0, false
	}
	if t, ok = fltDropUnderscores(t); !ok {
		return 0, false
	}
	t = strings.Trim(t, fltSpace)
	sign, body := 1.0, t
	if body != "" && (body[0] == '+' || body[0] == '-') {
		if body[0] == '-' {
			sign = -1
		}
		body = body[1:]
	}
	switch strings.ToLower(body) {
	case "inf", "infinity":
		return math.Inf(int(sign)), true
	case "nan":
		return math.Copysign(math.NaN(), sign), true
	}
	if !fltDecimal(body) {
		return 0, false
	}
	// strconv reads every string fltDecimal passes, correctly rounded as Python's dtoa is; its
	// range error comes with the infinity or zero Python gives too.
	x, err := strconv.ParseFloat(t, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		panic("pyfmt: strconv refused a float fltDecimal passed: " + strconv.Quote(t))
	}
	return x, true
}

// fltToASCII is s as CPython hands it to its parser: ASCII below 0x7f as it is, other white space as
// a space, and other decimal digits as their ASCII digit. ok is false at any other character, which
// CPython turns into a '?' that no float reads.
func fltToASCII(s string) (string, bool) {
	var b strings.Builder
	for _, r := range s {
		switch d, digit := numDigit(r); {
		case r < fltASCIIEnd:
			b.WriteRune(r)
		case numIntSpace(r):
			b.WriteByte(' ')
		case digit:
			b.WriteByte(byte('0' + d))
		default:
			return "", false
		}
	}
	return b.String(), true
}

// fltDropUnderscores is t with its underscores cut, when each stands between two ASCII digits; ok is
// false when one does not. Python checks this over the whole string, whitespace and all.
func fltDropUnderscores(t string) (string, bool) {
	if !strings.Contains(t, "_") {
		return t, true
	}
	var b strings.Builder
	var prev byte
	for i := 0; i < len(t); i++ {
		c := t[i]
		switch {
		case c == '_' && !fltIsDigit(prev):
			return "", false
		case c != '_' && prev == '_' && !fltIsDigit(c):
			return "", false
		case c != '_':
			b.WriteByte(c)
		}
		prev = c
	}
	return b.String(), prev != '_'
}

// fltIsDigit reports whether c is an ASCII digit.
func fltIsDigit(c byte) bool { return c >= '0' && c <= '9' }

// fltDecimal reports whether s, past its sign, is the decimal form Python's dtoa reads whole:
// digits, an optional point and more digits, one digit at least, then an optional e or E, a sign
// and one digit or more.
func fltDecimal(s string) bool {
	i, digits := 0, 0
	for i < len(s) && fltIsDigit(s[i]) {
		i, digits = i+1, digits+1
	}
	if i < len(s) && s[i] == '.' {
		for i++; i < len(s) && fltIsDigit(s[i]); i++ {
			digits++
		}
	}
	if digits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		start := i
		for i < len(s) && fltIsDigit(s[i]) {
			i++
		}
		if i == start {
			return false
		}
	}
	return i == len(s)
}

// RoundTo is round(x, places): the float nearest x's exact value rounded to places decimals, a half
// going to the even neighbour, so round(0.25, 1) is 0.2 and round(2.675, 2) is 2.67. A negative
// result that rounds to zero keeps its sign, and infinity and NaN come back as they went in.
func RoundTo(x float64, places uint) float64 {
	if math.IsInf(x, 0) || math.IsNaN(x) || places > fltRoundExactMax {
		return x
	}
	// Python rounds to a decimal string with its dtoa and reads it back; strconv's 'f' form rounds
	// the exact value half to even, and ParseFloat reads it back correctly rounded.
	r, err := strconv.ParseFloat(strconv.FormatFloat(x, 'f', int(places), 64), 64)
	if err != nil {
		panic("pyfmt: strconv could not read back its own 'f' form of " + strconv.FormatFloat(x, 'g', -1, 64))
	}
	return r
}

// Mean is float(statistics.mean(xs)) of ints, each an int64 or a pyjson.BigInt as pyjson decodes
// one: their exact sum over their count, rounded once to the nearest float64, a half going to even.
// An empty list and a mean past float64 fail with Python's text; any other type in xs fails too.
func Mean(xs []any) (float64, error) {
	if len(xs) == 0 {
		return 0, fltErrNoMean
	}
	var pos, neg fltNat
	for _, x := range xs {
		mag, negative, err := fltMagnitude(x)
		if err != nil {
			return 0, err
		}
		if negative {
			neg = fltNatAdd(neg, mag)
		} else {
			pos = fltNatAdd(pos, mag)
		}
	}
	sum, negative := fltNatSub(pos, neg), false
	if fltNatCmp(pos, neg) < 0 {
		sum, negative = fltNatSub(neg, pos), true
	}
	count := uint64(len(xs))
	f, ok := fltQuo(sum, count)
	if !ok {
		if _, rem := fltNatDiv(sum, count); rem == 0 {
			return 0, fltErrIntTooBig
		}
		return 0, fltErrQuoTooBig
	}
	if negative {
		f = -f
	}
	return f, nil
}

// fltMagnitude is x's size and sign, for an int64 or a pyjson.BigInt.
func fltMagnitude(x any) (fltNat, bool, error) {
	switch v := x.(type) {
	case int64:
		if v < 0 {
			// ^v is -v - 1, which holds even for the lowest int64.
			return fltNat{uint64(^v) + 1}, true, nil
		}
		return fltNat{uint64(v)}.norm(), false, nil
	case pyjson.BigInt:
		digits, negative := strings.CutPrefix(string(v), "-")
		if digits == "" {
			return nil, false, fltErrBadBigInt
		}
		var n fltNat
		for i := 0; i < len(digits); i++ {
			if !fltIsDigit(digits[i]) {
				return nil, false, fltErrBadBigInt
			}
			n = fltNatMulAdd(n, numIntBase, uint64(digits[i]-'0'))
		}
		return n, negative, nil
	}
	return nil, false, fmt.Errorf("%w, not %T", fltErrNotAnInt, x)
}

// fltNat is a whole number of any size as 64-bit limbs, the lowest first, with no zero limb on top:
// zero has no limbs.
type fltNat []uint64

// norm is n with its zero limbs on top cut.
func (n fltNat) norm() fltNat {
	for len(n) > 0 && n[len(n)-1] == 0 {
		n = n[:len(n)-1]
	}
	return n
}

// bitLen is how many bits n takes, so 0 for zero.
func (n fltNat) bitLen() int {
	if len(n) == 0 {
		return 0
	}
	return (len(n)-1)*64 + bits.Len64(n[len(n)-1])
}

// bit is n's bit i, 0 or 1.
func (n fltNat) bit(i int) uint64 {
	if i/64 >= len(n) {
		return 0
	}
	return n[i/64] >> (i % 64) & 1
}

// anyBelow reports whether any of n's bits below bit i is set.
func (n fltNat) anyBelow(i int) bool {
	for w := 0; w < i/64 && w < len(n); w++ {
		if n[w] != 0 {
			return true
		}
	}
	return i%64 != 0 && i/64 < len(n) && n[i/64]&(1<<(i%64)-1) != 0
}

// fltNatMulAdd is n*m + a.
func fltNatMulAdd(n fltNat, m, a uint64) fltNat {
	z := make(fltNat, len(n), len(n)+1)
	carry := a
	for i, limb := range n {
		hi, lo := bits.Mul64(limb, m)
		var c uint64
		z[i], c = bits.Add64(lo, carry, 0)
		carry = hi + c
	}
	return append(z, carry).norm()
}

// fltNatAdd is x + y.
func fltNatAdd(x, y fltNat) fltNat {
	if len(x) < len(y) {
		x, y = y, x
	}
	z := make(fltNat, len(x), len(x)+1)
	var carry uint64
	for i := range x {
		var yi uint64
		if i < len(y) {
			yi = y[i]
		}
		z[i], carry = bits.Add64(x[i], yi, carry)
	}
	return append(z, carry).norm()
}

// fltNatSub is x - y, or zero when y is the larger.
func fltNatSub(x, y fltNat) fltNat {
	if fltNatCmp(x, y) <= 0 {
		return nil
	}
	z := make(fltNat, len(x))
	var borrow uint64
	for i := range x {
		var yi uint64
		if i < len(y) {
			yi = y[i]
		}
		z[i], borrow = bits.Sub64(x[i], yi, borrow)
	}
	return z.norm()
}

// fltNatCmp is -1, 0 or 1 as x is below, equal to or above y.
func fltNatCmp(x, y fltNat) int {
	if len(x) != len(y) {
		return cmp.Compare(len(x), len(y))
	}
	for i := len(x) - 1; i >= 0; i-- {
		if x[i] != y[i] {
			return cmp.Compare(x[i], y[i])
		}
	}
	return 0
}

// fltNatShl is n shifted k bits up.
func fltNatShl(n fltNat, k int) fltNat {
	words, shift := k/64, uint(k%64)
	z := make(fltNat, len(n)+words+1)
	for i, limb := range n {
		z[i+words] |= limb << shift
		if shift != 0 {
			z[i+words+1] = limb >> (64 - shift)
		}
	}
	return z.norm()
}

// fltNatDiv is n / d and its remainder, for d above zero.
func fltNatDiv(n fltNat, d uint64) (fltNat, uint64) {
	q := make(fltNat, len(n))
	var rem uint64
	for i := len(n) - 1; i >= 0; i-- {
		q[i], rem = bits.Div64(rem, n[i], d)
	}
	return q.norm(), rem
}

// fltQuo is n / d rounded once to the nearest float64, a half going to even, as Python's int / int
// is; ok is false past float64's range. d is above zero, so a quotient that is not zero is at least
// 2^-64 and never subnormal.
func fltQuo(n fltNat, d uint64) (float64, bool) {
	if len(n) == 0 {
		return 0, true
	}
	// Shift n up until the quotient has fltMantBits + fltQuoGuard bits or more: the 53 the float
	// keeps, the half below them and the bits that, with the remainder, say whether more is set.
	up := max(0, fltMantBits+fltQuoGuard+bits.Len64(d)-n.bitLen())
	q, rem := fltNatDiv(fltNatShl(n, up), d)
	cut := q.bitLen() - fltMantBits
	var mant uint64
	for i := fltMantBits - 1; i >= 0; i-- {
		mant = mant<<1 | q.bit(cut+i)
	}
	if q.bit(cut-1) == 1 && (rem != 0 || q.anyBelow(cut-1) || mant&1 == 1) {
		mant++
	}
	f := math.Ldexp(float64(mant), cut-up)
	return f, !math.IsInf(f, 0)
}

// Repr is repr() of a str: in single quotes, or double quotes when s holds a single quote and no
// double one; a backslash and the chosen quote escaped; \t, \n and \r as those escapes; any other
// character that is not printable as \xhh, \uhhhh or \Uhhhhhhhh, the shortest that holds it.
func Repr(s string) string {
	quote := '\''
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var b strings.Builder
	b.WriteRune(quote)
	for _, r := range s {
		switch {
		case r == quote || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case unicode.IsPrint(r):
			// Go's printable set is Python's: letters, marks, numbers, punctuation, symbols and
			// the ASCII space.
			b.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r <= 0xffff:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteRune(quote)
	return b.String()
}

// The lengths, in UTF-8 bytes, of the strings date.fromisoformat reads: YYYYWww, YYYYMMDD or
// YYYY-Www, and YYYY-MM-DD or YYYY-Www-D.
const (
	fltISOShort = 7
	fltISOMid   = 8
	fltISOLong  = 10
)

// The years a Python date holds.
const (
	fltMinYear = 1
	fltMaxYear = 9999
)

// fltWeeks is the weeks most ISO years have; a year that starts on a Thursday, or a leap year that
// starts on a Wednesday, has one more.
const fltWeeks = 52

// DateFromISO is date.fromisoformat(s).isoformat() as python3 3.11 and later read s: YYYY-MM-DD,
// YYYYMMDD, YYYY-Www-D, YYYYWwwD, YYYY-Www and YYYYWww, digits in ASCII and the date one that
// exists. Like CPython's C reader it reads only a string of 7, 8 or 10 bytes, and never checks
// what follows the form it read, so "2026100112" is 2026-10-01. ok is false where Python raises
// ValueError.
func DateFromISO(s string) (string, bool) {
	if n := len(s); n != fltISOShort && n != fltISOMid && n != fltISOLong {
		return "", false
	}
	year, p, ok := fltDigits(s, 0, 4)
	if !ok {
		return "", false
	}
	dash := fltByte(s, p) == '-'
	if dash {
		p++
	}
	var month, day, week int
	if fltByte(s, p) == 'W' {
		if week, p, ok = fltDigits(s, p+1, 2); !ok {
			return "", false
		}
		day = 1
		if p < len(s) {
			if dash {
				if fltByte(s, p) != '-' {
					return "", false
				}
				p++
			}
			if day, _, ok = fltDigits(s, p, 1); !ok {
				return "", false
			}
		}
		return fltISOWeek(year, week, day)
	}
	if month, p, ok = fltDigits(s, p, 2); !ok {
		return "", false
	}
	if dash {
		if fltByte(s, p) != '-' {
			return "", false
		}
		p++
	}
	if day, _, ok = fltDigits(s, p, 2); !ok {
		return "", false
	}
	return fltYMD(year, time.Month(month), day)
}

// fltByte is s[i], or 0, as C's string end reads, past s's end.
func fltByte(s string, i int) byte {
	if i < len(s) {
		return s[i]
	}
	return 0
}

// fltDigits is the number in s's n ASCII digits from p, and the place after them; ok is false when
// one of them is not a digit.
func fltDigits(s string, p, n int) (int, int, bool) {
	v := 0
	for i := range n {
		c := fltByte(s, p+i)
		if !fltIsDigit(c) {
			return 0, 0, false
		}
		v = v*numIntBase + int(c-'0')
	}
	return v, p + n, true
}

// fltYMD is the date's isoformat, when year, month and day name a day a Python date holds.
func fltYMD(year int, month time.Month, day int) (string, bool) {
	t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if year < fltMinYear || year > fltMaxYear || t.Month() != month || t.Day() != day {
		return "", false
	}
	return t.Format(time.DateOnly), true
}

// fltISOWeek is the isoformat of the day ISO year, week and weekday (1 for Monday to 7) name, as
// CPython's iso_to_ymd reads them: week 53 only in a year that has one, and a day past year 9999
// refused.
func fltISOWeek(year, week, day int) (string, bool) {
	if year < fltMinYear || year > fltMaxYear || day < 1 || day > 7 {
		return "", false
	}
	jan1 := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC).Weekday()
	leap := time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC).YearDay() == 366
	long := jan1 == time.Thursday || (jan1 == time.Wednesday && leap)
	if week < 1 || week > fltWeeks+1 || (week == fltWeeks+1 && !long) {
		return "", false
	}
	// Week 1 is the week that holds 4 January; its Monday is that day less its days since Monday.
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, time.UTC)
	monday := jan4.AddDate(0, 0, -((int(jan4.Weekday()) + 6) % 7))
	t := monday.AddDate(0, 0, (week-1)*7+day-1)
	return fltYMD(t.Year(), t.Month(), t.Day())
}
