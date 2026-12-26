package merge

import (
	"net/url"
	"strings"
	"testing"
)

const askedTestFile = "words.txt"

// If a tab, LF, CR or separator is left in, or the words are not trimmed, a row goes red.
func TestAskedWordsCleans(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"plain", "merge it", "merge it"},
		{"breaks", "merge\tit\nnow\rplease", "merge it now please"},
		{"a separator", "merge ~~ it", "merge it"},
		{"a separator made of breaks", "merge\n~~\tit", "merge it"},
		{"separators that share a space", "merge ~~ ~~ ~~ it", "merge it"},
		{"a separator at each end", " ~~ merge it ~~\n", "merge it"},
		{"the tildes alone are kept", "a~~b", "a~~b"},
		{"blanks at each end", "  merge it \n", "merge it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if words, why := AskedWords(askedTestFile, tc.text); words != tc.want || why != "" {
				t.Errorf("AskedWords(%q) = %q, %q; want %q and no refusal", tc.text, words, why, tc.want)
			}
		})
	}
}

// If the blank check runs before the cleaning, the separator rows merge a PR on no words: red.
func TestAskedWordsRefusesNone(t *testing.T) {
	for _, text := range []string{"", " \t\r\n", " ~~ ", " ~~ \n ~~ \n", "\n~~\n"} {
		words, why := AskedWords(askedTestFile, text)
		if want := "--asked-file: words.txt holds no words once tabs, newlines and the field separator are taken out"; words != "" || why != want {
			t.Errorf("AskedWords(%q) = %q, %q; want the refusal %q", text, words, why, want)
		}
	}
	if _, why := AskedWords(AskedStdin, ""); !strings.HasPrefix(why, "--asked-file: stdin holds no words") {
		t.Errorf("no words on stdin: %q, want it to name stdin", why)
	}
}

// If the value keeps a byte a shell or events.tsv reads, or does not decode to the words, red.
func TestAskedFieldEscapes(t *testing.T) {
	words := "a `b` $(touch x) \"c\" 'd' \x00 \x1b[31m é \xff + % & = ~~x"
	value, ok := strings.CutPrefix(AskedField(words), "asked=")
	if !ok {
		t.Fatalf("AskedField = %q, want asked= first", AskedField(words))
	}
	for _, b := range []byte(value) {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.~+%", rune(b)) {
			t.Errorf("the value %q holds the byte %q", value, b)
		}
	}
	if got, err := url.QueryUnescape(value); err != nil || got != words {
		t.Errorf("the value decodes to %q (%v), want %q", got, err, words)
	}
}
