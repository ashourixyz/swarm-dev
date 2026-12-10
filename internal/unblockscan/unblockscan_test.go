package unblockscan

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// files is a board as rel path → text, under a temp project whose board is docs/.
type files map[string]string

// story and epic are an item file's text: its front matter lines.
func item(lines ...string) string { return "---\n" + strings.Join(lines, "\n") + "\n---\n\n# x\n" }

// board writes fs under a new temp project and returns the Board over it, with planned as Planned.
func board(t *testing.T, fs files, planned func(string) (bool, error)) Board {
	t.Helper()
	root := t.TempDir()
	for rel, text := range fs {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Board{Reader: frontmatter.Reader{Store: store.Files{}, Board: root + "/docs", ProjectDir: root}, Planned: planned}
}

// noHistory is a Planned that fails the test: the case must not need the history.
func noHistory(t *testing.T) func(string) (bool, error) {
	return func(e string) (bool, error) {
		t.Errorf("Planned(%q) was called", e)
		return false, nil
	}
}

const (
	st = "docs/stories/"
	ep = "docs/epics/"
	ov = ".swarm/board-state/stories/"
)

// TestScanRules is one case per rule Scan reads. If someone drops a rule, its case's rows change.
func TestScanRules(t *testing.T) {
	cases := []struct {
		name string
		fs   files
		want []Row
	}{
		{"a dep whose file is gone is closed", files{st + "a.md": item("status: blocked", "depends_on: [gone]")},
			[]Row{{"a", ""}}},
		{"a lead story whose deps have merged is visited like any other", files{
			st + "l.md": item("status: blocked", "kind: lead", "epic: e", "depends_on: [gone, d]"),
			st + "d.md": item("status: done"), ep + "e.md": item("status: active"),
		}, []Row{{"l", ""}}},
		{"a done dep is closed", files{st + "a.md": item("status: blocked", "depends_on: [d]"), st + "d.md": item("status: done")},
			[]Row{{"a", ""}}},
		{"a blocked dep is open, and stacked_on refuses it", files{st + "a.md": item("status: blocked", "depends_on: [d]"), st + "d.md": item("status: blocked")},
			nil},
		{"a ready dep is open, and stacked_on is asked", files{st + "a.md": item("status: blocked", "depends_on: [d, gone]"), st + "d.md": item("status: ready")},
			[]Row{{"a", "d"}}},
		{"a dep in review is open, and stacked_on is asked", files{st + "a.md": item("status: blocked", "depends_on: [d]"), st + "d.md": item("status: review")},
			[]Row{{"a", "d"}}},
		{"held_by: with an open dep is refused before any repo read", files{st + "a.md": item("status: blocked", "depends_on: [d]", "held_by: x"), st + "d.md": item("status: ready")},
			nil},
		{"held_by: with every dep closed is visited for its held step", files{st + "a.md": item("status: blocked", "depends_on: [gone]", "held_by: x")},
			[]Row{{"a", ""}}},
		{"a story not blocked is skipped", files{st + "a.md": item("status: ready", "depends_on: [gone]")},
			nil},
		{"a blocked story with no deps is skipped", files{st + "a.md": item("status: blocked", "depends_on: []")},
			nil},
		{"the state file's status wins over the file's", files{st + "a.md": item("status: ready", "depends_on: [gone]"), ov + "a": "status: blocked\n"},
			[]Row{{"a", ""}}},
		{"an epic waiting on an open epic holds its story", files{
			st + "a.md": item("status: blocked", "epic: e", "depends_on: [gone]"),
			ep + "e.md": item("status: active", "depends_on: [o]"), ep + "o.md": item("status: active"), st + "os.md": item("status: ready", "epic: o"),
		}, nil},
		{"an epic's parent is not among its deps", files{
			st + "a.md": item("status: blocked", "epic: e", "depends_on: [gone]"),
			ep + "e.md": item("status: active", "parent: p", "depends_on: [p]"), ep + "p.md": item("status: split"),
		}, []Row{{"a", ""}}},
		{"a split epic with an open child is open", files{
			st + "a.md":  item("status: blocked", "depends_on: [sp]"),
			ep + "sp.md": item("status: split"), ep + "c.md": item("status: active", "parent: sp"), st + "cs.md": item("status: ready", "epic: c"),
		}, nil},
		{"a split epic whose child is done is closed", files{
			st + "a.md":  item("status: blocked", "depends_on: [sp]"),
			ep + "sp.md": item("status: split"), ep + "c.md": item("status: done", "parent: sp"),
		}, []Row{{"a", ""}}},
		{"split epics that name each other as parent: are closed", files{
			st + "a.md": item("status: blocked", "depends_on: [x]"),
			ep + "x.md": item("status: split", "parent: y"), ep + "y.md": item("status: split", "parent: x"),
		}, []Row{{"a", ""}}},
		{"an active epic with only an after: story open is closed", files{
			st + "a.md": item("status: blocked", "depends_on: [ao]"), ep + "ao.md": item("status: active"),
			st + "d.md": item("status: done", "epic: ao"), st + "l.md": item("status: blocked", "kind: lead", "epic: ao", "after: [ao]"),
		}, []Row{{"a", ""}}},
		{"an active epic with a counted story open is open", files{
			st + "a.md": item("status: blocked", "depends_on: [ao]"), ep + "ao.md": item("status: active"),
			st + "d.md": item("status: ready", "epic: ao"), st + "l.md": item("status: blocked", "kind: lead", "epic: ao", "after: ao"),
		}, nil},
		{"an after: that names another epic counts the story in its own", files{
			st + "a.md": item("status: blocked", "depends_on: [ao]"), ep + "ao.md": item("status: active"),
			st + "d.md": item("status: done", "epic: ao"), st + "l.md": item("status: blocked", "kind: lead", "epic: ao", "after: [other]"),
		}, nil},
		{"a word that is not a slug stays open", files{st + "a.md": item("status: blocked", "depends_on: [operator:proof]")},
			nil},
		{"a stacked_on overlay adds its slug to the deps", files{
			st + "a.md": item("status: blocked"), ov + "a": "stacked_on: d\n", st + "d.md": item("status: review"),
		}, []Row{{"a", "d"}}},
		{"a stacked_on line with leading blanks is no overlay, as IFS= read keeps them", files{
			st + "a.md": item("status: blocked", "stacked_on: gone"), ov + "a": "  stacked_on: [other]\n",
		}, nil},
		{"a dep the scan names itself may be readied first, so its child is visited", files{
			st + "a.md": item("status: blocked", "depends_on: [gone]"), st + "b.md": item("status: blocked", "depends_on: [a]"),
			st + "c.md": item("status: blocked", "depends_on: [b]"), st + "0.md": item("status: blocked", "depends_on: [c]"),
		}, []Row{{"0", "c"}, {"a", ""}, {"b", "a"}, {"c", "b"}}},
		{"a dep the scan leaves out keeps its child out", files{
			st + "a.md": item("status: blocked", "depends_on: [x]"), st + "x.md": item("status: blocked"), st + "b.md": item("status: blocked", "depends_on: [a]"),
		}, nil},
		{"a stacked_on key in the file alone adds nothing", files{st + "a.md": item("status: blocked", "stacked_on: gone")},
			nil},
		{"the README is no story", files{st + "README.md": item("status: blocked", "depends_on: [gone]")},
			nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Scan(board(t, c.fs, noHistory(t)))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("rows = %q, want %q", got, c.want)
			}
		})
	}
}

// TestScanHistory: an after-only epic with no story counted in it asks Planned, once per epic,
// and its answer decides. If someone reads such an epic as planned, or as never planned, without
// asking, one of these goes red.
func TestScanHistory(t *testing.T) {
	fs := files{
		st + "a.md": item("status: blocked", "depends_on: [h]"), st + "b.md": item("status: blocked", "depends_on: [h]"),
		ep + "h.md": item("status: active"), st + "l.md": item("status: blocked", "kind: lead", "epic: h", "after: h"),
	}
	for _, planned := range []bool{true, false} {
		var asked []string
		got, err := Scan(board(t, fs, func(e string) (bool, error) { asked = append(asked, e); return planned, nil }))
		if err != nil {
			t.Fatal(err)
		}
		var want []Row
		if planned {
			want = []Row{{"a", ""}, {"b", ""}}
		}
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(asked, []string{"h"}) {
			t.Errorf("planned %v: rows = %q, asked %q; want %q, asked [h]", planned, got, asked, want)
		}
	}
	if _, err := Scan(board(t, fs, nil)); !errors.Is(err, ErrNoPlanned) {
		t.Errorf("with no Planned: err = %v, want ErrNoPlanned", err)
	}
	boom := errors.New("boom")
	if _, err := Scan(board(t, fs, func(string) (bool, error) { return false, boom })); !errors.Is(err, boom) {
		t.Errorf("with a failing Planned: err = %v, want boom", err)
	}
}

// TestScanUnreadable: a story the scan cannot read fails the scan, so bash's own loop runs.
func TestScanUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with mode 000")
	}
	b := board(t, files{st + "a.md": item("status: blocked", "depends_on: [gone]")}, nil)
	if err := os.Chmod(b.Reader.Board+"/stories/a.md", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(b); err == nil {
		t.Error("Scan read an unreadable story without an error")
	}
}

// TestSlugList pins slug_list's rules. If someone drops one, its value comes back wrong.
func TestSlugList(t *testing.T) {
	for in, want := range map[string]string{
		`[a, b]`:            "a  b",
		`["a", 'b'] # why`:  "a  b",
		"[a]\t\r":           "a",
		`a, b`:              "a  b",
		`[[a]]`:             "[a]",
		`   `:               "",
		`# all comment [a]`: "",
	} {
		if got := SlugList(in); got != want {
			t.Errorf("SlugList(%q) = %q, want %q", in, got, want)
		}
	}
}
