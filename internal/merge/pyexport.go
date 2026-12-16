package merge

import "slices"

// PyInt is Python's int(s) in base 10, as the decimal digits of its value, for callers outside the
// package: pyInt, with its ValueError text word for word.
func PyInt(s string) (string, error) {
	return pyInt(s)
}

// SortedDumps returns json.dumps(v, sort_keys=True): Dumps with each object's keys sorted by code
// point, as Python sorts str keys, at every depth.
func SortedDumps(v any) string {
	return Dumps(pyexportSorted(v))
}

// pyexportSorted is a copy of v with each object's keys in code point order, in lists and objects at
// every depth. Every other value is as it was.
func pyexportSorted(v any) any {
	switch v := v.(type) {
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = pyexportSorted(x)
		}
		return out
	case *Object:
		keys := slices.Clone(v.keys)
		slices.SortFunc(keys, func(a, b string) int { return slices.Compare(pyexportRunes(a), pyexportRunes(b)) })
		out := &Object{}
		for _, k := range keys {
			out.Set(k, pyexportSorted(v.vals[k]))
		}
		return out
	}
	return v
}

// pyexportRunes is s's code points as the writers read them (pyRune), so a byte that is not UTF-8
// sorts as the surrogate Python would hold for it, not as the byte.
func pyexportRunes(s string) []rune {
	var rs []rune
	for i := 0; i < len(s); {
		r, n := pyRune(s[i:])
		rs = append(rs, r)
		i += n
	}
	return rs
}
