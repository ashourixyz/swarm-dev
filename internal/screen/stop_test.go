package screen

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// stopDir holds the screens written for Stop, and expected.tsv, the recorder's rows from the bash.
const stopDir = "testdata/stop"

// stopCase is one screen, the kind of stop Stop gives it ("" for none), and why. Its name is
// panes/<file> for a file of tests/fixtures/panes and stop/<file> for one of testdata/stop.
type stopCase struct {
	name, kind, why string
}

// stopCases is every screen and its stop. A test that ran the testdata it finds would pass with a
// case deleted, so the names are written out.
var stopCases = []stopCase{
	{"panes/api-error.txt", KindAPIError, "a 529, no prompt above it"},
	{"panes/dialog.txt", "", "a dialog"},
	{"panes/empty-box.txt", "", "an API error under a later prompt that quotes a menu"},
	{"panes/framed-dialog.txt", "", "a framed dialog"},
	{"panes/login.txt", "", "a login stop, which is none of pane_stop's"},
	{"panes/lone-rule.txt", KindAPIError, "an API error over a lone rule, the prompt under it not read"},
	{"panes/long-menu.txt", "", "a long menu"},
	{"panes/manual.txt", "", "an empty box in manual mode"},
	{"panes/mid-command-manual.txt", "", "mid-command, in manual mode"},
	{"panes/mid-command-todo.txt", "", "mid-command with a todo list"},
	{"panes/mid-command.txt", "", "mid-command"},
	{"panes/model-error.txt", KindModelError, "a 400 naming the model ID, with the model in the API Error"},
	{"panes/prompt.txt", "", "a permission prompt"},
	{"panes/reply-after-menu.txt", "", "a menu under a later reply"},
	{"panes/ruled-dialog.txt", "", "a dialog between two rules"},
	{"panes/typed-box.txt", "", "a reply with ❯ 1. Yes typed in the box"},
	{"panes/usage-dialog.txt", "", "the usage-limit dialog"},
	{"stop/agent-quotes.txt", "", "an agent's indented API Error: and denial, its own text"},
	{"stop/api-model.txt", KindAPIError, "an API Error with a model, a 529"},
	{"stop/banner.txt", KindModelError, "a 400 naming the model identifier, under a banner box higher up"},
	{"stop/denied.txt", KindAutoDenied, "the auto mode classifier's denial under ⎿"},
	{"stop/empty.txt", "", "an empty pane"},
	{"stop/half-typed.txt", KindAPIError, "an API error with half-typed text in the box under it"},
	{"stop/indented-reply.txt", "", "an API error under an indented reply"},
	{"stop/later-prompt.txt", "", "an API error under a later prompt, the resume"},
	{"stop/model-idx.txt", KindAPIError, "a 400 whose model idx is no model ID"},
	{"stop/not-found.txt", KindModelError, "a 404 model_not_found, in upper case"},
	{"stop/profile.txt", KindModelError, "a 404 naming the inference profile"},
	{"stop/rule-above-stop.txt", KindAPIError, "an API error under a lone rule, a reply below the rule"},
	{"stop/scrolled.txt", KindAPIError, "an API Error with a model and no prompt above it"},
	{"stop/server-error.txt", KindAPIError, "a 500 naming the model ID"},
	{"stop/tool-quotes.txt", "", "tool results (⎿) quoting an API error and the denial"},
}

// stopRow is one row of expected.tsv: pane_stop's line, stop_id's id and pane_sum's checksum.
type stopRow struct {
	line, id, sum string
}

// stopRows reads expected.tsv by case name.
func stopRows(t *testing.T) map[string]stopRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(stopDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]stopRow{}
	for l := range strings.SplitSeq(strings.TrimSuffix(string(b), "\n"), "\n") {
		if strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("expected.tsv row %q has %d fields, want 4", l, len(f))
		}
		line, err := strconv.Unquote(`"` + f[1] + `"`)
		if err != nil {
			t.Fatalf("expected.tsv row %s: %v", f[0], err)
		}
		rows[f[0]] = stopRow{line, f[2], f[3]}
	}
	return rows
}

// stopText is the text of a case's screen.
func stopText(t *testing.T, name string) string {
	t.Helper()
	dir, file, _ := strings.Cut(name, "/")
	if dir == "panes" {
		return fixture(t, file)
	}
	b, err := os.ReadFile(filepath.Join(stopDir, file))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// If a screen were added to tests/fixtures/panes or testdata/stop with no case, or a case lost its
// row in expected.tsv, the checks below would cover less than they claim, and this goes red.
func TestStopCasesCoverTheScreens(t *testing.T) {
	var names []string
	for _, f := range fixtureNames(t) {
		names = append(names, "panes/"+f)
	}
	files, err := filepath.Glob(filepath.Join(stopDir, "*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		names = append(names, "stop/"+filepath.Base(f))
	}
	var cases []string
	for _, c := range stopCases {
		cases = append(cases, c.name)
	}
	slices.Sort(names)
	if !slices.Equal(cases, names) {
		t.Errorf("stopCases are %v,\nthe screens are %v", cases, names)
	}
	rows := stopRows(t)
	for _, n := range names {
		if _, ok := rows[n]; !ok {
			t.Errorf("expected.tsv has no row for %s", n)
		}
	}
	if len(rows) != len(names) {
		t.Errorf("expected.tsv has %d rows for %d screens", len(rows), len(names))
	}
}

// If Stop read a screen otherwise than pane_stop did (another line, kind, prompt or text), or StopID or
// Sum hashed otherwise than stop_id and pane_sum, a case would no longer give the bash's row, and this
// goes red.
func TestStopIsPaneStop(t *testing.T) {
	rows := stopRows(t)
	for _, c := range stopCases {
		text, want := stopText(t, c.name), rows[c.name]
		s, ok := Stop(text)
		line, id := "", ""
		if ok {
			line, id = fmt.Sprintf("%d\t%s\t%d\t%s", s.Line, s.Kind, s.Prompt, s.Text), StopID(text, s)
		}
		if line != want.line {
			t.Errorf("%s (%s): Stop gives %q, pane_stop %q", c.name, c.why, line, want.line)
		}
		if id != want.id {
			t.Errorf("%s (%s): StopID gives %q, stop_id %q", c.name, c.why, id, want.id)
		}
		if got := Sum(text); got != want.sum {
			t.Errorf("%s (%s): Sum gives %q, pane_sum %q", c.name, c.why, got, want.sum)
		}
		if s.Kind != c.kind {
			t.Errorf("%s (%s): Stop gives kind %s, want %s", c.name, c.why, shown(s.Kind), shown(c.kind))
		}
	}
}

// StuckKind reads the turn through the same turnLines as Stop. If either took the turn's lines its own
// way (rule-above-stop.txt's reply under a lone rule read or not), StuckKind would stop giving
// KindAPIError for a screen Stop ends on an API error, and this goes red.
func TestStuckKindAgreesWithStop(t *testing.T) {
	for _, c := range stopCases {
		if c.kind != KindAPIError && c.kind != KindModelError {
			continue
		}
		if got := StuckKind(stopText(t, c.name)); got != KindAPIError {
			t.Errorf("%s (%s): StuckKind gives %s, want %s, as Stop ends on %s", c.name, c.why, shown(got), KindAPIError, c.kind)
		}
	}
}
