package ghcache

import (
	"strings"
	"unicode/utf8"
)

// nonFixPrefix starts the name of every answer of the patch gate's within a repo's folder.
const nonFixPrefix = "non-fix/rule"

// nonFixSep joins the name's parts: the rule, the board, and the two commits.
const nonFixSep = "-"

// hexDigits are the upper-case digits of a %XX, as Python's "%02X" writes them.
const hexDigits = "0123456789ABCDEF"

// NonFix names one cached answer of the patch gate (internal/release's NonFixChange): the rule's
// version (internal/release's NonFixRule), the repo as owner/name, the board's path from the repo
// root (board_rel's, with its trailing /, empty for a board at the root), and the two commits it was
// asked about.
type NonFix struct {
	Rule, Repo, Board, From, To string
}

// Key is n's record: <repo's folder>/non-fix/rule<rule>-<board>-<from>-<to>, where <board> is the
// board's bytes with each byte but a-z, 0-9, ., _ and - written as %XX. So the board stays one file
// name, and two boards that differ only in case stay two files on a disk that ignores case. These are
// the bytes bash passes; a Python under a UTF-8 locale encoded the same bytes.
func (n NonFix) Key() Key {
	return Key{Repo: n.Repo, Name: nonFixPrefix + n.Rule + nonFixSep + encodeBoard(n.Board) +
		nonFixSep + n.From + nonFixSep + n.To}
}

// encodeBoard writes each byte of board but a-z, 0-9, ., _ and - as %XX.
func encodeBoard(board string) string {
	var b strings.Builder
	for i := 0; i < len(board); i++ {
		c := board[i]
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hexDigits[c>>4])
		b.WriteByte(hexDigits[c&0xf])
	}
	return b.String()
}

// A byte that is no part of a UTF-8 character reads, as Python's surrogateescape reads it, as the
// lone surrogate U+DC00 plus the byte, so U+DC80 to U+DCFF; pyjson holds it as its three-byte form.
const (
	escapeBase = 0xdc00
	escapeLow  = 0xdc80
	escapeHigh = 0xdcff
)

// The three-byte form of a lone surrogate U+D800 to U+DFFF: 0xED, then 0xA0 to 0xBF, then a
// continuation byte, each continuation byte holding six bits.
const (
	surrogateLead    = 0xed
	surrogateMidLow  = 0xa0
	continuationLow  = 0x80
	continuationHigh = 0xbf
	continuationBits = 6
	continuationMask = 0x3f
	surrogateLen     = 3
	surrogatePlane   = 0xd000
)

// GetNonFix returns n's cached answer and true, as the base Python's get printed it under the C
// locale, whose streams use surrogateescape: each lone surrogate U+DC80 to U+DCFF prints as its byte.
// It returns false when there is no cache, the run is fresh, there is no record or it does not read,
// the record is not a string, or the string holds any other lone surrogate, which surrogateescape
// cannot print. Under a UTF-8 locale the Python printed no lone surrogate at all; it never wrote one
// either, so the binary never reads such an entry differently from a Python that answered.
func (c Cache) GetNonFix(n NonFix) (string, bool) {
	s, ok := c.Get(n.Key()).(string)
	if !ok {
		return "", false
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if r, size := utf8.DecodeRuneInString(s[i:]); r != utf8.RuneError || size > 1 {
			b.WriteString(s[i : i+size])
			i += size
			continue
		}
		u, ok := surrogateAt(s[i:])
		if !ok || u < escapeLow || u > escapeHigh {
			return "", false
		}
		b.WriteByte(byte(u - escapeBase))
		i += surrogateLen
	}
	return b.String(), true
}

// surrogateAt decodes the lone surrogate whose three-byte form starts s.
func surrogateAt(s string) (rune, bool) {
	if len(s) < surrogateLen || s[0] != surrogateLead || s[1] < surrogateMidLow || s[1] > continuationHigh ||
		s[2] < continuationLow || s[2] > continuationHigh {
		return 0, false
	}
	return surrogatePlane | rune(s[1]&continuationMask)<<continuationBits | rune(s[2]&continuationMask), true
}

// PutNonFix writes input as n's answer, read as the base Python read stdin under the C locale: each
// byte that is no part of a UTF-8 character becomes the lone surrogate U+DC00 plus the byte. Then its
// last character goes, as bash hands the answer over with <<<, which adds a newline. Like Put it is
// best effort. Under a UTF-8 locale the Python wrote nothing for such input; an old session that
// reads the entry then misses it, as its own put failed.
func (c Cache) PutNonFix(n NonFix, input []byte) {
	var b strings.Builder
	last := 0 // where the last character starts in b
	for i := 0; i < len(input); {
		last = b.Len()
		r, size := utf8.DecodeRune(input[i:])
		if r == utf8.RuneError && size == 1 {
			u := escapeBase + rune(input[i])
			b.WriteByte(surrogateLead)
			b.WriteByte(byte(continuationLow | u>>continuationBits&continuationMask))
			b.WriteByte(byte(continuationLow | u&continuationMask))
		} else {
			b.Write(input[i : i+size])
		}
		i += size
	}
	c.Put(n.Key(), b.String()[:last])
}
