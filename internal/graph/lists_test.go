package graph

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The folders and file under testdata/lists/. expected.tsv holds what bin/lib/board.sh printed for
// each fixture (the recorder writes it): <function> TAB <item> TAB <key> TAB <output, Go-quoted>.
const (
	listsDir    = "testdata/lists"
	boardDir    = "board"
	stateFolder = "state"
	expectedTSV = "expected.tsv"
	noKey       = "-"
)

// The functions a row names.
const (
	fnFMList      = "fm_list"
	fnStoryDeps   = "story_deps"
	fnRawStatus   = "raw_status"
	fnEpicHeading = "epic_heading"
)

// row is one recorded answer.
type row struct {
	fn, item, key, want string
}

// project is a temp copy of the fixture board, with its state files where the Reader looks.
type project struct {
	root string
	r    frontmatter.Reader
}

func newProject(t *testing.T) project {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join(listsDir, boardDir), filepath.Join(root, boardDir))
	copyTree(t, filepath.Join(listsDir, stateFolder), filepath.Join(root, ".swarm", "board-state"))
	return project{root: root, r: frontmatter.Reader{Store: store.Files{}, Board: filepath.Join(root, boardDir), ProjectDir: root}}
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dst, rel)), 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// answer is the Go's answer for one row.
func (p project) answer(t *testing.T, c row) string {
	t.Helper()
	item := filepath.Join(p.root, boardDir, c.item)
	var got string
	var err error
	switch c.fn {
	case fnFMList:
		got, err = FMList(p.r, item, c.key)
	case fnStoryDeps:
		got, err = StoryDeps(p.r, item)
	case fnRawStatus, fnEpicHeading:
		var b []byte
		if b, err = os.ReadFile(item); err == nil && c.fn == fnRawStatus {
			got = RawStatus(b)
		} else if err == nil {
			got = EpicHeading(b)
		}
	default:
		t.Fatalf("unknown function %q", c.fn)
	}
	if err != nil {
		t.Fatalf("%s %s %s: %v", c.fn, c.item, c.key, err)
	}
	return got
}

func readRows(t *testing.T) []row {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(listsDir, expectedTSV))
	if err != nil {
		t.Fatal(err)
	}
	var rows []row
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("%s: a row with %d fields: %q", expectedTSV, len(f), l)
		}
		want, err := strconv.Unquote(`"` + f[3] + `"`)
		if err != nil {
			t.Fatalf("%s: %q: %v", expectedTSV, f[3], err)
		}
		rows = append(rows, row{fn: f[0], item: f[1], key: f[2], want: want})
	}
	return rows
}

// TestRecorded: the Go gives what bash printed for every function, item and key in expected.tsv.
// If someone changes how a list is read (keeps a # comment, drops the CR trim, reads a block list),
// the row for the fixture that shows it goes red.
func TestRecorded(t *testing.T) {
	p := newProject(t)
	rows := readRows(t)
	seen := map[string]int{}
	for _, c := range rows {
		seen[c.fn]++
		if got := p.answer(t, c); got != c.want {
			t.Errorf("%s %s %s = %q; bash printed %q", c.fn, c.item, c.key, got, c.want)
		}
	}
	for _, fn := range []string{fnFMList, fnStoryDeps, fnRawStatus, fnEpicHeading} {
		if seen[fn] == 0 {
			t.Errorf("%s has no row in %s", fn, expectedTSV)
		}
	}
}

// TestEveryFixtureRecorded: each item under testdata/lists/board has a row of each function, so a
// fixture added without recording it fails here, not by passing unread.
func TestEveryFixtureRecorded(t *testing.T) {
	have := map[string]bool{}
	for _, c := range readRows(t) {
		have[c.fn+" "+c.item] = true
	}
	err := filepath.WalkDir(filepath.Join(listsDir, boardDir), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(filepath.Join(listsDir, boardDir), p)
		fns := []string{fnFMList, fnRawStatus, fnEpicHeading}
		if strings.HasPrefix(rel, "stories/") {
			fns = append(fns, fnStoryDeps)
		}
		for _, fn := range fns {
			if !have[fn+" "+rel] {
				t.Errorf("%s has no %s row: change both by hand", rel, fn)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestNamedCases: the cases the story names, each with the value bash printed (bash 3.2, macOS,
// 2026-12-10), so a bad re-record of expected.tsv cannot change them.
func TestNamedCases(t *testing.T) {
	p := newProject(t)
	cases := []struct {
		name string
		row
	}{
		{"# comment is dropped", row{fnFMList, "stories/comment.md", "depends_on", "a  b"}},
		{"# with no space before it", row{fnFMList, "stories/comment.md", "parent", "x"}},
		{"only a comment", row{fnFMList, "stories/comment.md", "after", ""}},
		{"CR at the end of a value", row{fnFMList, "stories/cr-value.md", "depends_on", "a  b"}},
		{"CR line endings all through hide the front matter", row{fnFMList, "stories/cr-all.md", "depends_on", ""}},
		{"block list is no value", row{fnFMList, "stories/block.md", "depends_on", ""}},
		{"quotes", row{fnFMList, "stories/quotes.md", "depends_on", "a  b  c"}},
		{"empty value", row{fnFMList, "stories/empty.md", "depends_on", ""}},
		{"empty brackets with a space", row{fnFMList, "stories/empty.md", "after", " "}},
		{"missing key", row{fnFMList, "stories/nokey.md", "depends_on", ""}},
		{"a key after the front matter", row{fnFMList, "stories/outside.md", "depends_on", "first"}},
		{"state file's stacked_on follows", row{fnStoryDeps, "stories/stacked-state.md", "-", "p state-parent"}},
		{"a stale state value is ignored", row{fnStoryDeps, "stories/stacked-stale.md", "-", "p new"}},
		{"a cleared stacked_on still adds a space", row{fnStoryDeps, "stories/stacked-cleared.md", "-", "p "}},
		{"a state file with no stacked_on line", row{fnStoryDeps, "stories/stacked-none.md", "-", "p"}},
		{"a stacked_on@base line is not stacked_on", row{fnStoryDeps, "stories/stacked-baseonly.md", "-", "p"}},
		{"a last state line with no newline", row{fnStoryDeps, "stories/stacked-nonewline.md", "-", "p last-line"}},
		{"status after the first match wins", row{fnRawStatus, "stories/outside.md", "-", "early"}},
		{"status in a body with no front matter", row{fnRawStatus, "stories/no-front-matter.md", "-", "body-only"}},
		{"heading after a front-matter comment", row{fnEpicHeading, "epics/heading-after-comment.md", "-", "# The real heading"}},
		{"heading keeps its CR", row{fnEpicHeading, "epics/cr-heading.md", "-", "# CR heading\r"}},
		{"front matter never closed", row{fnEpicHeading, "epics/unclosed-fm.md", "-", ""}},
	}
	rows := readRows(t)
	for _, c := range cases {
		if got := p.answer(t, c.row); got != c.want {
			t.Errorf("%s: %s %s %s = %q; want %q", c.name, c.fn, c.item, c.key, got, c.want)
		}
		if !slices.Contains(rows, c.row) {
			t.Errorf("%s: expected.tsv has no row %+v", c.name, c.row)
		}
	}
}

// TestStoryDepsReadFailure: a state file that cannot be read is no stacked_on line (depends_on is not
// a state key, so bash reads it from the item), and an item that
// cannot be read gives its error with no slugs, where bash prints a die message and reads no value.
func TestStoryDepsReadFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with mode 000")
	}
	p := newProject(t)
	story := filepath.Join(p.root, boardDir, "stories", "stacked-state.md")
	state := filepath.Join(p.root, ".swarm", "board-state", "stories", "stacked-state")
	if err := os.Chmod(state, 0); err != nil {
		t.Fatal(err)
	}
	if got, err := StoryDeps(p.r, story); got != "p" || err != nil {
		t.Errorf("StoryDeps with an unreadable state file = %q, %v; want \"p\" and no error", got, err)
	}
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(story, 0); err != nil {
		t.Fatal(err)
	}
	if got, err := StoryDeps(p.r, story); err == nil || got != "" {
		t.Errorf("StoryDeps with an unreadable item = %q, %v; want \"\" and an error", got, err)
	}
}
