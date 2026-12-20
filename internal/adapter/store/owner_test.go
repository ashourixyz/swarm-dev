package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestOwned: a folder this process made is its own, and / is root's, so not its own unless it runs as
// root. A symlink this process made to / is its own, as Owned follows no last symlink. A missing path's
// error wraps fs.ErrNotExist. If Owned compared another field than the owner, or followed the symlink,
// a case goes red.
func TestOwned(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink("/", link); err != nil {
		t.Fatal(err)
	}
	var s Files
	root := os.Geteuid() == 0
	for _, c := range []struct {
		name, path string
		want       bool
	}{
		{"a folder it made", dir, true},
		{"/", "/", root},
		{"a symlink it made to /", link, true},
	} {
		if got, err := s.Owned(c.path); err != nil || got != c.want {
			t.Errorf("%s: Owned(%s) = %v, %v; want %v, nil", c.name, c.path, got, err, c.want)
		}
	}
	if _, err := s.Owned(filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Owned(missing) error = %v, want one wrapping fs.ErrNotExist", err)
	}
}
