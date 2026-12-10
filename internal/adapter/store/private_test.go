package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// privateMasks are the umasks the private writes are tested under: the usual 022, and 0277, which
// takes the owner's write and run bits, so only the chmod leaves 0700 and 0600.
var privateMasks = []int{0o022, 0o277}

// privateFixtureMask is the umask a test makes its fixtures under, so their modes do not hang on the
// umask the test run started with.
const privateFixtureMask = 0o022

// privateUmask sets the process's umask to mask until the test ends. No test in this package runs in
// parallel, so no other test sees it.
func privateUmask(t *testing.T, mask int) {
	t.Helper()
	old := syscall.Umask(mask)
	t.Cleanup(func() { syscall.Umask(old) })
}

// privatePerm is path's permission bits, not following a last symlink.
func privatePerm(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// If MakePrivateDir dropped its chmod, a umask of 0277 would leave the folder 0500 and an old folder
// its 0755; if it followed a symlink at path, named with or without a trailing slash, it would chmod
// the folder the link names; if it took an empty path for ".", it would chmod the working folder; if
// it made a parent, a folder under a removed one would come back: this goes red.
func TestMakePrivateDirIs0700WhateverTheUmask(t *testing.T) {
	privateUmask(t, privateFixtureMask)
	for _, mask := range privateMasks {
		syscall.Umask(privateFixtureMask)
		root := t.TempDir()
		fresh, old := filepath.Join(root, "fresh"), filepath.Join(root, "old")
		file, link, target := filepath.Join(root, "file"), filepath.Join(root, "link"), filepath.Join(root, "target")
		if err := os.Mkdir(old, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("kept"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		privateUmask(t, mask)
		for _, p := range []string{fresh, old} {
			if err := (Files{}).MakePrivateDir(p); err != nil {
				t.Fatalf("umask %03o: MakePrivateDir(%s) = %v, want nil", mask, p, err)
			}
			if got := privatePerm(t, p); got != 0o700 {
				t.Errorf("umask %03o: %s mode = %v, want 0700", mask, p, got)
			}
		}
		for _, p := range []string{file, link, link + "/"} {
			if err := (Files{}).MakePrivateDir(p); !errors.Is(err, fs.ErrExist) {
				t.Errorf("umask %03o: MakePrivateDir(%s) over a file or symlink = %v, want an error wrapping fs.ErrExist", mask, p, err)
			}
		}
		if got := privatePerm(t, target); got != 0o755 {
			t.Errorf("umask %03o: the symlink's target %s mode = %v, want 0755 as it was", mask, target, got)
		}
		if got := privatePerm(t, file); got != 0o644 {
			t.Errorf("umask %03o: the file %s mode = %v, want 0644 as it was", mask, file, got)
		}
		if err := os.Chmod(root, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(root)
		if err := (Files{}).MakePrivateDir(""); !errors.Is(err, fs.ErrNotExist) || privatePerm(t, root) != 0o755 {
			t.Errorf("umask %03o: MakePrivateDir(\"\") = %v with the working folder at %v; want an error wrapping fs.ErrNotExist and the folder at 0755", mask, err, privatePerm(t, root))
		}
		if err := (Files{}).MakePrivateDir(filepath.Join(root, "no", "z")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("umask %03o: MakePrivateDir under a missing folder = %v, want an error wrapping fs.ErrNotExist", mask, err)
		}
	}
}

// If WritePrivate dropped its chmod, a umask of 0277 would leave the file 0400; if it opened path in
// place of removing it and making it afresh, an old 0644 file would keep its mode, and a symlink's
// target or a hard link's other name would get the bytes: this goes red.
func TestWritePrivateIs0600AndWritesThroughNothingThatWasThere(t *testing.T) {
	privateUmask(t, privateFixtureMask)
	const want = "secret\n"
	for _, mask := range privateMasks {
		syscall.Umask(privateFixtureMask)
		root := t.TempDir()
		fresh, old := filepath.Join(root, "fresh"), filepath.Join(root, "old")
		link, target := filepath.Join(root, "link"), filepath.Join(root, "target")
		hard, other := filepath.Join(root, "hard"), filepath.Join(root, "other")
		for _, p := range []string{old, target, other} {
			if err := os.WriteFile(p, []byte("before"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(other, hard); err != nil {
			t.Fatal(err)
		}
		privateUmask(t, mask)
		for _, p := range []string{fresh, old, link, hard} {
			if err := (Files{}).WritePrivate(p, []byte(want)); err != nil {
				t.Fatalf("umask %03o: WritePrivate(%s) = %v, want nil", mask, p, err)
			}
			info, err := os.Lstat(p)
			if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
				t.Errorf("umask %03o: %s after WritePrivate: %v, %v; want a regular file at 0600", mask, p, info, err)
			}
			if got, err := os.ReadFile(p); err != nil || string(got) != want {
				t.Errorf("umask %03o: %s holds %q, %v; want %q", mask, p, got, err, want)
			}
		}
		for _, p := range []string{target, other} {
			if got, err := os.ReadFile(p); err != nil || string(got) != "before" || privatePerm(t, p) != 0o644 {
				t.Errorf("umask %03o: %s holds %q, %v at %v; want \"before\" at 0644, never written through", mask, p, got, err, privatePerm(t, p))
			}
		}
		if err := (Files{}).WritePrivate(root, []byte(want)); err == nil {
			t.Errorf("umask %03o: WritePrivate over a folder = nil, want the removal's error", mask)
		}
	}
}

// If RemoveAll left anything under the folder, or followed a symlink in it and removed what the link
// names, a cleared folder would keep old files or take another's: this goes red.
func TestRemoveAllRemovesATreeAndNoSymlinksTarget(t *testing.T) {
	root := t.TempDir()
	tree, outside := filepath.Join(root, "tree"), filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(tree, "a", "b"), dirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, dirMode); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(tree, "a", "b", "f"), filepath.Join(tree, ".dot"), filepath.Join(outside, "kept")} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(tree, "a", "link")); err != nil {
		t.Fatal(err)
	}
	if err := (Files{}).RemoveAll(tree); err != nil {
		t.Fatalf("RemoveAll(%s) = %v, want nil", tree, err)
	}
	if _, err := os.Lstat(tree); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s after RemoveAll: %v, want it gone", tree, err)
	}
	if _, err := os.Stat(filepath.Join(outside, "kept")); err != nil {
		t.Errorf("the symlink's target lost its file: %v", err)
	}
	if err := (Files{}).RemoveAll(tree); err != nil {
		t.Errorf("RemoveAll of a missing path = %v, want nil, as rm -rf", err)
	}
}

// If WritePrivate opened without O_EXCL, a symlink made at the path between its removal and its open
// would be followed, and the bytes written into the file the link names: this goes red.
func TestWritePrivateRefusesAPathMadeAfterItsRemoval(t *testing.T) {
	privateUmask(t, privateFixtureMask)
	root := t.TempDir()
	path, target := filepath.Join(root, "marker"), filepath.Join(root, "target")
	if err := os.WriteFile(target, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	privateGap = func(p string) {
		if err := os.Symlink(target, p); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { privateGap = func(string) {} })
	if err := (Files{}).WritePrivate(path, []byte("secret\n")); !errors.Is(err, fs.ErrExist) {
		t.Errorf("WritePrivate with a symlink made in the gap = %v, want an error wrapping fs.ErrExist", err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "before" {
		t.Errorf("the symlink's target holds %q, %v; want \"before\", never written through", got, err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("%s after the refused write: %v, %v; want the symlink left as it was", path, info, err)
	}
}

// If MakePrivateDir's chmod followed a symlink put at the path after its mkdir, it would set the
// folder the link names to 0700 and say the private folder was made: this goes red.
func TestMakePrivateDirRefusesASymlinkPutThereAfterItsMkdir(t *testing.T) {
	privateUmask(t, privateFixtureMask)
	root := t.TempDir()
	path, target := filepath.Join(root, "z"), filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	privateDirGap = func(p string) {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, p); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { privateDirGap = func(string) {} })
	if err := (Files{}).MakePrivateDir(path); !errors.Is(err, fs.ErrExist) {
		t.Errorf("MakePrivateDir with a symlink put there after the mkdir = %v, want an error wrapping fs.ErrExist", err)
	}
	if got := privatePerm(t, target); got != 0o755 {
		t.Errorf("the symlink's target %s mode = %v, want 0755 as it was", target, got)
	}
}
