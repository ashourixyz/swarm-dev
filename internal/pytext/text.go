package pytext

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Text is a file's bytes as open(path, errors=...) reads them in text mode: decoded by decode
// (DecodeIgnore for errors="ignore", DecodeReplace for errors="replace"), then with \r\n and each
// lone \r read as \n. Python decodes before it translates, so a \r and a \n with a dropped byte
// between them under "ignore" are one newline.
func Text(b []byte, decode func([]byte) string) string { return newlines(decode(b)) }

// Strict is a program's output as subprocess's text=True gives it: decoded as strict UTF-8, then
// with the newlines Text reads. On bytes that are not UTF-8 it fails with Python's
// UnicodeDecodeError text, which names the first bad sequence by its byte offsets.
func Strict(b []byte) (string, error) {
	if utf8.Valid(b) {
		return newlines(string(b)), nil
	}
	at := 0
	for {
		n, ok := next(b[at:])
		if !ok {
			return "", strictError(b, at, n)
		}
		at += n
	}
}

// strictError is Python's text for the bad sequence of n bytes at at in b.
func strictError(b []byte, at, n int) error {
	reason := "invalid continuation byte"
	if _, ok := leadOf(b[at]); !ok {
		reason = "invalid start byte"
	} else if at+n == len(b) {
		reason = "unexpected end of data"
	}
	if n == 1 {
		return fmt.Errorf("'utf-8' codec can't decode byte 0x%02x in position %d: %s", b[at], at, reason)
	}
	return fmt.Errorf("'utf-8' codec can't decode bytes in position %d-%d: %s", at, at+n-1, reason)
}

// Lines is text split as `for line in f` splits it: each line keeps its \n, and the last has none
// when the text does not end in one. A section that drops a torn last line keeps only the lines
// that end in \n.
func Lines(text string) []string {
	var lines []string
	for text != "" {
		i := strings.IndexByte(text, '\n')
		if i < 0 {
			return append(lines, text)
		}
		lines = append(lines, text[:i+1])
		text = text[i+1:]
	}
	return lines
}

// newlines is text mode's newline translation: \r\n, then each \r left, read as \n.
func newlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
