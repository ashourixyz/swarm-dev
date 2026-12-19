package conductornote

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

// noteList is herdr's list with conduct-e in pane w:7, which noteRig's project owns.
const noteList = `{"result":{"agents":[{"name":"conduct-e","pane_id":"w:7"}]}}`

const noteText = "The PR merged.\n"

// noteTold is one tell: whom, the note's text as the tell read it, whether it was the caller's own
// file, and its bound.
type noteTold struct {
	name, text string
	own        bool
	bound      time.Duration
}

// noteRig is Deps over the real store in a temp folder, and fakes that record what they were given.
type noteRig struct {
	Deps
	file, dir string
	lists     []time.Duration
	told      []noteTold
	said      []string
}

// noteNew is a rig whose herdr answers list, whose group has work left, and whose tell exits code.
func noteNew(t *testing.T, list string, code int) *noteRig {
	t.Helper()
	r := &noteRig{dir: t.TempDir()}
	r.file = filepath.Join(r.dir, "note")
	if err := os.WriteFile(r.file, []byte(noteText), 0o600); err != nil {
		t.Fatal(err)
	}
	r.Deps = Deps{
		Store: store.Files{}, Bound: 7 * time.Second, Tmp: r.dir,
		Agents:    func(b time.Duration) ([]byte, error) { r.lists = append(r.lists, b); return []byte(list), nil },
		Own:       func() []string { return []string{"w:7"} },
		Conductor: func(g string) string { return strings.Replace("conduct-"+g, "conduct--", "conduct-e", 1) },
		Report:    func(name string) string { return filepath.Join(r.dir, name+".report.md") },
		WorkLeft:  func(string) bool { return true },
		Tell: func(name, file string, b time.Duration) int {
			text, _ := os.ReadFile(file)
			r.told = append(r.told, noteTold{name, string(text), file == r.file, b})
			return code
		},
		Say: func(l string) { r.said = append(r.said, l) },
	}
	return r
}

// note runs Note on req with the rig's file.
func (r *noteRig) note(req Request) { req.File = r.file; Note(r.Deps, req) }

// want fails the test when what was told or said is not told and said.
func (r *noteRig) want(t *testing.T, told []noteTold, said ...string) {
	t.Helper()
	if !reflect.DeepEqual(r.told, told) {
		t.Errorf("told %+v; want %+v", r.told, told)
	}
	if !reflect.DeepEqual(r.said, said) {
		t.Errorf("said %q; want %q", r.said, said)
	}
}

// If a running conductor is not told the caller's own file, once, off one list, this goes red.
func TestNoteSent(t *testing.T) {
	r := noteNew(t, noteList, 0)
	r.note(Request{Group: "e", Ready: "s2"})
	r.want(t, []noteTold{{"conduct-e", noteText, true, 7 * time.Second}})
	if len(r.lists) != 1 {
		t.Errorf("read herdr's list %d times; want 1", len(r.lists))
	}
}

// If the list, or the tell Note runs, loses the herdr-wait bound, this goes red.
func TestNoteCarriesTheBound(t *testing.T) {
	r := noteNew(t, noteList, 0)
	r.Bound = 3 * time.Second
	r.note(Request{Group: "e"})
	if len(r.lists) != 1 || r.lists[0] != r.Bound {
		t.Errorf("the list got bounds %v; want one of %v", r.lists, r.Bound)
	}
	if len(r.told) != 1 || r.told[0].bound != r.Bound {
		t.Errorf("told %+v; want one tell bounded at %v", r.told, r.Bound)
	}
}

// If a list herdr could not give, or one that is no list of agents, reads as no conductor running, or a
// warning loses what the conductor was not told, this goes red.
func TestNoteHerdrCannotList(t *testing.T) {
	const warn = "warning: herdr cannot list its agents, so conduct-e was not told "
	for _, tc := range []struct {
		list string
		req  Request
		want string
	}{
		{"", Request{Group: "e", Ready: "s2 s3"}, "that s2 s3 are ready"},
		{"not json", Request{Group: "e"}, "of the merge"},
		{`{"result":{}}`, Request{Group: "e", What: "that s is in review"}, "that s is in review"},
		{`{"result":{"agents":{}}}`, Request{Group: "e", Ready: "s2", What: "unused"}, "that s2 are ready"},
	} {
		r := noteNew(t, tc.list, 0)
		if tc.list == "" {
			r.Agents = func(time.Duration) ([]byte, error) { return []byte(noteList), errors.New("exit 1") }
		}
		r.note(tc.req)
		r.want(t, nil, warn+tc.want)
	}
}

// If a note goes to a conductor that is not in one of this project's panes, or has written its report,
// or the ready now: line is missing with slugs or printed without them, this goes red.
func TestNoteNoConductor(t *testing.T) {
	const tail = "; no conductor runs for it yet"
	for _, tc := range []struct {
		name, list, group string
		reported          bool
		line              string
	}{
		{"none", `{"result":{"agents":[]}}`, "e", false, "ready now: s2 (of epic e)" + tail},
		{"another project's pane", `{"result":{"agents":[{"name":"conduct-e","pane_id":"w:9"}]}}`, "e", false, "ready now: s2 (of epic e)" + tail},
		{"reported", noteList, "e", true, "ready now: s2 (of epic e)" + tail},
		{"the backlog's", `{"result":{"agents":[]}}`, "-", false, "ready now: s2 (with no epic)" + tail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, ready := range []string{"s2", ""} {
				r := noteNew(t, tc.list, 0)
				if tc.reported {
					if err := os.WriteFile(filepath.Join(r.dir, "conduct-e.report.md"), nil, 0o600); err != nil {
						t.Fatal(err)
					}
				}
				r.note(Request{Group: tc.group, Ready: ready, Finish: true})
				if ready == "" {
					r.want(t, nil)
				} else {
					r.want(t, nil, tc.line)
				}
			}
		})
	}
}

// If the finish: line goes on a note whose group has work left, or one not asked for it, or is missing
// once no work is left, or is written to the caller's file, or the copy stays behind, this goes red.
func TestNoteFinish(t *testing.T) {
	for _, tc := range []struct {
		name, group  string
		finish, left bool
		line         string
	}{
		{"an epic's", "e", true, false, "finish: epic e has no agent work left\n"},
		{"the backlog's", "-", true, false, "finish: the backlog has no agent work left\n"},
		{"work left", "e", true, true, ""},
		{"not asked for", "e", false, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := noteNew(t, noteList, 0)
			r.WorkLeft = func(g string) bool { return tc.left || g != tc.group }
			r.note(Request{Group: tc.group, Finish: tc.finish})
			r.want(t, []noteTold{{"conduct-e", noteText + tc.line, tc.line == "", r.Bound}})
			if got, _ := os.ReadFile(r.file); string(got) != noteText {
				t.Errorf("the caller's file holds %q; want it unchanged", got)
			}
			if left, _ := os.ReadDir(r.dir); len(left) != 1 {
				t.Errorf("the temp folder holds %v; want the caller's file alone", left)
			}
		})
	}
}

// If a finish: copy that cannot be made stops the note, or goes without its warning, this goes red.
func TestNoteFinishCopyFails(t *testing.T) {
	r := noteNew(t, noteList, 0)
	r.WorkLeft = func(string) bool { return false }
	r.Tmp = filepath.Join(r.dir, "missing")
	r.note(Request{Group: "e", Finish: true})
	r.want(t, []noteTold{{"conduct-e", noteText, true, r.Bound}},
		"warning: could not add the finish: line, so conduct-e was not told epic e has no agent work left")
}

// If a tell that fails goes without bash's warning, its exit code or when the conductor finds out, this
// goes red.
func TestNoteTellFails(t *testing.T) {
	for _, tc := range []struct {
		req  Request
		want string
	}{
		{Request{Group: "e", Ready: "s2"}, "warning: could not note conduct-e that s2 are ready (exit 5); it finds them on its next pass"},
		{Request{Group: "e"}, "warning: could not note conduct-e of the merge (exit 5); it reads the board on its next pass"},
	} {
		r := noteNew(t, noteList, 5)
		r.note(tc.req)
		r.want(t, []noteTold{{"conduct-e", noteText, true, r.Bound}}, tc.want)
	}
}
