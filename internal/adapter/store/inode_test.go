package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestInode: a file keeps its inode when it is written in place, a file renamed over it brings its
// own, and a missing path's error wraps fs.ErrNotExist. If Inode read anything but the file's own
// inode, such as the size, the first two would match or differ the wrong way.
func TestInode(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "log")
	other := filepath.Join(dir, "other")
	for _, f := range []string{p, other} {
		if err := os.WriteFile(f, []byte("a\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var s Files
	first, err := s.Inode(p)
	if err != nil {
		t.Fatalf("Inode: %v", err)
	}
	if err := os.WriteFile(p, []byte("a longer line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if again, err := s.Inode(p); err != nil || again != first {
		t.Errorf("Inode after a write in place = %d, %v; want %d", again, err, first)
	}
	want, err := s.Inode(other)
	if err != nil || want == first {
		t.Fatalf("Inode(other) = %d, %v; want one not %d", want, err, first)
	}
	if err := os.Rename(other, p); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Inode(p); err != nil || got != want {
		t.Errorf("Inode after a rename over = %d, %v; want %d", got, err, want)
	}
	if _, err := s.Inode(filepath.Join(dir, "gone")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Inode of a missing path: %v; want fs.ErrNotExist", err)
	}
}
