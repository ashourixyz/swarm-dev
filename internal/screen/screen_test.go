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

// readerCase is what each reader gives for one screen, as panes.py's readers gave it: UsageLimit's
// kind and option, boxBorders' pair (-1, -1 for none), InputBox's lines (nil for no box),
// UnsentBrief, how many of the screen's first lines turnLines keeps, and StuckKind.
type readerCase struct {
	name, usage, option string
	top, bottom         int
	box                 []string
	unsent              bool
	turn                int
	kind                string
}

// readerCases is every screen TestReadersOverEveryScreen reads, by name: each fixture in
// tests/fixtures/panes, then the screens of screenText.
var readerCases = []readerCase{
	{"api-error.txt", "", "", 4, 6, []string{"❯ "}, false, 4, KindAPIError},
	{"dialog.txt", "", "", -1, -1, nil, false, 2, KindPrompt},
	{"empty-box.txt", "", "", 4, 6, []string{"❯ "}, false, 4, ""},
	{"framed-dialog.txt", "", "", 2, 6, []string{"│ Teach auto mode about your environment?  │",
		"│ ❯ 1. Yes                                 │", "│   2. Not now                             │"}, false, 2, KindPrompt},
	{"login.txt", "", "", 3, 5, []string{"❯ "}, false, 3, KindLogin},
	{"lone-rule.txt", "", "", -1, -1, nil, false, 1, KindAPIError},
	{"long-menu.txt", "", "", -1, -1, nil, false, 22, KindPrompt},
	{"manual.txt", "", "", 2, 4, []string{"❯ "}, false, 2, KindManual},
	{"mid-command-manual.txt", "", "", 5, 7, []string{"❯ "}, false, 5, ""},
	{"mid-command-todo.txt", "", "", 13, 15, []string{"❯ "}, false, 13, ""},
	{"mid-command.txt", "", "", -1, -1, nil, false, 5, ""},
	{"model-error.txt", "", "", 3, 5, []string{"❯ "}, false, 3, KindAPIError},
	{"prompt.txt", "", "", -1, -1, nil, false, 2, KindPrompt},
	{"reply-after-menu.txt", "", "", -1, -1, nil, false, 5, ""},
	{"ruled-dialog.txt", "", "", 1, 5, []string{" Do you want to proceed?", " ❯ 1. Yes", "   2. No"}, false, 1, KindPrompt},
	{"typed-box.txt", "", "", 4, 7, []string{"❯ answer it with", "  ❯ 1. Yes"}, false, 4, ""},
	{"usage-dialog.txt", UsageDialog, "2", -1, -1, nil, false, 2, ""},
	{"usage-live", UsageDialog, "2", -1, -1, nil, false, 6, ""},
	{"usage-quoted", "", "", 5, 7, []string{"> "}, false, 5, ""},
	{"usage-waiting", UsageWaiting, "", -1, -1, nil, false, 4, ""},
	{"usage-under-reply", "", "", -1, -1, nil, false, 7, ""},
	{"usage-quoted-option-prompt", UsageDialog, "2", 5, 7, []string{"> 3. not a prompt"}, false, 5, ""},
	{"boxed", "", "", 1, 3, []string{"❯ [Pasted text #1 +40 lines]"}, true, 1, ""},
	{"submitted", "", "", 2, 4, []string{"❯ "}, false, 2, ""},
	{"crlf-prompt", "", "", -1, -1, nil, false, 2, KindPrompt},
	{"nbsp-option", "", "", -1, -1, nil, false, 2, KindPrompt},
	{"ideographic-indent", "", "", -1, -1, nil, false, 2, KindPrompt},
	{"arabic-indic-digit", "", "", -1, -1, nil, false, 2, KindPrompt},
	{"file-separator-lines", "", "", -1, -1, nil, false, 3, KindPrompt},
	{"next-line-space", "", "", -1, -1, nil, false, 3, KindPrompt},
	{"box-prompt-nbsp", "", "", 1, 3, []string{"❯\u00a0"}, false, 1, KindManual},
	{"login-odd-spaces", "", "", 1, 3, []string{"❯ "}, false, 1, KindLogin},
	{"empty", "", "", -1, -1, nil, false, 0, ""},
}

// screenText is the screen a readerCase names: a fixture by its file name, else one written here.
// The ones written here are the usage-limit and input box screens above, and screens on the text
// rules where Go and Python differ by default (line ends, Unicode whitespace and digits).
func screenText(t *testing.T, name string) string {
	t.Helper()
	for _, s := range usageScreens {
		if s.name == name {
			return s.text
		}
	}
	written := map[string]string{
		"usage-under-reply":          usageLive + "⏺ Carried on.\n",
		"usage-quoted-option-prompt": strings.Replace(usageQuoted, "> \n", "> 3. not a prompt\n", 1),
		"boxed":                      boxed,
		"submitted":                  submitted,
		"crlf-prompt":                strings.ReplaceAll(fixture(t, "prompt.txt"), "\n", "\r\n"),
		"nbsp-option":                "⏺ Ask.\n ❯\u00a01. Yes\n",
		"ideographic-indent":         "⏺ Ask.\n\u3000❯ 1. Yes\n",
		"arabic-indic-digit":         "⏺ Ask.\n ❯ \u0661. Yes\n",
		"file-separator-lines":       "⏺ Ask.\x1c ❯ 1. Yes\x1c\x1f2. No\n",
		"next-line-space":            "⏺ Ask.\n\u0085❯ 1. Yes\n",
		"box-prompt-nbsp":            "⏺ Done.\n────\n❯\u00a0\n────\n  ⏸ manual mode on\n",
		"login-odd-spaces":           "⏺\u00a0Login expired ·\u2003Please run /login\u3000\n────\n❯ \n────\n",
		"empty":                      "",
	}
	if text, ok := written[name]; ok {
		return text
	}
	return fixture(t, name)
}

// TestReadersOverEveryScreen runs every reader over every screen, each want as panes.py's readers
// gave it. If a reader comes to read a screen another way (a box's borders, what is in it, a paste
// left in it, where the turn's lines end, the usage dialog under an option typed in the box, or a
// prompt, login or manual footer behind odd spaces, digits or line breaks), its row goes red.
func TestReadersOverEveryScreen(t *testing.T) {
	var named []string
	for _, c := range readerCases {
		named = append(named, c.name)
		text := screenText(t, c.name)
		ls := lines(text)
		if kind, option := UsageLimit(text); kind != c.usage || option != c.option {
			t.Errorf("%s: UsageLimit gives (%q, %q), want (%q, %q)", c.name, kind, option, c.usage, c.option)
		}
		top, bottom, ok := boxBorders(ls)
		if !ok {
			top, bottom = -1, -1
		}
		if top != c.top || bottom != c.bottom || ok != (c.top >= 0) {
			t.Errorf("%s: boxBorders gives (%d, %d, %v), want (%d, %d)", c.name, top, bottom, ok, c.top, c.bottom)
		}
		if box, ok := InputBox(text); !slices.Equal(box, c.box) || ok != (c.box != nil) {
			t.Errorf("%s: InputBox gives (%q, %v), want %q", c.name, box, ok, c.box)
		}
		if got := UnsentBrief(text); got != c.unsent {
			t.Errorf("%s: UnsentBrief gives %v, want %v", c.name, got, c.unsent)
		}
		if got := turnLines(ls); !slices.Equal(got, ls[:c.turn]) {
			t.Errorf("%s: turnLines gives %q, want the first %d lines", c.name, got, c.turn)
		}
		if got := StuckKind(text); got != c.kind {
			t.Errorf("%s: StuckKind gives %s, want %s", c.name, shown(got), shown(c.kind))
		}
	}
	// Every fixture has a row, so a new screen in tests/fixtures/panes is read by every reader.
	for _, n := range fixtureNames(t) {
		if !slices.Contains(named, n) {
			t.Errorf("tests/fixtures/panes/%s has no row in readerCases", n)
		}
	}
}

// TestKindWords pins each kind's text as panes.py writes it, since readerCases compares against
// these constants. If one is renamed, the bash that matches the text misses it, and this goes red.
func TestKindWords(t *testing.T) {
	for got, want := range map[string]string{
		KindPrompt: "prompt", KindLogin: "login", KindAPIError: "api-error", KindManual: "manual",
		UsageDialog: "dialog", UsageWaiting: "waiting",
	} {
		if got != want {
			t.Errorf("a kind reads %q, want %q", got, want)
		}
	}
}
