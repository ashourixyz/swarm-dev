package guard

import (
	"strings"
	"unicode"
)

// This file is the package's one copy of the text rules the hook's Python (hooks/merge-guard.sh) reads by,
// where Go and RE2 spell them otherwise: str.isspace, str.strip(), and the \s, \S, \w, \W classes and \b of
// a Python str pattern, which are Unicode's where RE2's are ASCII's. Each class follows Go's Unicode tables,
// so a character newer than the Python's own tables can read apart.

// PySpace is str.isspace for one character: Go's unicode.IsSpace, plus U+001C to U+001F, which Python
// counts as space (bidi class B or S) and Go does not.
func PySpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// PyStrip is str.strip() with no argument: s with PySpace's characters cut from both ends.
func PyStrip(s string) string {
	return strings.TrimFunc(s, PySpace)
}

// PySpaceSet is Python's \s as the inside of an RE2 bracket class, for a class that adds to it or
// negates it, as RAW's [^/\s] does: PySpace's characters, \p{Z} being the non-ASCII ones but U+0085.
// RE2's own \s lacks \v, U+001C to U+001F and everything past ASCII.
const PySpaceSet = `\t\n\v\f\r \x{1c}-\x{1f}\x{85}\p{Z}`

// PyWordSet is Python's \w as the inside of an RE2 bracket class: str.isalnum's characters, which are
// Unicode's letters and numbers, and _. RE2's own \w is ASCII's.
const PyWordSet = `\p{L}\p{N}_`

// Python's \s, \S, \w and \W as RE2 classes.
const (
	PySpaceClass    = `[` + PySpaceSet + `]`
	PyNotSpaceClass = `[^` + PySpaceSet + `]`
	PyWordClass     = `[` + PyWordSet + `]`
	PyNotWordClass  = `[^` + PyWordSet + `]`
)

// Python's \b, for RE2, which has no look-around and whose \b is ASCII's: PyBoundaryBefore stands for a
// \b before a word character (\bgh), PyBoundaryAfter for one after a word character (merge\b), each in
// a pattern without the m flag. Each takes the \W character it stands beside, so they serve a search
// for whether a pattern matches, never for the span of its match.
const (
	PyBoundaryBefore = `(?:^|` + PyNotWordClass + `)`
	PyBoundaryAfter  = `(?:` + PyNotWordClass + `|$)`
)
