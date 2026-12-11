// Package faillines is fail_lines' rules in Go: which tests a PR's diff adds, and whether a FAIL line
// of the PR body names each one. internal/findings runs it for swarm.sh findings (Unchecked).
//
// names.go reads the diff: Split cuts it into files, Kind says which kind of test file a path is,
// and Named lists the tests named on one side of a file's lines. Each keeps the semantics of the
// Python that fail_lines in bin/lib/reports.sh ran before the port, where \w and \s are Unicode, as
// in a Python str pattern, and not RE2's ASCII. The patterns with a lookbehind, a lookahead or a backreference have no RE2 form, so
// those matchers are written by hand.
package faillines

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The kinds of test file, in the order of the Python's tests list. KindNone is a path of no kind.
const (
	KindGo = iota
	KindPython
	KindShell
	KindJS
	KindNone = -1
)

// namesKindPaths are the Python's path patterns, by kind. Python's $ also matches before a last \n,
// which RE2's does not, so each ends in \n?$.
var namesKindPaths = [...]*regexp.Regexp{
	KindGo:     regexp.MustCompile(`_test\.go\n?$`),
	KindPython: regexp.MustCompile(`(^|/)(test_[^/]*|[^/]*_test)\.py\n?$`),
	KindShell:  regexp.MustCompile(`(^|/)tests/[^/]*_test\.sh\n?$`),
	KindJS:     regexp.MustCompile(`\.(test|spec)\.[cm]?[jt]sx?\n?$`),
}

// File is one file of a diff: its old and new paths, nil where the diff names none or /dev/null,
// and its hunk lines, from its first @@ line on.
type File struct {
	Old, New *string
	Lines    []string
}

// Test is a test named on a line of a diff: its file's kind, and its name as the line spells it.
type Test struct {
	Kind int
	Name string
}

// The diff's own markers.
const (
	namesFileStart = "diff --git "
	namesOldPath   = "--- "
	namesNewPath   = "+++ "
	namesHunk      = "@@"
	namesNoFile    = "/dev/null"
	namesShellExt  = ".sh"
)

// namesSidePrefixes are the a/ and b/ a diff puts before each path.
var namesSidePrefixes = []string{"a/", "b/"}

// Kind is the kind of test file path is, by the first pattern it matches, or KindNone. An empty
// path, as the Python's None is, has none.
func Kind(path string) int {
	if path == "" {
		return KindNone
	}
	for k, p := range namesKindPaths {
		if p.MatchString(path) {
			return k
		}
	}
	return KindNone
}

// namesSidePath is side_path: a path off a --- or +++ line, its trailing tabs cut and its a/ or b/
// cut, or nil for /dev/null.
func namesSidePath(p string) *string {
	p = strings.TrimRight(p, "\t")
	if p == namesNoFile {
		return nil
	}
	for _, pre := range namesSidePrefixes {
		if strings.HasPrefix(p, pre) {
			p = p[len(pre):]
			break
		}
	}
	return &p
}

// Split is split() over the diff's str.splitlines(): a File for each diff --git line. Before a
// file's first @@ line, a --- or +++ line sets its old or new path and every other line is dropped.
// Lines before the first file are dropped too.
func Split(diff string) []File {
	var out []File
	head := false
	for _, line := range namesSplitlines(diff) {
		switch {
		case strings.HasPrefix(line, namesFileStart):
			out = append(out, File{})
			head = true
		case out == nil:
		case head && strings.HasPrefix(line, namesOldPath):
			out[len(out)-1].Old = namesSidePath(line[len(namesOldPath):])
		case head && strings.HasPrefix(line, namesNewPath):
			out[len(out)-1].New = namesSidePath(line[len(namesNewPath):])
		default:
			head = head && !strings.HasPrefix(line, namesHunk)
			if !head {
				out[len(out)-1].Lines = append(out[len(out)-1].Lines, line)
			}
		}
	}
	return out
}

// Named is named(): each test named on a line of side ('+' or '-') of a file of path's kind, in
// line order. A context line names no test. In a .sh file a heredoc is a fixture: from a line,
// context or side, that opens one, every context and side line is skipped up to the one that is
// its end word alone. A hunk header ends a heredoc, so a hunk that opens inside one reads its lines
// as tests, as the Python does.
func Named(path string, lines []string, side byte) []Test {
	k := Kind(path)
	if k == KindNone {
		return nil
	}
	shell := strings.HasSuffix(path, namesShellExt)
	var out []Test
	end := ""
	for _, line := range lines {
		if strings.HasPrefix(line, namesHunk) {
			end = ""
			continue
		}
		if line == "" || line[0] != side && line[0] != ' ' {
			continue
		}
		text := line[1:]
		if end != "" {
			if strings.TrimFunc(text, namesSpace) == end {
				end = ""
			}
			continue
		}
		rs := []rune(text)
		if shell {
			end = namesHeredoc(rs)
		}
		if line[0] != side {
			continue
		}
		if name, ok := namesRules[k](rs); ok {
			out = append(out, Test{k, name})
		}
	}
	return out
}

// namesRules are the Python's name patterns, by kind, each matched at the line's start as re.match
// does: the name, and whether the line names one.
var namesRules = [...]func([]rune) (string, bool){
	KindGo:     namesGo,
	KindPython: namesPython,
	KindShell:  namesShell,
	KindJS:     namesJS,
}

// The literal words of the name patterns.
const (
	namesGoFunc   = "func "
	namesGoTest   = "Test"
	namesGoMain   = "Main"
	namesPyAsync  = "async"
	namesPyDef    = "def "
	namesPyTest   = "test"
	namesShCheck  = "check"
	namesJSIt     = "it("
	namesJSTest   = "test("
	namesJSQuotes = "\"'`"
)

// namesGo is `func (?P<n>Test(?!Main\b)\w*)`: TestMain runs the tests and is not one, but TestMainX is.
func namesGo(rs []rune) (string, bool) {
	at, ok := namesLiteral(rs, 0, namesGoFunc)
	if !ok {
		return "", false
	}
	i, ok := namesLiteral(rs, at, namesGoTest)
	if !ok {
		return "", false
	}
	if j, main := namesLiteral(rs, i, namesGoMain); main && namesBoundary(rs, j) {
		return "", false
	}
	return string(rs[at:namesWordEnd(rs, i)]), true
}

// namesPython is `\s*(async\s+)?def (?P<n>test\w*)`.
func namesPython(rs []rune) (string, bool) {
	i := namesSpaceEnd(rs, 0)
	if j, ok := namesLiteral(rs, i, namesPyAsync); ok {
		if k := namesSpaceEnd(rs, j); k > j {
			if _, ok := namesLiteral(rs, k, namesPyDef); ok {
				i = k
			}
		}
	}
	at, ok := namesLiteral(rs, i, namesPyDef)
	if !ok {
		return "", false
	}
	j, ok := namesLiteral(rs, at, namesPyTest)
	if !ok {
		return "", false
	}
	return string(rs[at:namesWordEnd(rs, j)]), true
}

// namesShell is `\s*check\s+"(?P<n>(\\.|[^"\\])*)"`: the name keeps its escapes.
func namesShell(rs []rune) (string, bool) {
	i, ok := namesLiteral(rs, namesSpaceEnd(rs, 0), namesShCheck)
	if !ok {
		return "", false
	}
	j := namesSpaceEnd(rs, i)
	if j == i {
		return "", false
	}
	return namesQuoted(rs, j, '"')
}

// namesJS is `.*?\b(it|test)\(\s*(?P<q>["'`])(?P<n>(\\.|(?!(?P=q))[^\\])*)(?P=q)`: the lazy prefix
// is tried at every place up to the first \n, which . does not cross, and the name ends at the
// first unescaped quote of the kind that opened it.
func namesJS(rs []rune) (string, bool) {
	for p := 0; p <= len(rs); p++ {
		if p > 0 && rs[p-1] == '\n' {
			break
		}
		if !namesBoundary(rs, p) {
			continue
		}
		i, ok := namesLiteral(rs, p, namesJSIt)
		if !ok {
			i, ok = namesLiteral(rs, p, namesJSTest)
		}
		if !ok {
			continue
		}
		i = namesSpaceEnd(rs, i)
		if i < len(rs) && strings.ContainsRune(namesJSQuotes, rs[i]) {
			if name, ok := namesQuoted(rs, i, rs[i]); ok {
				return name, true
			}
		}
	}
	return "", false
}

// namesQuoted is the text after the quote q at rs[i] up to the next q that no backslash escapes,
// and whether rs[i] is q and there is one. A backslash takes the next rune whatever it is, but not
// a \n, which . does not match, so a backslash before a \n or at the end matches nothing.
func namesQuoted(rs []rune, i int, q rune) (string, bool) {
	if i >= len(rs) || rs[i] != q {
		return "", false
	}
	for j := i + 1; j < len(rs); j++ {
		switch rs[j] {
		case '\\':
			if j+1 == len(rs) || rs[j+1] == '\n' {
				return "", false
			}
			j++
		case q:
			return string(rs[i+1 : j]), true
		}
	}
	return "", false
}

// namesHeredoc is the end word of the first heredoc rs opens, or "": the Python's
// `(?<!<)<<(?!<)-?\s*["']?([A-Za-z_]\w*)` searched over rs. Only a run of exactly two < opens one,
// so neither <<< nor 1<<3 does.
func namesHeredoc(rs []rune) string {
	for i := 0; i+1 < len(rs); i++ {
		if rs[i] != '<' || rs[i+1] != '<' || i > 0 && rs[i-1] == '<' || i+2 < len(rs) && rs[i+2] == '<' {
			continue
		}
		j := i + 2
		if j < len(rs) && rs[j] == '-' {
			j++
		}
		j = namesSpaceEnd(rs, j)
		if j < len(rs) && (rs[j] == '"' || rs[j] == '\'') {
			j++
		}
		if j < len(rs) && namesWordStart(rs[j]) {
			return string(rs[j:namesWordEnd(rs, j+1)])
		}
	}
	return ""
}

// namesWordStart is [A-Za-z_]: ASCII only, as the Python writes it.
func namesWordStart(r rune) bool {
	return r == '_' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}

// namesWord is Python's Unicode \w: a letter, a number or an underscore, where RE2's \w is ASCII.
func namesWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) }

// namesSpace is Python's Unicode \s, and what str.strip() cuts: Unicode's White_Space, as
// unicode.IsSpace has it, and U+001C to U+001F, which Python counts by their bidirectional class.
func namesSpace(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f }

// namesBoundary is Python's \b at i in rs: a word rune on one side and not the other, past an end
// not one.
func namesBoundary(rs []rune, i int) bool {
	return (i > 0 && namesWord(rs[i-1])) != (i < len(rs) && namesWord(rs[i]))
}

// namesLiteral is the end of lit at i in rs, and whether lit is there.
func namesLiteral(rs []rune, i int, lit string) (int, bool) {
	for _, r := range lit {
		if i >= len(rs) || rs[i] != r {
			return i, false
		}
		i++
	}
	return i, true
}

// namesWordEnd is the end of the run of \w runes from i.
func namesWordEnd(rs []rune, i int) int {
	for i < len(rs) && namesWord(rs[i]) {
		i++
	}
	return i
}

// namesSpaceEnd is the end of the run of \s runes from i.
func namesSpaceEnd(rs []rune, i int) int {
	for i < len(rs) && namesSpace(rs[i]) {
		i++
	}
	return i
}

// namesLineBreaks are the breaks Python's str.splitlines splits at; \r\n is one break.
const namesLineBreaks = "\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029"

// namesSplitlines is Python's str.splitlines(): s cut at each line break, with no empty line after
// a last break.
func namesSplitlines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if !strings.ContainsRune(namesLineBreaks, r) {
			i += w
			continue
		}
		lines = append(lines, s[start:i])
		i += w
		if r == '\r' && i < len(s) && s[i] == '\n' {
			i++
		}
		start = i
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
