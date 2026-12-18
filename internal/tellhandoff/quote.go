package tellhandoff

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// quoteSpecial are the characters bash's printf %q puts a backslash before, wherever they are.
const quoteSpecial = " \t\n'\"\\|&;()<>!{}*[?]^$`,"

// quoteEscapes are the bytes bash's $'...' quoting writes as a named escape.
var quoteEscapes = map[byte]string{
	0x1b: `\E`, '\a': `\a`, '\v': `\v`, '\b': `\b`, '\f': `\f`, '\n': `\n`, '\r': `\r`, '\t': `\t`,
	'\\': `\\`, '\'': `\'`,
}

// quote is bash's printf %q of s in a UTF-8 locale, the locale swarm.sh runs under: a pair of single
// quotes for an empty s; the $'...' form (quoteANSIC) when s is not UTF-8 or holds a character that
// is not printable; else s with a backslash before each quoteSpecial character, a # at its start, and
// a ~ at its start or after a : or =, as bash 5 writes it. A letter past ASCII, such as é, is left as
// it is. bash 3.2 puts no backslash before a ~ after a : or =; either way the word reads back as s.
func quote(s string) string {
	if s == "" {
		return "''"
	}
	if !utf8.ValidString(s) || strings.IndexFunc(s, quoteUnprintable) >= 0 {
		return quoteANSIC(s)
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if strings.IndexByte(quoteSpecial, c) >= 0 || c == '#' && i == 0 ||
			c == '~' && (i == 0 || s[i-1] == ':' || s[i-1] == '=') {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// quoteANSIC is bash's ansic_quote of s: $'...' with each quoteEscapes byte named, each printable
// character as it is, and each other byte (not UTF-8, or part of a character that is not printable)
// as a backslash and three octal digits.
func quoteANSIC(s string) string {
	var b strings.Builder
	b.WriteString("$'")
	for i := 0; i < len(s); {
		if e, ok := quoteEscapes[s[i]]; ok {
			b.WriteString(e)
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 || quoteUnprintable(r) {
			_, _ = fmt.Fprintf(&b, `\%03o`, s[i])
			i++
			continue
		}
		b.WriteString(s[i : i+n])
		i += n
	}
	b.WriteString("'")
	return b.String()
}

// quoteUnprintable is not iswprint(r): no letter, mark, number, punctuation, symbol or space.
// ponytail: Go's Unicode tables, which can differ from the libc's for a few format characters.
func quoteUnprintable(r rune) bool {
	return !unicode.IsGraphic(r)
}
