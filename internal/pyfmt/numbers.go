// Package pyfmt holds the Python number and time rules the flow sections print through, so a port
// of a section gives the figures its Python gave and no port writes its own copy of a rule.
//
// numbers.go has the numbers: statistics.median, the nearest-rank p90 the sections take,
// round(), format(x, "g"), f"{x:.Nf}" and int() of a string. time.go has the times. Each function
// fails where the Python raises, with the message Python gives, so a section that fails says what
// its Python said.
package pyfmt

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// numError is an error the rules here give: a constant, so no caller can reassign one, and each
// is compared with ==.
type numError string

func (e numError) Error() string { return string(e) }

// Python's messages where the rules here raise.
const (
	numErrNoMedian numError = "no median for empty data"
	numErrIndex    numError = "list index out of range"
	numErrInf      numError = "cannot convert float infinity to integer"
	numErrNaN      numError = "cannot convert float NaN to integer"
)

// numErrSortNaN is where Median and P90 part from Python: Python sorts with < alone, which is false
// both ways for a NaN, so a NaN stays wherever the sort's steps leave it and the median or p90 of
// a list holding one depends on the order the list came in. Go does not copy those steps, and says
// so in place of a figure.
const numErrSortNaN numError = "a value is NaN, and where Python's sort leaves a NaN depends on the list's order"

// numGDigits is the significant digits format(x, "g") keeps when the spec names no precision.
const numGDigits = 6

// numGLow is the lowest decimal exponent format(x, "g") writes in fixed form.
const numGLow = -4

// numDigitRun is how many code points a run of Unicode decimal digits takes: zero to nine.
const numDigitRun = 10

// numReprMax is how many code points of the repr int()'s message keeps (CPython's %.200R).
const numReprMax = 200

// numIntBase is the base int() reads a string in when given none.
const numIntBase = 10

// numIntMaxDigits is the most digits int() reads from a string, by default
// (sys.get_int_max_str_digits()); a python3 run with PYTHONINTMAXSTRDIGITS set reads another.
const numIntMaxDigits = 4300

// Median is statistics.median: the middle of the sorted values, or the mean of the two middles
// when their count is even. It sorts a copy, so xs is left as it was. A NaN among xs fails.
func Median(xs []float64) (float64, error) {
	n := len(xs)
	if n == 0 {
		return 0, numErrNoMedian
	}
	s, err := numSorted(xs)
	if err != nil {
		return 0, err
	}
	if n%2 == 1 {
		return s[n/2], nil
	}
	return (s[n/2-1] + s[n/2]) / 2, nil
}

// P90 is the nearest-rank 90th percentile the sections take as s[-(-9 * len(s) // 10) - 1] of
// the sorted values: the value at index ceil(0.9n) - 1. It sorts a copy, so xs is left as it was,
// and gives the value itself, so a section that prints str() of an int still prints the int. A
// NaN among xs fails.
func P90[T int | float64](xs []T) (T, error) {
	n := len(xs)
	if n == 0 {
		var zero T
		return zero, numErrIndex
	}
	s, err := numSorted(xs)
	if err != nil {
		var zero T
		return zero, err
	}
	// -(-9n // 10) is ceil(9n / 10) in Python, whose // rounds down.
	return s[(9*n+9)/10-1], nil
}

// numSorted is a sorted copy of xs, sorted as Python's sorted() does: stably, so values that
// compare equal, such as -0.0 and 0.0, keep their order, and the median of [-0.0, 0.0, -0.0] is 0.0.
// A NaN fails with numErrSortNaN.
func numSorted[T int | float64](xs []T) ([]T, error) {
	for _, x := range xs {
		// Only a NaN is not equal to itself.
		if x != x {
			return nil, numErrSortNaN
		}
	}
	s := slices.Clone(xs)
	slices.SortStableFunc(s, cmp.Compare[T])
	return s, nil
}

// Round is round(x) to an int: a half goes to the even neighbour, judged on the float's exact
// value, so round(2.5) is 2 and round(2.675) is 3. Infinity and NaN fail as in Python. A value past
// Go's int, which Python would give as a big int, fails too.
func Round(x float64) (int, error) {
	switch {
	case math.IsInf(x, 0):
		return 0, numErrInf
	case math.IsNaN(x):
		return 0, numErrNaN
	}
	r := math.RoundToEven(x)
	// float64(math.MaxInt) rounds up to 2^63, which no int holds.
	if r >= float64(math.MaxInt) || r < float64(math.MinInt) {
		return 0, fmt.Errorf("round(%s) is past Go's int, which Python would give as a big int", strconv.FormatFloat(x, 'g', -1, 64))
	}
	return int(r), nil
}

// G is format(x, "g"): 6 significant digits, rounded half to even on the exact value; the exponent
// form when the rounded value's exponent is below -4 or 6 and above; trailing zeros and a bare
// decimal point cut from either form.
func G(x float64) string {
	if s, ok := numSpecial(x); ok {
		return s
	}
	e := strconv.FormatFloat(x, 'e', numGDigits-1, 64)
	mant, exp, _ := strings.Cut(e, "e")
	n, err := strconv.Atoi(exp)
	if err != nil {
		panic("pyfmt: strconv wrote an exponent that is not a number: " + e)
	}
	if n < numGLow || n >= numGDigits {
		// Go writes the exponent as Python does: a sign and at least two digits.
		return numTrimZeros(mant) + "e" + exp
	}
	return numTrimZeros(strconv.FormatFloat(x, 'f', numGDigits-1-n, 64))
}

// Fixed is f"{x:.Nf}" with N = places: rounded half to even on the exact value, and a negative zero,
// or a negative value that rounds to zero, keeps its minus sign as Python's does ("-0.0").
func Fixed(x float64, places int) string {
	if s, ok := numSpecial(x); ok {
		return s
	}
	return strconv.FormatFloat(x, 'f', places, 64)
}

// numSpecial is how Python writes infinity and NaN in every float format: "inf", "-inf" and "nan",
// with no sign on a NaN whatever its sign bit; ok is false for any other value.
func numSpecial(x float64) (string, bool) {
	switch {
	case math.IsNaN(x):
		return "nan", true
	case math.IsInf(x, 1):
		return "inf", true
	case math.IsInf(x, -1):
		return "-inf", true
	}
	return "", false
}

// numTrimZeros cuts the trailing zeros of a number's fraction, then the decimal point if nothing is
// left after it; a number with no decimal point is left as it is.
func numTrimZeros(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

// Int is int(s) of a str, base 10: whitespace either side, a + or - sign, then decimal digits with
// single underscores between them; a digit is any character Unicode gives a decimal value, so the
// Arabic-Indic "٣" reads as 3. Anything else fails with Python's ValueError text, which quotes s's
// repr, cut to 200 characters. A string that reads but has more than 4300 digits, counting leading
// zeros and not the sign or underscores, fails with Python's limit message, whatever its value.
// Python reads a value past Go's int as a big int, where Int fails.
// s is UTF-8; the character tables are Go's Unicode version, which may be newer than a python3's.
func Int(s string) (int, error) {
	ascii, ok := numIntASCII(s)
	if !ok {
		return 0, fmt.Errorf("invalid literal for int() with base %d: %s", numIntBase, numTruncate(numRepr(s), numReprMax))
	}
	if digits := len(strings.TrimPrefix(ascii, "-")); digits > numIntMaxDigits {
		//lint:ignore ST1005 Python's ValueError text, word for word, starts with a capital
		return 0, fmt.Errorf("Exceeds the limit (%d digits) for integer string conversion: value has %d digits; use sys.set_int_max_str_digits() to increase the limit", numIntMaxDigits, digits)
	}
	n, err := strconv.ParseInt(ascii, numIntBase, 0)
	if err != nil {
		return 0, fmt.Errorf("int(%s) is past Go's int, which Python would give as a big int", numTruncate(numRepr(s), numReprMax))
	}
	return int(n), nil
}

// numIntASCII is s as an optional "-" and ASCII digits, when s is what int() reads; ok is false
// when int() refuses it.
func numIntASCII(s string) (string, bool) {
	t := strings.TrimFunc(s, numIntSpace)
	var b strings.Builder
	if t != "" && (t[0] == '+' || t[0] == '-') {
		if t[0] == '-' {
			b.WriteByte('-')
		}
		t = t[1:]
	}
	// afterDigit says the last character read was a digit, which an underscore must follow and
	// which the string must end on.
	afterDigit := false
	for _, r := range t {
		if r == '_' {
			if !afterDigit {
				return "", false
			}
			afterDigit = false
			continue
		}
		d, ok := numDigit(r)
		if !ok {
			return "", false
		}
		b.WriteByte(byte('0' + d))
		afterDigit = true
	}
	return b.String(), afterDigit
}

// numIntSpace is the whitespace int() strips: ASCII's space, \t, \n, \v, \f and \r, and every
// non-ASCII character Unicode calls white space. ASCII's \x1c to \x1f, which str.isspace() counts,
// int() does not strip.
func numIntSpace(r rune) bool {
	if r < utf8.RuneSelf {
		return strings.ContainsRune(" \t\n\v\f\r", r)
	}
	return unicode.IsSpace(r)
}

// numDigit is the decimal value of r, when Unicode gives r one. Unicode puts each script's decimal
// digits in a run of ten from zero, and Go's table of them (unicode.Nd) holds those runs whole,
// several to a range where runs touch, so the value is the distance from the range's start, mod 10.
func numDigit(r rune) (int, bool) {
	if r < utf8.RuneSelf {
		if r >= '0' && r <= '9' {
			return int(r - '0'), true
		}
		return 0, false
	}
	for _, g := range unicode.Nd.R16 {
		if lo, hi := rune(g.Lo), rune(g.Hi); r >= lo && r <= hi {
			return int(r-lo) % numDigitRun, true
		}
	}
	for _, g := range unicode.Nd.R32 {
		if lo, hi := rune(g.Lo), rune(g.Hi); r >= lo && r <= hi {
			return int(r-lo) % numDigitRun, true
		}
	}
	return 0, false
}

// numRepr is repr() of a str: in single quotes, or double quotes when s holds a single quote and no
// double one; a backslash and the chosen quote escaped; \t, \n and \r as those escapes; any other
// character that is not printable as \xhh, \uhhhh or \Uhhhhhhhh, the shortest that holds it.
func numRepr(s string) string {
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

// numTruncate is s cut to its first limit code points.
func numTruncate(s string, limit int) string {
	i := 0
	for j := range s {
		if i == limit {
			return s[:j]
		}
		i++
	}
	return s
}
