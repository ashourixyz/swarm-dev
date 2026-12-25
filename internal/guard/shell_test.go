package guard

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode"
)

// shellCorpus is testdata/shell.json: each case's want as the hook's Shell(code).parse() gave it,
// under the python3 the file names, and that python3's digit tables as [first, last] rune ranges:
// those str.isdecimal takes, and those str.isdigit takes beside them.
type shellCorpus struct {
	Python string
	Digits struct {
		Unicode   string
		Decimal   [][2]rune
		DigitOnly [][2]rune `json:"digit_only"`
	}
	Cases []shellCase
}

// shellCase is one recorded call: its want, or the class the Python raised.
type shellCase struct {
	Name, Code, Unicode, Error string
	Want                       []ShellCommand
}

func shellLoad(t *testing.T) shellCorpus {
	t.Helper()
	data, err := os.ReadFile("testdata/shell.json")
	if err != nil {
		t.Fatal(err)
	}
	var c shellCorpus
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Cases) == 0 || len(c.Digits.Decimal) == 0 || len(c.Digits.DigitOnly) == 0 {
		t.Fatal("testdata/shell.json holds no cases or no digit ranges")
	}
	return c
}

// shellCanon numbers each pipe by its first command and gives empty lists for nil ones, so two
// readings compare by the partition their pipes make, as the Python's global counter allows.
func shellCanon(cmds []ShellCommand) []ShellCommand {
	seen := map[int]int{}
	out := make([]ShellCommand, len(cmds))
	for k, c := range cmds {
		if _, ok := seen[c.Pipe]; !ok {
			seen[c.Pipe] = len(seen)
		}
		c.Pipe = seen[c.Pipe]
		if c.Words == nil {
			c.Words = []string{}
		}
		if c.Bodies == nil {
			c.Bodies = []string{}
		}
		out[k] = c
	}
	return out
}

func TestShellParse(t *testing.T) {
	for _, c := range shellLoad(t).Cases {
		t.Run(c.Name, func(t *testing.T) {
			got, err := Parse(c.Code)
			if c.Error != "" {
				var py interface{ PyClass() string }
				if !errors.As(err, &py) || py.PyClass() != c.Error || got != nil {
					t.Fatalf("Parse(%q) = %d commands, %v; want no commands and an error of class %s", c.Code, len(got), err, c.Error)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q): %v", c.Code, err)
			}
			if g, w := shellCanon(got), shellCanon(c.Want); !reflect.DeepEqual(g, w) {
				t.Errorf("Parse(%q):\n got %+v\nwant %+v", c.Code, g, w)
			}
		})
	}
}

// TestShellParseEveryPrefix runs Parse on every byte prefix of every case: none may panic, as a Go
// panic exits 2, which the hook reads as a refusal.
func TestShellParseEveryPrefix(t *testing.T) {
	for _, c := range shellLoad(t).Cases {
		for n := 0; n <= len(c.Code); n++ {
			shellNoPanic(t, c.Code[:n])
		}
	}
}

func shellNoPanic(t *testing.T, code string) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Parse(%q) panicked: %v", code, r)
		}
	}()
	_, _ = Parse(code)
}

// TestShellTooDeep: maxShellDepth substitutions nested parse, one more gives ErrTooDeep
// (RecursionError) and no commands, through a heredoc's $( ) and a backtick too; side by side, any
// number parse. The corpus's 1000 levels pin the limit below the Python's.
func TestShellTooDeep(t *testing.T) {
	shapes := map[string]func(n int) string{
		"$( )":    func(n int) string { return "echo " + strings.Repeat("$(", n) + "x" + strings.Repeat(")", n) },
		"heredoc": func(n int) string { return strings.Repeat("cat <<E\n$(", n) },
		"backtick": func(n int) string {
			return "echo `" + strings.Repeat("$(", n-1) + "x" + strings.Repeat(")", n-1) + "`"
		},
	}
	for name, nest := range shapes {
		if _, err := Parse(nest(maxShellDepth)); err != nil {
			t.Errorf("%s: %d levels: %v, want a parse", name, maxShellDepth, err)
		}
		cmds, err := Parse(nest(maxShellDepth + 1))
		if !errors.Is(err, ErrTooDeep) || cmds != nil {
			t.Errorf("%s: %d levels = %d commands, %v; want ErrTooDeep alone", name, maxShellDepth+1, len(cmds), err)
		}
	}
	if _, err := Parse("echo" + strings.Repeat(" $(x)", maxShellDepth+1)); err != nil {
		t.Errorf("%d substitutions side by side: %v, want a parse: only nesting counts", maxShellDepth+1, err)
	}
	var py interface{ PyClass() string }
	if !errors.As(ErrTooDeep, &py) || py.PyClass() != "RecursionError" {
		t.Errorf("ErrTooDeep's class: want RecursionError")
	}
}

// TestShellDigits: shellDecimals and shellDigits hold exactly the runes the recording's python3 says
// str.isdecimal takes, and str.isdigit takes beside them.
func TestShellDigits(t *testing.T) {
	d := shellLoad(t).Digits
	for name, c := range map[string]struct {
		table  *unicode.RangeTable
		ranges [][2]rune
	}{"shellDecimals": {shellDecimals, d.Decimal}, "shellDigits": {shellDigits, d.DigitOnly}} {
		want := map[rune]bool{}
		for _, r := range c.ranges {
			for x := r[0]; x <= r[1]; x++ {
				want[x] = true
			}
		}
		for r := rune(0); r <= unicode.MaxRune; r++ {
			if got := unicode.Is(c.table, r); got != want[r] {
				t.Errorf("U+%04X: in %s %v, in Unicode %s's %v", r, name, got, d.Unicode, want[r])
			}
		}
	}
}
