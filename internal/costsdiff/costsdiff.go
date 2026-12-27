// Package costsdiff finds a change to a costs: line in a unified diff. bash's costs_diff
// (bin/lib/board.sh) runs it through the binary's _costs-diff entry; it reads a diff as the awk that
// function held did.
package costsdiff

import "strings"

// devNull is the side of a --- or +++ header that names no file: the old side of a new file and
// the new side of a deleted one.
const devNull = "/dev/null"

// blanks split a header into awk's fields: space and tab, as the default FS splits a line.
const blanks = " \t"

// spaces are awk's [[:space:]] over ASCII: space, tab, newline, VT, FF and CR.
const spaces = " \t\n\v\f\r"

// Path returns the path of the first file in diff whose added or removed lines include a costs:
// line, or a block-list line under one, and "" when no file does. It reads the diff line by line as
// costs_diff's awk did:
//
//   - a "diff " line clears the file and the key;
//   - a "--- " or "+++ " line sets the file to awk's $2, less a/ on --- and b/ on +++, unless that
//     side is /dev/null;
//   - an @@ line sets the key to the text after its second @@, past one optional space;
//   - any other line that starts with a space, + or - is read past that first byte: a blank or #
//     comment line is skipped, one that starts with a space or a dash carries the key on, and any
//     other sets the key to itself;
//   - a + or - line matches when its key, so carried or set, starts costs: in any case.
//
// The lines are split on "\n" whole, never by bufio.Scanner, whose 64 KB line cap would stop at a
// long line and miss a costs: line after it. As in the awk, a removed "-- " line reads as a ---
// header with an empty $2, so a match in that file gives "", and a removed "-- <x>" line sets the
// file to <x>.
func Path(diff string) string {
	var file, key string
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff "):
			file, key = "", ""
		case strings.HasPrefix(line, "--- "):
			file = side(line, file, "a/")
		case strings.HasPrefix(line, "+++ "):
			file = side(line, file, "b/")
		case strings.HasPrefix(line, "@@"):
			key = hunkKey(line)
		case line != "" && (line[0] == ' ' || line[0] == '+' || line[0] == '-'):
			text := line[1:]
			if skipped(text) {
				continue
			}
			if !carries(text) {
				key = text
			}
			if line[0] != ' ' && isCosts(key) {
				return file
			}
		}
	}
	return ""
}

// WithoutDeleted returns diff less the section that deletes the file path whole, for a check that passes
// over that one deletion. It returns diff as it is when the file is only edited, when path is another
// file's, and when a second section names path too, as where a symlink takes the file's place. A section
// runs from its "diff --git " line to the next "diff " line: no line of a hunk starts so, as each starts
// with a space, + or -.
func WithoutDeleted(diff, path string) string {
	whole := "\n" + diff
	head := "\ndiff --git a/" + path + " b/" + path + "\n"
	before, section, _ := strings.Cut(whole, head)
	section, after, more := strings.Cut(section, "\ndiff ")
	header, _, _ := strings.Cut(section, "\n@@")
	if strings.Count(whole, head) != 1 || !strings.HasPrefix(header, "deleted file mode ") || !strings.HasSuffix(header, "\n+++ "+devNull) {
		return diff
	}
	if more {
		before += "\ndiff " + after
	}
	return strings.TrimPrefix(before, "\n")
}

// side returns the file once a --- or +++ header has been read: awk's $2, the first run of
// non-blank text past the marker, less prefix, or file as it was when that is /dev/null.
func side(line, file, prefix string) string {
	name := strings.TrimLeft(line[len("--- "):], blanks)
	if end := strings.IndexAny(name, blanks); end >= 0 {
		name = name[:end]
	}
	if name == devNull {
		return file
	}
	return strings.TrimPrefix(name, prefix)
}

// hunkKey returns the key an @@ line names: the text after its second @@, past one optional space,
// where no @ comes between the two. It returns "" for an @@ line with no such second @@.
func hunkKey(line string) string {
	rest := line[len("@@"):]
	at := strings.IndexByte(rest, '@')
	if at < 0 || !strings.HasPrefix(rest[at:], "@@") {
		return ""
	}
	return strings.TrimPrefix(rest[at+len("@@"):], " ")
}

// skipped reports whether a line's text, past its first byte, is blank or a # comment once its
// leading spaces are gone.
func skipped(text string) bool {
	rest := strings.TrimLeft(text, spaces)
	return rest == "" || rest[0] == '#'
}

// carries reports whether a line's text, past its first byte, carries the key above it on: it
// starts with a space or a dash, as an indented line or a block-list item does.
func carries(text string) bool {
	return text[0] == '-' || strings.IndexByte(spaces, text[0]) >= 0
}

// isCosts reports whether key starts costs: once lower-cased. It folds ASCII letters only: awk's
// tolower turns no other letter into one of costs:, where Unicode folding would (ſ folds to s).
func isCosts(key string) bool {
	const costsKey = "costs:"
	if len(key) < len(costsKey) {
		return false
	}
	for i := range len(costsKey) {
		c := key[i]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != costsKey[i] {
			return false
		}
	}
	return true
}
