package faillines

import (
	"strings"
	"unicode"
)

// Matcher is one pattern a FAIL line of a PR body may match: a test's name from NamePat, or a new
// test file's path from FilePat. Covered runs it as Python's re.search runs fail_lines' pattern.
type Matcher struct {
	// parts are the literal runs of a name, joined by any run of characters; nil for a path.
	parts []string
	// alts are a path and its bare file name, tried after an optional ./; nil for a name.
	alts []string
}

// NamePat is fail_lines' name_pat: the name split on each unescaped expansion (a dollar sign not
// after a backslash, then a word, {...} or (...)), which stands for what it expands to, maybe
// nothing. Each part has a backslash before a non-word character dropped. The parts are joined by
// any run of characters, and no word character stands just before or after the whole.
func NamePat(name string) Matcher {
	parts := matchSplit([]rune(name))
	for i, p := range parts {
		parts[i] = matchUnescape([]rune(p))
	}
	return Matcher{parts: parts}
}

// FilePat is fail_lines' file_pat: the path or its bare file name, maybe after ./, with none of
// [\w./-] before it, and after it neither [\w/-] nor a full stop then a word character. So a full
// stop may end the sentence, but never starts an extension.
func FilePat(path string) Matcher {
	base := path[strings.LastIndex(path, "/")+1:]
	return Matcher{alts: []string{path, base}}
}

// Covered is whether a line of body holding FAIL matches any of ms, with the body split into lines
// as Python's str.splitlines splits it.
func Covered(ms []Matcher, body string) bool {
	for _, line := range strings.FieldsFunc(body, matchLineBreak) {
		if !strings.Contains(line, "FAIL") {
			continue
		}
		rs := []rune(line)
		for _, m := range ms {
			if m.search(rs) {
				return true
			}
		}
	}
	return false
}

// search is whether m matches anywhere in line, which holds no line break.
func (m Matcher) search(line []rune) bool {
	if m.parts != nil {
		return matchName(line, m.parts)
	}
	return matchFile(line, m.alts)
}

// matchWord is Python's \w over a str: a letter, a number or an underscore. It agrees with Python's
// on every rune both Unicode tables know; a rune Go's newer table knows and Python's does not is a
// word rune here alone.
func matchWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) }

// matchLineBreak is whether str.splitlines ends a line at r. It splits \r\n in two, which leaves an
// empty line that holds no FAIL.
func matchLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
		return true
	}
	return false
}

// matchAt is whether lit's runes stand in rs from i.
func matchAt(rs []rune, i int, lit []rune) bool {
	if i+len(lit) > len(rs) {
		return false
	}
	for k, r := range lit {
		if rs[i+k] != r {
			return false
		}
	}
	return true
}

// matchNoWordBefore is (?<!\w) at i: no word rune just before i.
func matchNoWordBefore(rs []rune, i int) bool { return i == 0 || !matchWord(rs[i-1]) }

// matchNoWordAfter is (?!\w) at i: no word rune at i.
func matchNoWordAfter(rs []rune, i int) bool { return i >= len(rs) || !matchWord(rs[i]) }

// matchName is re.search of (?<!\w)P0.*P1.*...Pk(?!\w) in line, the parts as literals. A line holds
// no line break, so each .* takes any run. Only the last part's end meets a lookahead, so the first
// part at its earliest start and each middle part at its earliest place leave it the most room; the
// last part is then tried at every place, as the greedy .* backs off through every split. A lone
// part meets both lookarounds, so it is tried at every start.
func matchName(line []rune, parts []string) bool {
	rs := make([][]rune, len(parts))
	for i, p := range parts {
		rs[i] = []rune(p)
	}
	last := rs[len(rs)-1]
	if len(rs) == 1 {
		for i := 0; i <= len(line); i++ {
			if matchNoWordBefore(line, i) && matchAt(line, i, last) && matchNoWordAfter(line, i+len(last)) {
				return true
			}
		}
		return false
	}
	cur, ok := matchFirst(line, rs[0])
	if !ok {
		return false
	}
	for _, p := range rs[1 : len(rs)-1] {
		if cur, ok = matchNext(line, cur, p); !ok {
			return false
		}
	}
	for j := cur; j <= len(line); j++ {
		if matchAt(line, j, last) && matchNoWordAfter(line, j+len(last)) {
			return true
		}
	}
	return false
}

// matchFirst is the end of the earliest place p stands in line with no word rune before it.
func matchFirst(line, p []rune) (int, bool) {
	for i := 0; i <= len(line); i++ {
		if matchNoWordBefore(line, i) && matchAt(line, i, p) {
			return i + len(p), true
		}
	}
	return 0, false
}

// matchNext is the end of the earliest place p stands in line from cur.
func matchNext(line []rune, cur int, p []rune) (int, bool) {
	for j := cur; j <= len(line); j++ {
		if matchAt(line, j, p) {
			return j + len(p), true
		}
	}
	return 0, false
}

// matchFile is re.search of (?<![\w./-])(\./)?(path|base)(?![\w/-]|\.\w) in line, alts holding path
// and base: every start, with and without the ./, and either alternative.
func matchFile(line []rune, alts []string) bool {
	dot := []rune("./")
	for i := 0; i <= len(line); i++ {
		if i > 0 && matchPathRune(line[i-1]) {
			continue
		}
		for _, from := range []int{i, i + len(dot)} {
			if from > i && !matchAt(line, i, dot) {
				continue
			}
			for _, a := range alts {
				lit := []rune(a)
				if matchAt(line, from, lit) && matchFileEnd(line, from+len(lit)) {
					return true
				}
			}
		}
	}
	return false
}

// matchPathRune is [\w./-]: a rune that may stand inside a path.
func matchPathRune(r rune) bool { return matchWord(r) || r == '.' || r == '/' || r == '-' }

// matchFileEnd is (?![\w/-]|\.\w) at i.
func matchFileEnd(rs []rune, i int) bool {
	if i >= len(rs) {
		return true
	}
	if r := rs[i]; matchWord(r) || r == '/' || r == '-' {
		return false
	}
	return !(rs[i] == '.' && i+1 < len(rs) && matchWord(rs[i+1]))
}

// matchSplit is re.split(r"(?<!\\)\$(?:\{[^}]*\}|\([^)]*\)|\w+)", name): the runs between each
// dollar sign not after a backslash and the expansion after it, tried in that order. A dollar sign
// with none of the three after it stays in its run.
func matchSplit(rs []rune) []string {
	var parts []string
	start := 0
	for i := 0; i < len(rs); i++ {
		if rs[i] != '$' || (i > 0 && rs[i-1] == '\\') {
			continue
		}
		if end, ok := matchExpansion(rs, i+1); ok {
			parts = append(parts, string(rs[start:i]))
			start = end
			i = end - 1
		}
	}
	return append(parts, string(rs[start:]))
}

// matchExpansion is the end of {...}, (...) or a run of word runes at i, and whether one stands there.
func matchExpansion(rs []rune, i int) (int, bool) {
	if i >= len(rs) {
		return i, false
	}
	for _, pair := range [][2]rune{{'{', '}'}, {'(', ')'}} {
		if rs[i] != pair[0] {
			continue
		}
		for j := i + 1; j < len(rs); j++ {
			if rs[j] == pair[1] {
				return j + 1, true
			}
		}
		return i, false
	}
	j := i
	for j < len(rs) && matchWord(rs[j]) {
		j++
	}
	return j, j > i
}

// matchUnescape is re.sub(r"\\(\W)", r"\1", part): each backslash before a non-word rune dropped,
// left to right, so \\ leaves one backslash that escapes nothing after it.
func matchUnescape(rs []rune) string {
	var b strings.Builder
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' && i+1 < len(rs) && !matchWord(rs[i+1]) {
			i++
		}
		b.WriteRune(rs[i])
	}
	return b.String()
}
