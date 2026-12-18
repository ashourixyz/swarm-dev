package sessionarchive

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
)

// archiveTestLog is the session log each case copies.
const archiveTestLog = "{\"type\":\"user\"}\n{\"type\":\"assistant\"}\n"

// archiveTestNow pins clock.Today for the copy's date.
const archiveTestNow = "1781000000"

// archiveFailStore is the real store with a Rename that fails, after the temp file is written.
type archiveFailStore struct{ store.Files }

func (archiveFailStore) Rename(string, string) error { return errors.New("rename refused") }

// archiveTree makes agents.tsv holding lines, a project folder holding a log for each of logs, and
// gives an Archive over them whose Dir does not exist yet, and its stderr.
func archiveTree(t *testing.T, lines string, logs ...string) (Archive, *bytes.Buffer) {
	t.Helper()
	t.Setenv("SWARM_DASH_NOW", archiveTestNow)
	root := t.TempDir()
	a := Archive{
		Store:     store.Files{},
		Stderr:    &bytes.Buffer{},
		AgentsLog: filepath.Join(root, "agents.tsv"),
		Projects:  filepath.Join(root, "projects"),
		Dir:       filepath.Join(root, ".swarm", "sessions"),
	}
	archiveWrite(t, a.AgentsLog, lines)
	for _, s := range logs {
		archiveWrite(t, filepath.Join(a.Projects, "-proj", s+".jsonl"), archiveTestLog)
	}
	return a, a.Stderr.(*bytes.Buffer)
}

func archiveWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func archiveLine(name, kind, session string) string {
	return "2026-12-18\tbuilder\t" + name + "\t" + kind + "\topus\thigh\t" + session + "\n"
}

// archiveNames lists Dir's names, dot names too, or nil when Dir is not there.
func archiveNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func archiveDay(t *testing.T) string {
	t.Helper()
	day, err := clock.Today()
	if err != nil {
		t.Fatal(err)
	}
	return day.Format(dayLayout)
}

// TestArchiveCopy checks the copy: 0600 in a 0700 folder, named <date>-<name>-<session>.jsonl.gz,
// its gunzip the log, and a second archive of the session skipped though the day has moved on.
func TestArchiveCopy(t *testing.T) {
	a, stderr := archiveTree(t, archiveLine("b1", "claude", "old")+archiveLine("b1", "claude", "sid1"), "old", "sid1")
	a.Session("b1")
	want := archiveDay(t) + "-b1-sid1.jsonl.gz"
	if got := archiveNames(t, a.Dir); len(got) != 1 || got[0] != want {
		t.Fatalf("Dir holds %q, want [%s]", got, want)
	}
	archiveMode(t, a.Dir, 0o700)
	path := filepath.Join(a.Dir, want)
	archiveMode(t, path, 0o600)
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != archiveTestLog {
		t.Errorf("the copy gunzips to %q, want the log %q", got, archiveTestLog)
	}

	t.Setenv("SWARM_DASH_NOW", "1782000000")
	a.Session("b1")
	if got := archiveNames(t, a.Dir); len(got) != 1 {
		t.Errorf("a second archive of the session left %q, want the one copy", got)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want nothing", stderr)
	}
}

func archiveMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s is at %o, want %o", filepath.Base(path), got, want)
	}
}

// TestArchiveSkips checks that a cut name, a session of - (a codex agent) and a missing log copy
// nothing and print nothing.
func TestArchiveSkips(t *testing.T) {
	long := strings.Repeat("a", 40)
	for _, tc := range []struct {
		desc, name, lines string
		logs              []string
	}{
		{"a name the cut changes", long, archiveLine(long, "claude", "sid1") + archiveLine(long[:32], "claude", "sid1"), []string{"sid1"}},
		{"an upper-case name the cut lowers", "B1", archiveLine("B1", "claude", "sid1"), []string{"sid1"}},
		{"a codex agent with no session", "c1", archiveLine("c1", "codex", "-"), []string{"-"}},
		{"a missing log", "b1", archiveLine("b1", "claude", "sid1"), nil},
		{"no line for the name", "b2", archiveLine("b1", "claude", "sid1"), []string{"sid1"}},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			a, stderr := archiveTree(t, tc.lines, tc.logs...)
			a.Session(tc.name)
			if got := archiveNames(t, a.Dir); got != nil {
				t.Errorf("Dir holds %q, want no Dir", got)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want nothing", stderr)
			}
		})
	}
}

// TestArchiveFailedWrite checks that a copy whose rename fails leaves no temp file, prints the line
// naming the log, and leaves the log as it was.
func TestArchiveFailedWrite(t *testing.T) {
	a, stderr := archiveTree(t, archiveLine("b1", "claude", "sid1"), "sid1")
	a.Store = archiveFailStore{}
	a.Session("b1")
	if got := archiveNames(t, a.Dir); len(got) != 0 {
		t.Errorf("Dir holds %q, want nothing", got)
	}
	src := filepath.Join(a.Projects, "-proj", "sid1.jsonl")
	if want := "b1: could not archive session sid1; its log is still at " + src + "\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if got, err := os.ReadFile(src); err != nil || string(got) != archiveTestLog {
		t.Errorf("the log reads %q, %v, want it as it was", got, err)
	}
}
