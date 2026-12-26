package merge

// asked.go is what merge makes of the user's own words, which --asked-file names a file of: the words
// cleaned, and the field that carries them on each of the run's merge lines in events.tsv.

import (
	"net/url"
	"strings"
)

// AskedStdin is the --asked-file path that reads the words from stdin.
const AskedStdin = "-"

// askedField starts the field, and askedSep is internal/events' Sep, which this package may not import.
const (
	askedField = "asked="
	askedSep   = " ~~ "
)

// askedBreaks makes each byte events.tsv makes a space in every column one.
var askedBreaks = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

// AskedWords is text, what file holds, cleaned as internal/events cleans an outcome (tab, LF and CR to
// spaces, then each askedSep to a space, until none is left, a trailing one too) and trimmed. why is the
// refusal of words that clean down to nothing, "" for none.
func AskedWords(file, text string) (words, why string) {
	words = askedBreaks.Replace(text)
	cut := strings.TrimSuffix(askedSep, " ")
	for strings.Contains(words, askedSep) || strings.HasSuffix(words, cut) {
		words = strings.TrimSuffix(strings.ReplaceAll(words, askedSep, " "), cut)
	}
	if words = strings.TrimSpace(words); words == "" {
		return "", routeAsked + ": " + askedName(file) + " holds no words once tabs, newlines and the field separator are taken out"
	}
	return words, ""
}

// AskedUnread is the refusal of an --asked-file that cannot be read.
func AskedUnread(file, why string) string {
	return routeAsked + ": cannot read " + askedName(file) + ": " + why
}

// askedName is file as a refusal names it.
func askedName(file string) string {
	if file == AskedStdin {
		return "stdin"
	}
	return file
}

// AskedField is the merge line's field for words, which AskedWords cleaned: query-escaped, so the value
// has no whitespace and no control character, and no reader of the outcome sees the words.
func AskedField(words string) string {
	return askedField + url.QueryEscape(words)
}
