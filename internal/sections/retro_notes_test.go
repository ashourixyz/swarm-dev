package sections

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// notesFile holds the cases of the findings and memories sections, each with what
// bin/lib/retro_findings.py or bin/lib/retro_memories.py printed, run as bin/lib/retro_report.py runs
// it (python3 -I, beside a copy of the report), over the same files. They were recorded once, by
// python3 (the version the file names), before the .py files were deleted; the PR that added them has
// the run. So the test outlives the .py and starts no python3.
const notesFile = "testdata/notes.json"

// notesRoot stands in the recorded output for the folder a case's files sit in.
const notesRoot = "<root>"

// notesCase is one recorded case. Every path is under the case's own folder: the memory folder is
// memory, the findings_open file is open.
type notesCase struct {
	Name    string            `json:"name"`
	Section string            `json:"section"`
	Tag     string            `json:"tag"`
	Files   map[string]string `json:"files"` // path: text, written as UTF-8
	Hex     map[string]string `json:"hex"`   // path: bytes, in hex, for bytes that are not UTF-8
	Dirs    []string          `json:"dirs"`  // folders made empty
	Links   map[string]string `json:"links"` // path: the symlink's target
	Stdout  string            `json:"stdout"`
	Exit    int               `json:"exit"`
}

// notesTag is a case's tag when it names none.
const notesTag = "v0.1.0"

// notesCases reads the recorded cases.
func notesCases(t *testing.T) []notesCase {
	t.Helper()
	raw, err := os.ReadFile(notesFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Cases []notesCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Cases) == 0 {
		t.Fatalf("%s holds no case, so this test checks nothing", notesFile)
	}
	return rec.Cases
}

// notesBuild makes c's folders, files and symlinks under root.
func notesBuild(t *testing.T, root string, c notesCase) {
	t.Helper()
	files := map[string][]byte{}
	for p, text := range c.Files {
		files[p] = []byte(text)
	}
	for p, h := range c.Hex {
		b, err := hex.DecodeString(h)
		if err != nil {
			t.Fatal(err)
		}
		files[p] = b
	}
	for _, d := range c.Dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for p, b := range files {
		path := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for p, target := range c.Links {
		if err := os.Symlink(target, filepath.Join(root, p)); err != nil {
			t.Fatal(err)
		}
	}
}

// notesArgs is the context the recorder passed, under root.
func notesArgs(root, tag string) []string {
	return []string{tag, "2026-11-19", root + "/proj", root + "/proj/docs", root + "/events.tsv",
		root + "/findings.tsv", root + "/memory", root + "/open"}
}

// notesRun runs section through Run, as retro_report.py runs a Go section, over st, and returns its
// code and streams.
func notesRun(section string, args []string, st iface.Store) (int, string, string) {
	var out, errOut bytes.Buffer
	in := Input{Args: args, Getenv: func(string) string { return "" }, Stdout: &out, Stderr: &errOut, Store: st}
	code := Run(RetroRunner, []string{section}, in)
	return code, out.String(), errOut.String()
}

// TestRetroNotesAsRecorded runs each recorded case through the Go section, over the case's files on
// disk read through the real store. If findings stops leaving out a line that is only Python's
// whitespace (U+001C to U+001F too), splits the file on more than \n, or replaces more than the first
// tab; or if memories stops reading a tag under metadata:, lists MEMORY.md, a dot name, a subfolder or
// a broken symlink, trims or splits a line otherwise than Python does, or reads bad UTF-8 otherwise
// than errors="replace", a case's output drifts from what the .py printed, and this goes red.
func TestRetroNotesAsRecorded(t *testing.T) {
	for _, c := range notesCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			root := t.TempDir()
			notesBuild(t, root, c)
			tag := c.Tag
			if tag == "" {
				tag = notesTag
			}
			code, out, errOut := notesRun(c.Section, notesArgs(root, tag), store.Files{})
			if want := strings.ReplaceAll(c.Stdout, notesRoot, root); out != want || code != c.Exit || errOut != "" {
				t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant exit %d, no stderr, stdout:\n%s", code, errOut, out, c.Exit, want)
			}
		})
	}
}

// failingStore is the real store, but for one path whose read fails with a permission error.
type failingStore struct {
	store.Files
	path string
}

func (s failingStore) ReadFile(path string) ([]byte, error) {
	if path == s.path {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
	}
	return s.Files.ReadFile(path)
}

// If memories stops printing the notes it listed before a note it cannot read, stops naming that
// note's path and error on stderr in one line, or exits 0 or goes on past it, this goes red. So does
// findings, for a findings_open file it cannot read. The Python raised there and printed a
// traceback; tests/diff_run.sh's fx_retro_lists_fail allows that difference.
func TestRetroNotesUnreadable(t *testing.T) {
	root := t.TempDir()
	notesBuild(t, root, notesCase{Files: map[string]string{
		"memory/a.md": "---\nname: a\nproject: swarm-dev\n---\n",
		"memory/b.md": "---\nname: b\nproject: swarm-dev\n---\n",
		"memory/c.md": "---\nname: c\nproject: swarm-dev\n---\n",
		"open":        "deferred\tx\n",
	}})
	args := notesArgs(root, notesTag)
	locked := root + "/memory/b.md"
	code, out, errOut := notesRun(retroMemoriesName, args, failingStore{path: locked})
	wantOut := "## memories\na.md: a — (no description: line)\nerror: memories: exit 1\n"
	wantErr := "memories: open " + locked + ": permission denied\n"
	if code != 1 || out != wantOut || errOut != wantErr {
		t.Errorf("memories: exit %d, stdout %q, stderr %q; want 1, %q, %q", code, out, errOut, wantOut, wantErr)
	}
	code, out, errOut = notesRun(retroFindingsName, args, failingStore{path: root + "/open"})
	wantOut = "## findings\nerror: findings: exit 1\n"
	wantErr = "findings: open " + root + "/open: permission denied\n"
	if code != 1 || out != wantOut || errOut != wantErr {
		t.Errorf("findings: exit %d, stdout %q, stderr %q; want 1, %q, %q", code, out, errOut, wantOut, wantErr)
	}
}

// If either section stops refusing the wrong number of context arguments, it reads the wrong file for
// a key: this goes red.
func TestRetroNotesArgs(t *testing.T) {
	for _, name := range []string{retroFindingsName, retroMemoriesName} {
		code, out, errOut := notesRun(name, notesArgs("/r", notesTag)[1:], store.Files{})
		if code != 1 || out != "## "+name+"\nerror: "+name+": exit 2\n" || !strings.HasPrefix(errOut, name+": a retro section takes the 8") {
			t.Errorf("%s with 7 arguments: exit %d, stdout %q, stderr %q", name, code, out, errOut)
		}
	}
}
