package tells

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// stateCase is one tell_state read: read_state's word, whether api_stopped holds, the recorded session,
// the session whose log ended its turn, herdr's status in the list, the status between_turns holds for,
// and what tell_state printed, with the status it passed between_turns ("-" for no call).
type stateCase struct {
	name, word                    string
	api                           bool
	session, ended, listed, holds string
	want, between                 string
}

// Each read and what bash's tell_state printed for it, recorded from the bash with each read stubbed.
// If State kept a busy agent busy on an API stop, an ended turn or between_turns, or read any other word
// as idle, a tell would queue for an agent that never wakes, or reach one at work: this goes red.
func TestStateAsBash(t *testing.T) {
	for _, c := range []stateCase{
		{name: "busy", word: "busy", holds: "done", want: "busy", between: ""},
		{name: "API stop", word: "busy", api: true, holds: "done", want: "idle", between: "-"},
		{name: "turn over", word: "busy", session: "s1", ended: "s1", holds: "done", want: "idle", between: "-"},
		{name: "no session", word: "busy", holds: "done", want: "busy", between: ""},
		{name: "another session over", word: "busy", session: "s1", ended: "s2", holds: "done", want: "busy", between: ""},
		{name: "between turns", word: "busy", listed: "done", holds: "done", want: "idle", between: "done"},
		{name: "working", word: "busy", listed: "working", holds: "done", want: "busy", between: "working"},
		{name: "idle", word: "idle", api: true, session: "s1", ended: "s1", listed: "done", holds: "done", want: "idle", between: "-"},
		{name: "waiting", word: "waiting: x", api: true, session: "s1", ended: "s1", listed: "done", holds: "done", want: "waiting: x", between: "-"},
		{name: "herdr's", word: "herdr:working", api: true, session: "s1", ended: "s1", listed: "done", holds: "done", want: "herdr:working", between: "-"},
	} {
		between := "-"
		r := Reads{
			ReadState:  func(string) string { return c.word },
			APIStopped: func(name, pane string) bool { return c.api && name == "a" && pane == "%1" },
			Session:    func(string) string { return c.session },
			Ended:      func(s string) bool { return s == c.ended },
			Status: func(list []byte, name string) string {
				if string(list) != "list" || name != "a" {
					t.Errorf("%s: Status(%q, %q), want the caller's list and a", c.name, list, name)
				}
				return c.listed
			},
			Between: func(name, status string) bool { between = status; return status == c.holds },
		}
		if got := r.State("a", "%1", []byte("list")); got != c.want || between != c.between {
			t.Errorf("%s: State = %q, between_turns given %q; want %q and %q", c.name, got, between, c.want, c.between)
		}
	}
}

// stateScreen is tests/fixtures/panes/<file>'s screen.
func stateScreen(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "panes", file))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// What pane_clear gave for a read of each screen: its exit and the clause it printed, the clauses
// internal/screen's recorded from the bash. If PaneClear read a pane as clear over a dialog, a running
// command or typed text, a tell would type into it: this goes red.
func TestPaneClearAsBash(t *testing.T) {
	for _, c := range []struct {
		file string
		code int
		why  string
	}{
		{"empty-box.txt", 0, ""},
		{"dialog.txt", PaneNotClear, "its pane shows a prompt or dialog"},
		{"login.txt", PaneNotClear, "its pane shows a login stop"},
		{"api-error.txt", PaneNotClear, "its pane shows an API error stop"},
		{"manual.txt", PaneNotClear, "its pane shows manual mode"},
		{"mid-command.txt", PaneNotClear, "its pane shows a running command"},
		{"reply-after-menu.txt", PaneNotClear, "its pane shows no input box"},
		{"typed-box.txt", PaneNotClear, "its pane shows text in the input box"},
	} {
		text := stateScreen(t, c.file)
		var bound time.Duration
		r := Reads{ReadPane: func(pane string, b time.Duration) (string, bool, error) {
			bound = b
			if pane != "%1" {
				return "", false, errors.New("no such pane")
			}
			return text + "\n\n", false, nil
		}}
		code, why := r.PaneClear("%1")
		if code != c.code || why != c.why || bound != 10*time.Second {
			t.Errorf("%s: PaneClear = %d %q within %s; want %d %q within 10s", c.file, code, why, bound, c.code, c.why)
		}
	}
}

// A read herdr failed, cut at the bound or left empty: pane_clear's 2. If PaneClear read any of them as
// clear, or as a screen, a tell would type into a pane nobody read: this goes red.
func TestPaneClearUnreadable(t *testing.T) {
	box := stateScreen(t, "empty-box.txt")
	for _, c := range []struct {
		name string
		text string
		cut  bool
		err  error
	}{
		{"herdr failed", box, false, errors.New("exit status 1")},
		{"cut at the bound", "", true, errors.New("killed")},
		{"empty", "", false, nil},
		{"only newlines", "\n\n", false, nil},
	} {
		r := Reads{ReadPane: func(string, time.Duration) (string, bool, error) { return c.text, c.cut, c.err }}
		if code, why := r.PaneClear("%1"); code != PaneUnreadable || why != "its pane could not be read" {
			t.Errorf("%s: PaneClear = %d %q, want 2 %q", c.name, code, why, "its pane could not be read")
		}
	}
}
