package store

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSameFile: a path is one file with itself, with a symlink to it and with a hard link to it, and
// not with a copy of it or a missing path. If SameFile compared the paths' text, or their content, a
// row goes red.
func TestSameFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	cp := filepath.Join(dir, "copy")
	for _, f := range []string{p, cp} {
		if err := os.WriteFile(f, []byte("a\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link, hard := filepath.Join(dir, "link"), filepath.Join(dir, "hard")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(p, hard); err != nil {
		t.Fatal(err)
	}
	var s Files
	for _, c := range []struct {
		name, a, b string
		want       bool
	}{
		{"itself", p, p, true},
		{"a symlink to it", link, p, true},
		{"a hard link to it", hard, p, true},
		{"a copy of it", cp, p, false},
		{"a missing path", filepath.Join(dir, "none"), p, false},
		{"two missing paths", filepath.Join(dir, "none"), filepath.Join(dir, "none"), false},
	} {
		if got := s.SameFile(c.a, c.b); got != c.want {
			t.Errorf("SameFile, %s = %v; want %v", c.name, got, c.want)
		}
	}
}
