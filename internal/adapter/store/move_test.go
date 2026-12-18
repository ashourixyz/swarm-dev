package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// If MoveNew copied in place of a link, the tell put back would lose its age and sort as the newest
// queued; if it moved over a file there, a newer tell queued meanwhile would be lost: this goes red.
func TestMoveNewMovesToAFreeNameKeepingItsTime(t *testing.T) {
	dir := t.TempDir()
	oldpath, newpath := filepath.Join(dir, "b1.findings.sending.1.2"), filepath.Join(dir, "b1.findings")
	if err := os.WriteFile(oldpath, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	then := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if err := os.Chtimes(oldpath, then, then); err != nil {
		t.Fatal(err)
	}
	if err := (Files{}).MoveNew(oldpath, newpath); err != nil {
		t.Fatalf("MoveNew to a free name = %v, want nil", err)
	}
	if _, err := os.Lstat(oldpath); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s is still there after the move (%v)", oldpath, err)
	}
	info, err := os.Stat(newpath)
	if err != nil {
		t.Fatalf("%s is not there after the move: %v", newpath, err)
	}
	if !info.ModTime().Equal(then) {
		t.Errorf("%s's mtime is %v, want %v as before the move", newpath, info.ModTime(), then)
	}
}

func TestMoveNewRefusesAnExistingFile(t *testing.T) {
	dir := t.TempDir()
	oldpath, newpath := filepath.Join(dir, "b1.findings.sending.1.2"), filepath.Join(dir, "b1.findings")
	for path, data := range map[string]string{oldpath: "old\n", newpath: "newer\n"} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := (Files{}).MoveNew(oldpath, newpath); !errors.Is(err, fs.ErrExist) {
		t.Errorf("MoveNew over a file = %v, want an error wrapping fs.ErrExist", err)
	}
	for path, want := range map[string]string{oldpath: "old\n", newpath: "newer\n"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s holds %q (%v) after the refused move, want %q", path, got, err, want)
		}
	}
}
