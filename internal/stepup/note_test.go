package stepup

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// noteList is herdr's list with conduct-e in pane w:7, which the rig's project owns.
const noteList = `{"result":{"agents":[{"name":"conduct-e","pane_id":"w:7"},{"name":"conduct-backlog","pane_id":"w:9"}]}}`

// noteWant is the note step_up_note writes for s1, failed for "start failed".
const noteWant = "swarm.sh sent this note itself, on a failed step-up; the lead may not know of it yet.\n\n" +
	"s1's step-up failed after its builder was closed (start failed). wait --lead tells the lead, whose exit is swarm.sh step-up --resume s1 once the cause is fixed. Leave s1 alone: do not close, retry, tell or list it.\n"

// noteTold is one tell: whom, the note's text as the tell read it, and its bound.
type noteTold struct {
	name, text string
	bound      time.Duration
}

// noteRig is NoteDeps over the real store in a temp folder, with a clock the list moves on by took.
type noteRig struct {
	NoteDeps
	dir   string
	now   time.Time
	took  time.Duration
	lists []time.Duration
	told  []noteTold
	warn  []string
	files []string
}

// noteNew is a rig of a story of epic e (none for ""), whose herdr answers list, whose tell exits code.
func noteNew(t *testing.T, epic, list string, code int) *noteRig {
	t.Helper()
	r := &noteRig{dir: t.TempDir(), now: time.Unix(1_000_000, 0)}
	r.NoteDeps = NoteDeps{
		Store:     store.Files{},
		Epic:      func(string) string { return epic },
		Conductor: func(g string) string { return "conduct-" + g },
		Report:    func(name string) string { return filepath.Join(r.dir, name+".report.md") },
		Agents: func(b time.Duration) ([]byte, error) {
			r.lists = append(r.lists, b)
			r.now = r.now.Add(r.took)
			return []byte(list), nil
		},
		Own: func() []string { return []string{"w:7", "w:9"} },
		Tell: func(name, file string, b time.Duration) int {
			text, _ := os.ReadFile(file)
			r.told = append(r.told, noteTold{name, string(text), b})
			r.files = append(r.files, file)
			return code
		},
		Now:  func() time.Time { return r.now },
		Warn: func(l string) { r.warn = append(r.warn, l) },
		Tmp:  r.dir,
	}
	return r
}

// want fails the test unless the rig read lists, told told and warned warn, and left no note behind.
func (r *noteRig) want(t *testing.T, lists []time.Duration, told []noteTold, warn ...string) {
	t.Helper()
	if !reflect.DeepEqual(r.lists, lists) {
		t.Errorf("lists cut at %v; want %v", r.lists, lists)
	}
	if !reflect.DeepEqual(r.told, told) {
		t.Errorf("told %+v; want %+v", r.told, told)
	}
	if !reflect.DeepEqual(r.warn, warn) {
		t.Errorf("warned %q; want %q", r.warn, warn)
	}
	for _, f := range r.files {
		if filepath.Dir(f) != r.dir || !strings.HasPrefix(filepath.Base(f), "swarm-note.") {
			t.Errorf("note file %s; want %s/swarm-note.<random>", f, r.dir)
		}
		if _, err := os.Stat(f); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("note file %s left behind", f)
		}
	}
}

// If a listed conductor is not told the note word for word, once, with the time the list left, or its
// file is left behind, this goes red.
func TestNoteListed(t *testing.T) {
	r := noteNew(t, "e", noteList, 0)
	r.took = 30 * time.Second
	Note(r.NoteDeps, "s1", "start failed")
	r.want(t, []time.Duration{NoteWait}, []noteTold{{"conduct-e", noteWant, 90 * time.Second}})

	// A story with no epic notes the backlog's conductor.
	r = noteNew(t, "", noteList, 0)
	Note(r.NoteDeps, "s1", "start failed")
	r.want(t, []time.Duration{NoteWait}, []noteTold{{"conduct-backlog", noteWant, NoteWait}})
}

// If a conductor herdr does not list in this project's panes is told or warned of, this goes red.
func TestNoteNoneListed(t *testing.T) {
	for name, list := range map[string]string{
		"none":         `{"result":{"agents":[]}}`,
		"another pane": `{"result":{"agents":[{"name":"conduct-e","pane_id":"w:1"}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := noteNew(t, "e", list, 0)
			Note(r.NoteDeps, "s1", "start failed")
			r.want(t, []time.Duration{NoteWait}, nil)
		})
	}
}

// If a conductor that wrote its report is listed for or told, this goes red.
func TestNoteReportWritten(t *testing.T) {
	r := noteNew(t, "e", noteList, 0)
	if err := os.WriteFile(r.Report("conduct-e"), []byte("done\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	Note(r.NoteDeps, "s1", "start failed")
	r.want(t, nil, nil)
}

// If a list that was cut, or that the bash's json expression raised on, is taken for no conductor
// (no warning) or leads to a tell, this goes red.
func TestNoteListCut(t *testing.T) {
	const warn = "warning: conduct-e was not noted that s1's step-up failed (herdr's agent list could not be read); wait --lead still tells the lead"
	r := noteNew(t, "e", noteList, 0)
	r.Agents = func(b time.Duration) ([]byte, error) {
		r.lists = append(r.lists, b)
		return nil, errors.New("exit 142")
	}
	Note(r.NoteDeps, "s1", "start failed")
	r.want(t, []time.Duration{NoteWait}, nil, warn)

	for _, list := range []string{`not json`, `{"agents":[]}`, `{"result":{"agents":["conduct-e"]}}`} {
		r = noteNew(t, "e", list, 0)
		Note(r.NoteDeps, "s1", "start failed")
		r.want(t, []time.Duration{NoteWait}, nil, warn)
	}
}

// If a tell is given the full wait rather than the time the list left (under a second left still
// gets within's second), or one cut there is not warned of as over the wait, this goes red.
func TestNoteTellCut(t *testing.T) {
	r := noteNew(t, "e", noteList, noteCut)
	r.took = 100 * time.Second
	Note(r.NoteDeps, "s1", "start failed")
	r.want(t, []time.Duration{NoteWait}, []noteTold{{"conduct-e", noteWant, 20 * time.Second}},
		"warning: conduct-e was not noted that s1's step-up failed (it took over 120s); wait --lead still tells the lead")

	r = noteNew(t, "e", noteList, 0)
	r.took = NoteWait + time.Second
	Note(r.NoteDeps, "s1", "start failed")
	r.want(t, []time.Duration{NoteWait}, []noteTold{{"conduct-e", noteWant, time.Second}})
}

// If a tell that fails is not warned of with its status, this goes red.
func TestNoteTellFails(t *testing.T) {
	r := noteNew(t, "e", noteList, 3)
	Note(r.NoteDeps, "s1", "start failed")
	r.want(t, []time.Duration{NoteWait}, []noteTold{{"conduct-e", noteWant, NoteWait}},
		"warning: conduct-e was not noted that s1's step-up failed (exit 3); wait --lead still tells the lead")
}

// If a note whose temp file cannot be made is told, or not warned of, this goes red.
func TestNoteMktempFails(t *testing.T) {
	r := noteNew(t, "e", noteList, 0)
	r.Tmp = filepath.Join(r.dir, "missing")
	Note(r.NoteDeps, "s1", "start failed")
	r.want(t, []time.Duration{NoteWait}, nil, "warning: conduct-e was not noted that s1's step-up failed (mktemp failed)")
}
