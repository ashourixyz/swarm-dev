package plugin

import (
	"cmp"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/merge"
)

// newerSep parts a version into the fields Newer compares.
const newerSep = "."

// Newer reports whether latest is above have, as bin/swarm.sh's show_version asked python3:
// `tuple(int(x) for x in s.split('.'))` for each, then latest's tuple above have's. Each field is
// Python's int() (merge.PyInt), so spaces, underscores between digits, a sign and any Unicode
// decimal digit count as int() counts them, and a field may pass 64 bits. The tuples compare field
// by field, and a tuple that runs out first with the same start is the lower, so 1.2.0 is above 1.2
// and a fourth field counts. A field int() refuses, in either version, gives false: the Python
// raised and the warning never printed. This is not release.VersionGT, which reads 1.2.0 as not
// above 1.2 and ignores a fourth field.
func Newer(have, latest string) bool {
	h, ok := newerTuple(have)
	if !ok {
		return false
	}
	l, ok := newerTuple(latest)
	if !ok {
		return false
	}
	return slices.CompareFunc(l, h, newerCompare) > 0
}

// newerTuple is s's fields as Python's int() reads each, in merge.PyInt's digits, or false when it
// refuses one.
func newerTuple(s string) ([]string, bool) {
	fields := strings.Split(s, newerSep)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		digits, err := merge.PyInt(f)
		if err != nil {
			return nil, false
		}
		out = append(out, digits)
	}
	return out, true
}

// newerMinus is the sign merge.PyInt puts before a negative value's digits.
const newerMinus = "-"

// newerCompare orders two of merge.PyInt's answers by value, at any length: a minus sign, then digits
// with no leading zero, or 0. Magnitudes compare by length, then digit by digit; a negative is below
// every other value, and two negatives compare by their magnitudes reversed.
func newerCompare(a, b string) int {
	an, bn := strings.HasPrefix(a, newerMinus), strings.HasPrefix(b, newerMinus)
	if an != bn {
		if an {
			return -1
		}
		return 1
	}
	am, bm := strings.TrimPrefix(a, newerMinus), strings.TrimPrefix(b, newerMinus)
	c := cmp.Or(cmp.Compare(len(am), len(bm)), strings.Compare(am, bm))
	if an {
		return -c
	}
	return c
}
