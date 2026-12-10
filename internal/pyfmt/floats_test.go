package pyfmt

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// floatsFile is what python3 printed for floats.go's cases, recorded once, so the test starts no
// python3 and still holds once the Python sections are gone. Each float is its repr(), "-nan" for
// a NaN with its sign bit set; Error is the exception's message where Python raised.
const floatsFile = "testdata/floats.json"

// fltCases is floatsFile's shape.
type fltCases struct {
	Python string `json:"python"`
	Float  []struct {
		Text string `json:"text"`
		numResult
	} `json:"float"`
	Round []struct {
		Value  string `json:"value"`
		Places uint   `json:"places"`
		Out    string `json:"out"`
	} `json:"round"`
	Mean []struct {
		Values []string `json:"values"`
		numResult
	} `json:"mean"`
	Repr []struct {
		Text string `json:"text"`
		Out  string `json:"out"`
	} `json:"repr"`
	Date []struct {
		Text string `json:"text"`
		numResult
	} `json:"date"`
}

func loadFloats(t *testing.T) fltCases {
	t.Helper()
	raw, err := os.ReadFile(floatsFile)
	if err != nil {
		t.Fatal(err)
	}
	var c fltCases
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatalf("%s: %v", floatsFile, err)
	}
	if c.Python == "" || len(c.Float) == 0 || len(c.Round) == 0 || len(c.Mean) == 0 || len(c.Repr) == 0 || len(c.Date) == 0 {
		t.Fatalf("%s is missing its python version or a table: %+v", floatsFile, c)
	}
	return c
}

// fltRequire fails when a table lost a case the rules hinge on, so a re-recording that drops one
// goes red here rather than leaving that rule unchecked.
func fltRequire(t *testing.T, table string, have []string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !slices.Contains(have, w) {
			t.Errorf("%s's %s table has no case %q", floatsFile, table, w)
		}
	}
}

// If Float read a form Python refuses (a doubled underscore, a bare e) or refused one Python reads
// (underscores between digits, whitespace, inf and nan in any case, a non-ASCII digit), a section's
// num() would count a cell it skips or skip one it counts: this goes red.
func TestFloatMatchesPython(t *testing.T) {
	c := loadFloats(t)
	var texts []string
	for _, f := range c.Float {
		texts = append(texts, f.Text)
		what := "Float(" + strconv.Quote(f.Text) + ")"
		got, ok := Float(f.Text)
		switch {
		case f.Error != nil && ok:
			t.Errorf("%s = %v, true, want false: Python raised %q", what, got, *f.Error)
		case f.Error == nil && !ok:
			t.Errorf("%s = false, want %s", what, *f.Out)
		case f.Error == nil && !sameFloat(got, parseFloat(t, *f.Out)):
			t.Errorf("%s = %s, want %s", what, strconv.FormatFloat(got, 'g', -1, 64), *f.Out)
		}
	}
	fltRequire(t, "float", texts, "1_0", "1__0", " 2.5 ", "-inf", "NaN", "1e3", "", "x")
}

// If RoundTo rounded a half up, or rounded the decimal it reads rather than the float's exact
// value, round(0.25, 1) would give 0.3 or round(2.675, 2) 2.68, where Python gives 0.2 and 2.67:
// this goes red.
func TestRoundToMatchesPython(t *testing.T) {
	c := loadFloats(t)
	var have []string
	for _, r := range c.Round {
		have = append(have, r.Value+"@"+strconv.FormatUint(uint64(r.Places), 10))
		got, want := RoundTo(parseFloat(t, r.Value), r.Places), parseFloat(t, r.Out)
		if !sameFloat(got, want) {
			t.Errorf("RoundTo(%s, %d) = %s, want %s", r.Value, r.Places, strconv.FormatFloat(got, 'g', -1, 64), r.Out)
		}
	}
	fltRequire(t, "round", have, "0.25@1", "0.25@2", "0.35@1", "0.35@2", "2.675@1", "2.675@2")
}

// fltMeanArgs is the case's values as pyjson decodes them: an int64 where one holds it, else a
// pyjson.BigInt.
func fltMeanArgs(values []string) []any {
	xs := make([]any, len(values))
	for i, v := range values {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			xs[i] = n
		} else {
			xs[i] = pyjson.BigInt(v)
		}
	}
	return xs
}

// If Mean summed in int64, [2^62, 2^62, 2^62] would wrap; if it summed in float64, or rounded the
// sum before it divided, the mean of [2^53+1, 0, 0] would come out one below Python's
// 3002399751580331; if it divided in ints, the mean of [1, 2] would be 1: this goes red.
func TestMeanMatchesPython(t *testing.T) {
	c := loadFloats(t)
	var have []string
	for _, m := range c.Mean {
		joined := strings.Join(m.Values, ", ")
		have = append(have, joined)
		got, err := Mean(fltMeanArgs(m.Values))
		checkFloat(t, "Mean(["+joined+"])", m.numResult, got, err)
	}
	fltRequire(t, "mean", have, "1, 2", "1, 2, 2", "7", "9007199254740993, 0, 0",
		"4611686018427387904, 4611686018427387904, 4611686018427387904", "100000000000000000000, 1")
}

// If Mean took a type pyjson never decodes an int to, or a BigInt that is not an int's digits, it
// would give a figure for a list Python could not take the mean of: this goes red.
func TestMeanRefusesNonInts(t *testing.T) {
	for _, xs := range [][]any{{int64(1), 2.5}, {1}, {pyjson.BigInt("12x")}, {pyjson.BigInt("-")}} {
		if m, err := Mean(xs); err == nil || !errors.Is(err, fltErrNotAnInt) && !errors.Is(err, fltErrBadBigInt) {
			t.Errorf("Mean(%#v) = %v, %v, want a refusal", xs, m, err)
		}
	}
}

// If Repr picked the wrong quote, or let a character through that Python escapes, a section that
// prints {landed!r} would print another string than Python's: this goes red.
func TestReprMatchesPython(t *testing.T) {
	c := loadFloats(t)
	var have []string
	for _, r := range c.Repr {
		have = append(have, r.Text)
		if got := Repr(r.Text); got != r.Out {
			t.Errorf("Repr(%q) = %s, want %s", r.Text, got, r.Out)
		}
	}
	fltRequire(t, "repr", have, "x'y", `a"b`, "\t", "é")
}

// If DateFromISO read a form date.fromisoformat refuses (a time after the date, a day that does not
// exist, week 53 of a 52-week year) or refused one it reads (YYYYMMDD, the week forms), features'
// landed_day would judge a feature Python cannot date, or miss one it can: this goes red.
func TestDateFromISOMatchesPython(t *testing.T) {
	c := loadFloats(t)
	var have []string
	for _, d := range c.Date {
		have = append(have, d.Text)
		got, ok := DateFromISO(d.Text)
		what := "DateFromISO(" + strconv.Quote(d.Text) + ")"
		switch {
		case d.Error != nil && ok:
			t.Errorf("%s = %q, true, want false: Python raised %q", what, got, *d.Error)
		case d.Error == nil && (!ok || got != *d.Out):
			t.Errorf("%s = %q, %v, want %q", what, got, ok, *d.Out)
		}
	}
	fltRequire(t, "date", have, "2026-10-01", "20261001", "2026-W40-3", "2026-10-01T09:00")
}

// fltQuo rounds n / d once. If its rounding read only the half bit, and not the bits below it and
// the remainder, a quotient just past a half would go to even where Python rounds it up: this goes
// red, for quotients that the recorded table's few cases do not reach.
func TestFltQuoRoundsOnce(t *testing.T) {
	// 2^53 + 1 is a half between two floats; + 1/3 and - 1/3 put it just either side.
	n := fltNatMulAdd(nil, 1, 1<<53+1)
	n3 := fltNatMulAdd(n, 3, 0)
	for _, c := range []struct {
		n    fltNat
		d    uint64
		want float64
	}{
		{n, 1, 1 << 53},
		{fltNatAdd(n3, fltNat{1}), 3, 1<<53 + 2},
		{fltNatSub(n3, fltNat{1}), 3, 1 << 53},
		{fltNatMulAdd(nil, 1, 1), 3, 1.0 / 3},
		{fltNatShl(fltNat{1}, 1024), 1, math.Inf(1)},
	} {
		got, ok := fltQuo(c.n, c.d)
		if math.IsInf(c.want, 0) {
			if ok {
				t.Errorf("fltQuo(%v, %d) = %v, true, want false: past float64", c.n, c.d, got)
			}
			continue
		}
		if !ok || got != c.want {
			t.Errorf("fltQuo(%v, %d) = %v, %v, want %v", c.n, c.d, got, ok, c.want)
		}
	}
}
