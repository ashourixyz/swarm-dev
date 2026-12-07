package pyfmt

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// numbersFile is what python3 printed for every case, recorded once, so the test starts no python3
// and still holds once the Python sections are gone. Each float is its repr(), which strconv reads
// back to the same double; "-nan" is a NaN with its sign bit set.
const numbersFile = "testdata/numbers.json"

// numResult is what Python gave: Out on success, Error (the exception's message) when it raised.
type numResult struct {
	Out   *string `json:"out"`
	Error *string `json:"error"`
}

// numCases is numbersFile's shape.
type numCases struct {
	Python string `json:"python"`
	// DigitZeros is the zero of every run of ten decimal digits Python's Unicode tables know.
	DigitZeros []rune `json:"digit_zeros"`
	Median     []struct {
		Values []string `json:"values"`
		numResult
	} `json:"median"`
	P90 []struct {
		Values []string `json:"values"`
		numResult
	} `json:"p90"`
	Round []struct {
		Value string `json:"value"`
		numResult
	} `json:"round"`
	G []struct {
		Value string `json:"value"`
		Out   string `json:"out"`
	} `json:"g"`
	Fixed []struct {
		Value  string `json:"value"`
		Places int    `json:"places"`
		Out    string `json:"out"`
	} `json:"fixed"`
	Int []struct {
		Text string `json:"text"`
		numResult
	} `json:"int"`
}

func loadNumbers(t *testing.T) numCases {
	t.Helper()
	raw, err := os.ReadFile(numbersFile)
	if err != nil {
		t.Fatal(err)
	}
	var c numCases
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatalf("%s: %v", numbersFile, err)
	}
	if c.Python == "" || len(c.DigitZeros) == 0 || len(c.Median) == 0 || len(c.P90) == 0 ||
		len(c.Round) == 0 || len(c.G) == 0 || len(c.Fixed) == 0 || len(c.Int) == 0 {
		t.Fatalf("%s is missing its python version or a table: %+v", numbersFile, c)
	}
	return c
}

func parseFloat(t *testing.T, s string) float64 {
	t.Helper()
	if s == "-nan" {
		return math.Copysign(math.NaN(), -1)
	}
	x, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf("case value %q: %v", s, err)
	}
	return x
}

func parseFloats(t *testing.T, ss []string) []float64 {
	t.Helper()
	xs := make([]float64, len(ss))
	for i, s := range ss {
		xs[i] = parseFloat(t, s)
	}
	return xs
}

// checkResult fails the case when Go's answer is not Python's: the same error text when Python
// raised, else no error and got == the recorded out.
func checkResult(t *testing.T, what string, want numResult, got string, err error) {
	t.Helper()
	switch {
	case want.Error != nil && err == nil:
		t.Errorf("%s = %q, want Python's error %q", what, got, *want.Error)
	case want.Error != nil && err.Error() != *want.Error:
		t.Errorf("%s fails with %q, want Python's %q", what, err, *want.Error)
	case want.Error == nil && err != nil:
		t.Errorf("%s fails with %q, want %q", what, err, *want.Out)
	case want.Error == nil && got != *want.Out:
		t.Errorf("%s = %q, want %q", what, got, *want.Out)
	}
}

// sameFloat reports whether a and b are one double, telling -0.0 from 0.0, since f"{x:.1f}" does.
func sameFloat(a, b float64) bool {
	return math.Float64bits(a) == math.Float64bits(b)
}

// checkFloat is checkResult for a float, compared as a double rather than as text.
func checkFloat(t *testing.T, what string, want numResult, got float64, err error) {
	t.Helper()
	if want.Error == nil && err == nil {
		if w := parseFloat(t, *want.Out); !sameFloat(got, w) {
			t.Errorf("%s = %s, want %s", what, strconv.FormatFloat(got, 'g', -1, 64), *want.Out)
		}
		return
	}
	checkResult(t, what, want, strconv.FormatFloat(got, 'g', -1, 64), err)
}

func TestMedianMatchesPython(t *testing.T) {
	for _, c := range loadNumbers(t).Median {
		got, err := Median(parseFloats(t, c.Values))
		checkFloat(t, "Median("+strings.Join(c.Values, ", ")+")", c.numResult, got, err)
	}
}

func TestP90MatchesPython(t *testing.T) {
	for _, c := range loadNumbers(t).P90 {
		what := "P90(" + strings.Join(c.Values, ", ") + ")"
		got, err := P90(parseFloats(t, c.Values))
		checkFloat(t, what, c.numResult, got, err)
		// The sections also take the p90 of ints and print it with str(): the int case must agree.
		if ints, ok := asInts(c.Values); ok {
			n, err := P90(ints)
			checkResult(t, what+" of ints", c.numResult, strconv.Itoa(n), err)
		}
	}
}

// asInts is ss read as ints, when every one is an int literal.
func asInts(ss []string) ([]int, bool) {
	ns := make([]int, len(ss))
	for i, s := range ss {
		n, err := strconv.Atoi(s)
		if err != nil {
			return nil, false
		}
		ns[i] = n
	}
	return ns, true
}

func TestRoundMatchesPython(t *testing.T) {
	for _, c := range loadNumbers(t).Round {
		n, err := Round(parseFloat(t, c.Value))
		checkResult(t, "Round("+c.Value+")", c.numResult, strconv.Itoa(n), err)
	}
}

func TestGMatchesPython(t *testing.T) {
	for _, c := range loadNumbers(t).G {
		if got := G(parseFloat(t, c.Value)); got != c.Out {
			t.Errorf("G(%s) = %q, want %q", c.Value, got, c.Out)
		}
	}
}

func TestFixedMatchesPython(t *testing.T) {
	for _, c := range loadNumbers(t).Fixed {
		if got := Fixed(parseFloat(t, c.Value), c.Places); got != c.Out {
			t.Errorf("Fixed(%s, %d) = %q, want %q", c.Value, c.Places, got, c.Out)
		}
	}
}

func TestIntMatchesPython(t *testing.T) {
	for _, c := range loadNumbers(t).Int {
		n, err := Int(c.Text)
		checkResult(t, "Int("+strconv.Quote(c.Text)+")", c.numResult, strconv.Itoa(n), err)
	}
}

// If Median or P90 sorted the caller's slice in place, a section that reads its list again after
// would read it reordered: this goes red.
func TestMedianAndP90LeaveTheirInput(t *testing.T) {
	xs := []float64{3, 1, 2}
	if _, err := Median(xs); err != nil {
		t.Fatal(err)
	}
	if _, err := P90(xs); err != nil {
		t.Fatal(err)
	}
	if want := []float64{3, 1, 2}; !slices.Equal(xs, want) {
		t.Errorf("Median and P90 left %v, want %v", xs, want)
	}
}

// Python gives a big int where Go's int ends. If Round or Int dropped its range check, a value
// past the int would come back as a wrong number with no error: this goes red.
func TestPastGoIntFails(t *testing.T) {
	for _, x := range []float64{math.Ldexp(1, 63), -math.Ldexp(1, 64), 1e300} {
		if n, err := Round(x); err == nil {
			t.Errorf("Round(%g) = %d, want an error: Python's answer is past Go's int", x, n)
		}
	}
	if n, err := Round(-math.Ldexp(1, 63)); err != nil || n != math.MinInt {
		t.Errorf("Round(-2^63) = %d, %v, want %d: Go's int holds it", n, err, math.MinInt)
	}
	for _, s := range []string{"9223372036854775808", "-9223372036854775809"} {
		if n, err := Int(s); err == nil {
			t.Errorf("Int(%q) = %d, want an error: Python's answer is past Go's int", s, n)
		}
	}
}

// numDigit reads a digit's value as its distance from the start of its unicode.Nd range, mod 10.
// If that misread a run, say one whose range starts a code point off, or a script's digits went
// unread, int() of them would read wrong or fail where Python reads them: this goes red, for every
// run of ten python3 knows.
func TestDigitsMatchPython(t *testing.T) {
	for _, zero := range loadNumbers(t).DigitZeros {
		for want := range numDigitRun {
			if got, ok := numDigit(zero + rune(want)); !ok || got != want {
				t.Errorf("numDigit(%U) = %d, %v, want %d, true", zero+rune(want), got, ok, want)
			}
		}
	}
}

// Python's median or p90 of a list holding a NaN depends on where its sort left the NaN, which Go
// does not copy. If Median or P90 dropped the NaN check, they would give a figure Python may not
// print, with no error: this goes red.
func TestMedianAndP90RefuseNaN(t *testing.T) {
	for _, xs := range [][]float64{{1, math.NaN(), 2}, {math.NaN()}, {1, 2, 3, 4, 5, 6, 7, 8, 9, math.NaN()}} {
		if m, err := Median(xs); err != numErrSortNaN {
			t.Errorf("Median(%v) = %v, %v, want error %q", xs, m, err, numErrSortNaN)
		}
		if p, err := P90(xs); err != numErrSortNaN {
			t.Errorf("P90(%v) = %v, %v, want error %q", xs, p, err, numErrSortNaN)
		}
	}
}
