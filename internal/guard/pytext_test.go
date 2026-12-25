package guard

import (
	"regexp"
	"testing"
	"unicode"
	"unicode/utf8"
)

// pytextCase is one character as the Python read it: str.isspace, strip() of it on both sides of an x,
// each class matching the character whole, and \b before gh with the character before it and after gh
// with the character after it. The empty character stands for the text's start and end.
type pytextCase struct {
	Char     string `json:"char"`
	IsSpace  bool   `json:"isspace"`
	Strip    string `json:"strip"`
	Space    bool   `json:"space"`
	NotSpace bool   `json:"not_space"`
	Word     bool   `json:"word"`
	NotWord  bool   `json:"not_word"`
	Before   bool   `json:"before"`
	After    bool   `json:"after"`
}

// Each class, matched against a whole character, and each \b beside gh.
var (
	pytextSpace    = regexp.MustCompile(`^` + PySpaceClass + `$`)
	pytextNotSpace = regexp.MustCompile(`^` + PyNotSpaceClass + `$`)
	pytextWord     = regexp.MustCompile(`^` + PyWordClass + `$`)
	pytextNotWord  = regexp.MustCompile(`^` + PyNotWordClass + `$`)
	pytextBefore   = regexp.MustCompile(PyBoundaryBefore + `gh`)
	pytextAfter    = regexp.MustCompile(`gh` + PyBoundaryAfter)
)

// If PySpace or PyStrip misses U+001C, or a class reads \v, U+00A0, U+2028 or a non-ASCII letter as
// RE2's ASCII classes do, that character goes red.
func TestPyTextClasses(t *testing.T) {
	for _, c := range verdictLoad(t).Classes {
		if r, n := utf8.DecodeRuneInString(c.Char); n == len(c.Char) && n > 0 && PySpace(r) != c.IsSpace {
			t.Errorf("PySpace(%q) = %v, want the Python's %v", c.Char, PySpace(r), c.IsSpace)
		}
		if got := PyStrip(c.Char + "x" + c.Char); got != c.Strip {
			t.Errorf("PyStrip(%q) = %q, want the Python's %q", c.Char+"x"+c.Char, got, c.Strip)
		}
		for _, k := range []struct {
			name string
			re   *regexp.Regexp
			text string
			want bool
		}{
			{`\s`, pytextSpace, c.Char, c.Space},
			{`\S`, pytextNotSpace, c.Char, c.NotSpace},
			{`\w`, pytextWord, c.Char, c.Word},
			{`\W`, pytextNotWord, c.Char, c.NotWord},
			{`\bgh`, pytextBefore, c.Char + "gh", c.Before},
			{`gh\b`, pytextAfter, "gh" + c.Char, c.After},
		} {
			if got := k.re.MatchString(k.text); got != k.want {
				t.Errorf("%s over %q = %v, want the Python's %v", k.name, k.text, got, k.want)
			}
		}
	}
}

// If PySpaceSet and PySpace, the two spellings of str.isspace, part on any character, this names it.
func TestPyTextSpaceSetIsPySpace(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		if got := pytextSpace.MatchString(string(r)); got != PySpace(r) {
			t.Errorf("PySpaceClass over %U = %v, PySpace = %v", r, got, PySpace(r))
		}
	}
}
