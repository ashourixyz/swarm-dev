package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A regular file is made, appended to and read back. If an append emptied it, or a missing file's read did
// not wrap fs.ErrNotExist, this goes red.
func TestRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	var s Files
	if _, err := s.ReadRegular(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadRegular of no file: %v; want one wrapping fs.ErrNotExist", err)
	}
	for _, text := range []string{"a\n", "b\n"} {
		if err := s.AppendRegular(path, text); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.ReadRegular(path); err != nil || string(got) != "a\nb\n" {
		t.Errorf("ReadRegular = %q, %v; want both lines", got, err)
	}
}

// Anything but a regular file is refused, by the read and by the append, and a symlink's target is left as it
// was, or not made. If the open followed a last symlink, or waited on a named pipe, this goes red.
func TestRegularRefuses(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	if err := errors.Join(os.WriteFile(at("target"), []byte("kept\n"), 0o600), os.Symlink(at("target"), at("link")),
		os.Symlink(at("none"), at("dangling")), os.Mkdir(at("folder"), 0o700), syscall.Mkfifo(at("pipe"), 0o600)); err != nil {
		t.Fatal(err)
	}
	var s Files
	for _, name := range []string{"link", "dangling", "folder", "pipe"} {
		if got, err := s.ReadRegular(at(name)); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("ReadRegular of a %s = %q, %v; want it refused", name, got, err)
		}
		if err := s.AppendRegular(at(name), "x\n"); err == nil {
			t.Errorf("AppendRegular to a %s gave no error", name)
		}
	}
	if got, err := os.ReadFile(at("target")); err != nil || string(got) != "kept\n" {
		t.Errorf("the link's target holds %q (%v); want it as it was", got, err)
	}
	if _, err := os.Lstat(at("none")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the dangling link's target: %v; want it not made", err)
	}
}
