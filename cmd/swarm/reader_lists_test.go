package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The fixture board internal/graph records bin/lib/board.sh's answers on, and the rows' functions.
const (
	readerListsFixture  = "../../internal/graph/testdata/lists"
	readerListsRowsFile = "expected.tsv"
	readerListsFMRow    = "fm_list"
	readerListsDepsRow  = "story_deps"
)

// readerListsRun runs the binary's table with args under a frame for project and its board, stdin
// reading in, and gives the exit code, stdout and stderr.
func readerListsRun(project, board, in string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(in), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: project, board: board}}
	return run(entries, args, c), out.String(), errs.String()
}

// readerListsProject copies the fixture's board/ and state/ into a temp project, its state files
// where the frame's project keeps them, and gives the project and its board.
func readerListsProject(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	for src, dst := range map[string]string{"board": "board", "state": filepath.Join(".swarm", "board-state")} {
		from := filepath.Join(readerListsFixture, src)
		err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(from, p)
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, dst, rel)), 0o700); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(root, dst, rel), b, 0o600)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return root, filepath.Join(root, "board")
}

// readerListsRows is expected.tsv's fm_list and story_deps rows, as <function> <key> -> the items in
// file order and what bash printed for each.
type readerListsCall struct {
	fn, key     string
	items, want []string
}

func readerListsRows(t *testing.T) []readerListsCall {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(readerListsFixture, readerListsRowsFile))
	if err != nil {
		t.Fatal(err)
	}
	var calls []readerListsCall
	at := map[string]int{}
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 || (f[0] != readerListsFMRow && f[0] != readerListsDepsRow) {
			continue
		}
		want, err := strconv.Unquote(`"` + f[3] + `"`)
		if err != nil {
			t.Fatalf("%s: %q: %v", readerListsRowsFile, f[3], err)
		}
		k := f[0] + " " + f[2]
		i, ok := at[k]
		if !ok {
			i = len(calls)
			at[k] = i
			calls = append(calls, readerListsCall{fn: f[0], key: f[2]})
		}
		calls[i].items = append(calls[i].items, f[1])
		calls[i].want = append(calls[i].want, want)
	}
	return calls
}

// If the forms dropped the line of a file with no slugs, joined two files' lines, answered out of
// order, or read the state files from somewhere but the frame's project, the batched answer for a
// key goes red: each call reads every fixture item at once and must print, line by line, what
// bin/lib/board.sh printed for each item alone (internal/graph/testdata/lists/expected.tsv). One item
// alone gives its one line too, as bash's slug_list callers read it through $( ).
func TestReaderListsRecorded(t *testing.T) {
	project, board := readerListsProject(t)
	calls := readerListsRows(t)
	if len(calls) < 2 {
		t.Fatalf("%s gave %d calls; want the fm_list keys and story_deps", readerListsRowsFile, len(calls))
	}
	for _, c := range calls {
		args := []string{"_reader", readerListsDepsForm}
		if c.fn == readerListsFMRow {
			args = []string{"_reader", readerListsFMForm, c.key}
		}
		files := make([]string, len(c.items))
		for i, it := range c.items {
			files[i] = filepath.Join(board, it)
		}
		code, out, errs := readerListsRun(project, board, "", append(args, files...)...)
		if want := strings.Join(c.want, "\n") + "\n"; code != 0 || out != want || errs != "" {
			t.Errorf("%s %s over %d items: code %d, stderr %q, stdout\n%q\nwant 0, nothing,\n%q", c.fn, c.key, len(files), code, errs, out, want)
		}
		code, out, _ = readerListsRun(project, board, "", append(args, files[0])...)
		if code != 0 || out != c.want[0]+"\n" {
			t.Errorf("%s %s of %s alone: code %d, stdout %q; want 0, %q", c.fn, c.key, c.items[0], code, out, c.want[0]+"\n")
		}
	}
}

// If slug-list stopped cutting a comment, dropping brackets and quotes or keeping the spaces a comma
// leaves, or printed nothing for an empty value (whose $( ) is empty all the same, but a line is
// what the forms print), a row goes red. So does one that changed a bare word (letters, digits, . _
// and -): bin/lib/board.sh's first_slug takes such a value as its own slug and starts no binary for it.
func TestReaderListsSlug(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{`[a, "b", 'c'] # why`, "a  b  c"},
		{"x\r", "x"},
		{"", ""},
		{"e-core", "e-core"},
		{"A.b_c-9", "A.b_c-9"},
	} {
		code, out, errs := readerListsRun("/proj", "/proj/docs", "", "_reader", readerListsSlugForm, tc.in)
		if code != 0 || out != tc.want+"\n" || errs != "" {
			t.Errorf("slug-list %q: code %d, stdout %q, stderr %q; want 0, %q, nothing", tc.in, code, out, errs, tc.want+"\n")
		}
	}
}

// If a file of - stopped reading stdin's front matter, as get_fm - does, or read stdin twice in one
// call, a row goes red: the first - has stdin's slugs, a second has none, and story-deps' - is
// stdin's depends_on.
func TestReaderListsStdin(t *testing.T) {
	in := "---\ndepends_on: [a, b]\nparent: p\n---\n"
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"fm-list -", []string{readerListsFMForm, "parent", "-"}, "p\n"},
		{"fm-list - twice", []string{readerListsFMForm, "parent", "-", "-"}, "p\n\n"},
		{"story-deps -", []string{readerListsDepsForm, "-"}, "a  b\n"},
	} {
		code, out, errs := readerListsRun("/proj", "/proj/docs", in, append([]string{"_reader"}, tc.args...)...)
		if code != 0 || out != tc.want || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, nothing", tc.name, code, out, errs, tc.want)
		}
	}
}

// If a file that cannot be read stopped the call, dropped its line, or said nothing, the row goes
// red: fm_list printed its reader's error and went on with no value, so the form prints an empty
// line for it, its error on stderr, and every other file's line, and exits 0. A folder in a story's
// place cannot be read even by root. A file that is gone has an empty line and says nothing.
func TestReaderListsUnreadable(t *testing.T) {
	project, board := readerListsProject(t)
	folder := filepath.Join(board, "stories", "folder.md")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	bare, gone := filepath.Join(board, "stories", "bare.md"), filepath.Join(board, "stories", "gone.md")
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"fm-list", []string{readerListsFMForm, "depends_on", folder, bare, gone}, "\na b\n\n"},
		{"story-deps", []string{readerListsDepsForm, folder, bare, gone}, "\na b\n\n"},
	} {
		code, out, errs := readerListsRun(project, board, "", append([]string{"_reader"}, tc.args...)...)
		if code != 0 || out != tc.want || !strings.HasPrefix(errs, "swarm: ") || !strings.Contains(errs, folder) || strings.Count(errs, "\n") != 1 {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, one swarm: line naming %s", tc.name, code, out, errs, tc.want, folder)
		}
	}
}

// If a form took a call it cannot answer (no value, two values, no files, or a path where the key
// goes, as fm_list's swapped arguments would pass), a row goes red: each must stop in one line with
// exitUsage and print nothing on stdout.
func TestReaderListsRefusals(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"slug-list with no value", []string{readerListsSlugForm}, "swarm: _reader slug-list takes one value, and was given 0\n"},
		{"slug-list with two values", []string{readerListsSlugForm, "a", "b"}, "swarm: _reader slug-list takes one value, and was given 2\n"},
		{"fm-list with a key alone", []string{readerListsFMForm, "parent"}, "swarm: _reader fm-list takes a key (a plain name) and one or more files, and was given \"parent\"\n"},
		{"fm-list with a file for its key", []string{readerListsFMForm, "/b/s.md", "parent"}, "swarm: _reader fm-list takes a key (a plain name) and one or more files, and was given \"/b/s.md parent\"\n"},
		{"fm-list with a key that starts with a digit", []string{readerListsFMForm, "1a", "/b/s.md"}, "swarm: _reader fm-list takes a key (a plain name) and one or more files, and was given \"1a /b/s.md\"\n"},
		{"story-deps with no file", []string{readerListsDepsForm}, "swarm: _reader story-deps takes one or more story or epic files, and was given none\n"},
	} {
		code, out, errs := readerListsRun("/proj", "/proj/docs", "", append([]string{"_reader"}, tc.args...)...)
		if code != exitUsage || out != "" || errs != tc.want {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.name, code, out, errs, exitUsage, tc.want)
		}
	}
}
