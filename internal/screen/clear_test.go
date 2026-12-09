package screen

import "testing"

// clearFixtures is each screen in tests/fixtures/panes and the clause ClearWhy gives it, as bash's
// pane_clear printed it through panes.py before the port ("" for clear).
var clearFixtures = map[string]string{
	"api-error.txt":          "an API error stop",
	"dialog.txt":             "a prompt or dialog",
	"empty-box.txt":          "",
	"framed-dialog.txt":      "a prompt or dialog",
	"login.txt":              "a login stop",
	"lone-rule.txt":          "an API error stop",
	"long-menu.txt":          "a prompt or dialog",
	"manual.txt":             "manual mode",
	"mid-command-manual.txt": "a running command",
	"mid-command-todo.txt":   "a running command",
	"mid-command.txt":        "a running command",
	"model-error.txt":        "an API error stop",
	"prompt.txt":             "a prompt or dialog",
	"reply-after-menu.txt":   "no input box",
	"ruled-dialog.txt":       "a prompt or dialog",
	"typed-box.txt":          "text in the input box",
	"usage-dialog.txt":       "no input box",
}

// If ClearWhy reads one of the fixture screens differently from bash's pane_clear before the port,
// this goes red. Every fixture in tests/fixtures/panes must have a row, so a new screen is not missed.
func TestClearWhyFixtures(t *testing.T) {
	names := fixtureNames(t)
	if len(names) != len(clearFixtures) {
		t.Errorf("tests/fixtures/panes has %d screens, clearFixtures %d", len(names), len(clearFixtures))
	}
	for _, n := range names {
		want, ok := clearFixtures[n]
		if !ok {
			t.Errorf("%s: no row in clearFixtures", n)
			continue
		}
		if got := ClearWhy(fixture(t, n)); got != want {
			t.Errorf("%s: ClearWhy %q, want %q", n, got, want)
		}
	}
}

// If ClearWhy takes a suggestion or a second line in the box as empty, takes an empty pair of borders
// or a box with no prompt as a box, or stops reading Python's whitespace after the prompt as empty,
// this goes red.
func TestClearWhyBox(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"a clear box", "⏺ Done.\n────\n❯ \n────\n", ""},
		{"a prompt with no space after it", "⏺ Done.\n────\n>\n────\n", ""},
		{"a no-break and an ideographic space after the prompt", "⏺ Done.\n────\n❯\u00a0\u3000\n────\n", ""},
		{"a suggestion in the box", "⏺ Done.\n────\n> Try \"carry on\"\n────\n  ? for shortcuts\n", WhyTypedInBox},
		{"text on the box's second line", "⏺ Done.\n────\n❯ \n  more\n────\n", WhyTypedInBox},
		{"two borders with nothing between", "⏺ Done.\n────\n────\n", WhyNoBox},
		{"a box whose first line is no prompt", "⏺ Done.\n────\n  hello\n────\n", WhyNoBox},
		{"no borders at all (codex)", "› Ask codex\n", WhyNoBox},
		{"an empty screen", "", WhyNoBox},
		{"a running command over a clear box", "⏺ Bash(make)\n  esc to interrupt\n────\n❯ \n────\n", WhyRunning},
		{"a running command above the last reply", "  esc to interrupt\n⏺ Done.\n────\n❯ \n────\n", ""},
	}
	for _, c := range cases {
		if got := ClearWhy(c.text); got != c.want {
			t.Errorf("%s: ClearWhy %q, want %q", c.name, got, c.want)
		}
	}
}
