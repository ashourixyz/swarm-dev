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

// Each lifted line names what it went past and says lifted, never merged, as a refusal may still follow it.
func TestAskedLiftLines(t *testing.T) {
	for want, got := range map[string]string{
		"asked: s costs money, lifted on the user's words":                          AskedMoneyLine("s"),
		"asked: s changes hooks/x.sh, a protected path, lifted on the user's words": AskedProtectedLine("s", "hooks/x.sh"),
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// If the match minds the case of letters, a rename's old path is not read, or a path that only ends in the
// manifest's name is taken for it, a row goes red. So does a failed read let through, even one with no why.
func TestAskedPluginWhy(t *testing.T) {
	const (
		changes = "--asked-file: " + runURL + " changes .claude-plugin/plugin.json; a version bump merges with swarm.sh merge --release"
		unread  = "--asked-file: cannot tell whether " + runURL + " changes .claude-plugin/plugin.json (its files at abcdef0 could not be read: "
		tail    = "); a version bump merges with swarm.sh merge --release"
	)
	for _, tc := range []struct {
		name, files string
		ok          bool
		want        string
	}{
		{"changed", "M .claude-plugin/plugin.json", true, changes},
		{"another case of letters", "M .CLAUDE-PLUGIN/Plugin.json", true, changes},
		{"renamed away", "renamed docs/old.json\nrenamed .claude-plugin/plugin.json", true, changes},
		{"among others", "modified a.go\nmodified .claude-plugin/plugin.json\nadded b.go", true, changes},
		{"no status", " .claude-plugin/plugin.json", true, changes},
		{"not in the list", "modified a.go\nadded .claude-plugin/marketplace.json", true, ""},
		{"in another folder", "M docs/.claude-plugin/plugin.json", true, ""},
		{"a failed read", "gh: HTTP 502", false, unread + "gh: HTTP 502" + tail},
		{"a failed read with an empty list", "", false, unread + tail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := AskedPluginWhy(runURL, runHeadA, tc.files, tc.ok); got != tc.want {
				t.Errorf("AskedPluginWhy(%q, %v) = %q, want %q", tc.files, tc.ok, got, tc.want)
			}
		})
	}
}
