package screen

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fixturesDir is tests/fixtures/panes, the pane screens written by hand from Claude Code's prompt
// text, with only the lines the readers need, relative to this package's directory.
const fixturesDir = "../../tests/fixtures/panes"

// kindCase is one fixture, the kind StuckKind gives it ("" for none), and why.
type kindCase struct {
	file, kind, why string
}

// kindCases is every fixture in tests/fixtures/panes and its kind, as tests/pane_prompt_test.sh had
// them. If someone changes how StuckKind reads a screen, the fixture that screen stands for goes red.
var kindCases = []kindCase{
	{"prompt.txt", KindPrompt, "a permission prompt (Do you want to proceed?), under an older esc to interrupt"},
	{"dialog.txt", KindPrompt, "the Teach auto mode dialog"},
	{"framed-dialog.txt", KindPrompt, "a framed dialog (╭─ … ╰─)"},
	{"ruled-dialog.txt", KindPrompt, "a permission prompt between two rules, over a manual mode footer"},
	{"long-menu.txt", KindPrompt, "a menu of 9 options with a description under each"},
	{"login.txt", KindLogin, "a turn ended on Login expired · Please run /login"},
	{"api-error.txt", KindAPIError, "a turn ended on an API Error: line, under an older esc to interrupt"},
	{"lone-rule.txt", KindAPIError, "an API Error: line over a lone rule, as pane_stop reads it"},
	{"model-error.txt", KindAPIError, "an API Error (<model>): line, the model error #899 stopped on"},
	{"manual.txt", KindManual, "an empty input box over a manual mode footer"},
	{"mid-command.txt", "", "a pane mid-command whose command prints a menu"},
	{"mid-command-manual.txt", "", "a pane mid-command, in manual mode"},
	{"mid-command-todo.txt", "", "a pane mid-command with a todo list under its spinner, in manual mode"},
	{"reply-after-menu.txt", "", "a menu a command printed, under a later reply"},
	{"empty-box.txt", "", "an empty input box under a prompt, sent after an API error, quoting a menu"},
	{"typed-box.txt", "", "a reply mentioning Please run /login and quoting a menu, with ❯ 1. Yes typed in the box"},
	{"usage-dialog.txt", "", "the usage-limit dialog, which wait answers"},
}

// shown is a kind as a person reads it: "" is none.
func shown(kind string) string {
	if kind == "" {
		return "none"
	}
	return kind
}

// fixture is the text of one file in tests/fixtures/panes.
func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixturesDir, name))
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return string(b)
}

// fixtureNames is every file in tests/fixtures/panes, sorted.
func fixtureNames(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(fixturesDir)
	if err != nil {
		t.Fatalf("tests/fixtures/panes: %v", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestStuckKindFixtures(t *testing.T) {
	for _, c := range kindCases {
		if got := StuckKind(fixture(t, c.file)); got != c.kind {
			t.Errorf("%s (%s): StuckKind gives %s, want %s", c.file, c.why, shown(got), shown(c.kind))
		}
	}
}

// If someone adds a screen to tests/fixtures/panes and no kind for it here, this goes red.
func TestEveryFixtureHasAKind(t *testing.T) {
	var listed []string
	for _, c := range kindCases {
		listed = append(listed, c.file)
	}
	slices.Sort(listed)
	if got := fixtureNames(t); !slices.Equal(got, listed) {
		t.Errorf("tests/fixtures/panes holds %q, the kind table names %q", got, listed)
	}
}

// The usage-limit screens beside tests/fixtures/panes/usage-dialog.txt, as tests/epic_wait_session_test.sh
// draws them.
const (
	// usageLive is Claude Code's live dialog, with no input box under it.
	usageLive = "⏺ Working on it.\n\nYou've hit your usage limit · resets 3pm\n\n" +
		"❯ 1. Stop and wait for limit to reset\n  2. Wait here, then continue automatically\n"
	// usageQuoted is the dialog quoted in a prompt submitted under it, the input box below.
	usageQuoted = "⏺ Working on it.\n> The dialog said:\n  1. Stop and wait for limit to reset\n" +
		"  2. Wait here, then continue automatically\n\n────────\n> \n────────\n"
	// usageWaiting is the line Claude Code shows while it waits out the limit by itself.
	usageWaiting = "⏺ Working on it.\n\n⚠ Usage limit reached · limit resets 3pm\n  Continuing shortly\n"
)

// usageScreens are the usage-limit screens the tests read, by name.
var usageScreens = []struct{ name, text string }{
	{"usage-live", usageLive},
	{"usage-quoted", usageQuoted},
	{"usage-waiting", usageWaiting},
}

// If someone drops the rule that a prompt line under the dialog makes it a quote, or misreads the
// option's number or the waiting line, a case here goes red.
func TestUsageLimit(t *testing.T) {
	cases := []struct {
		name, text, kind, option string
	}{
		{"the live dialog", usageLive, UsageDialog, "2"},
		{"the fixture's dialog under a rule", fixture(t, "usage-dialog.txt"), UsageDialog, "2"},
		{"the dialog quoted in a prompt, an input box under it", usageQuoted, "", ""},
		{"the waiting line", usageWaiting, UsageWaiting, ""},
		{"the dialog above a later reply", usageLive + "⏺ Carried on.\n", "", ""},
		{"a selected option under the dialog, no prompt", usageLive + "❯ 3. Something else\n", UsageDialog, "2"},
		{"an empty screen", "", "", ""},
	}
	for _, c := range cases {
		kind, option := UsageLimit(c.text)
		if kind != c.kind || option != c.option {
			t.Errorf("%s: UsageLimit gives (%q, %q), want (%q, %q)", c.name, kind, option, c.kind, c.option)
		}
	}
}

// The input box and a brief left in it. If someone reads a paste above the box as unsent, or a
// dialog's rules as the box, a case here goes red.
const (
	boxed     = "⏺ Ready.\n────────\n❯ [Pasted text #1 +40 lines]\n────────\n  ⏵⏵ auto mode on\n"
	submitted = "> [Pasted text #1 +40 lines]\n⏺ Reading the brief.\n────────\n❯ \n────────\n"
)

func TestInputBoxAndUnsentBrief(t *testing.T) {
	cases := []struct {
		name, text string
		box        []string
		ok, unsent bool
	}{
		{"a paste in the box", boxed, []string{"❯ [Pasted text #1 +40 lines]"}, true, true},
		{"a paste submitted above the box", submitted, []string{"❯ "}, true, false},
		{"a reply inside the box's rules", "────────\n⏺ Hi.\n────────\n", nil, false, false},
		{"one rule only", "⏺ Hi.\n────────\n❯ [Pasted text #2]\n", nil, false, false},
	}
	for _, c := range cases {
		box, ok := InputBox(c.text)
		if ok != c.ok || !slices.Equal(box, c.box) {
			t.Errorf("%s: InputBox gives (%q, %v), want (%q, %v)", c.name, box, ok, c.box, c.ok)
		}
		if got := UnsentBrief(c.text); got != c.unsent {
			t.Errorf("%s: UnsentBrief gives %v, want %v", c.name, got, c.unsent)
		}
	}
}

// If someone splits lines or reads whitespace as Go does, not as Python does, a case here goes red:
// a \r\n screen, a no-break space after ❯ and an ideographic space before it.
func TestPythonText(t *testing.T) {
	crlf := strings.ReplaceAll(fixture(t, "prompt.txt"), "\n", "\r\n")
	if got := StuckKind(crlf); got != KindPrompt {
		t.Errorf("prompt.txt with \\r\\n line ends: StuckKind gives %s, want prompt", shown(got))
	}
	if got := StuckKind("⏺ Ask.\n ❯\u00a01. Yes\n"); got != KindPrompt {
		t.Errorf("a no-break space after ❯: StuckKind gives %s, want prompt", shown(got))
	}
	if got := StuckKind("⏺ Ask.\n\u3000❯ 1. Yes\n"); got != KindPrompt {
		t.Errorf("an ideographic space before ❯: StuckKind gives %s, want prompt", shown(got))
	}
	if got := lines("a\r\nb\x1cc\u2028d\n\ne\n"); !slices.Equal(got, []string{"a", "b", "c", "d", "", "e"}) {
		t.Errorf("lines gives %q", got)
	}
}
