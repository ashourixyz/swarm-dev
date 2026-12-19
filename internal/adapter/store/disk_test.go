package store

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// diskDuKB is du -sk's number for path, the count DiskKB stands in for.
func diskDuKB(t *testing.T, path string) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "du", "-sk", path).Output()
	if err != nil {
		t.Fatalf("du -sk %s: %v", path, err)
	}
	kb, err := strconv.ParseInt(strings.Fields(string(out))[0], 10, 64)
	if err != nil {
		t.Fatalf("du -sk %s printed %q: %v", path, out, err)
	}
	return kb
}

// If DiskKB counted a hard link's blocks twice, read a sparse file's length in place of its blocks or
// missed a folder's own blocks, it would differ from du -sk here: this goes red.
func TestDiskKBMatchesDuOnLinksSparseFilesAndEmptyFolders(t *testing.T) {
	root := filepath.Join(t.TempDir(), "tree")
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "data")
	if err := os.WriteFile(data, make([]byte, 256*1024), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(data, filepath.Join(root, "data.link")); err != nil {
		t.Fatal(err)
	}
	sparse, err := os.Create(filepath.Join(root, "sparse"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sparse.WriteAt([]byte("end\n"), 64*1024*1024); err != nil {
		t.Fatal(err)
	}
	if err := sparse.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(data, filepath.Join(root, "data.symlink")); err != nil {
		t.Fatal(err)
	}

	got, err := (Files{}).DiskKB(root)
	if err != nil {
		t.Fatalf("DiskKB(%s) = %v, want nil", root, err)
	}
	if want := diskDuKB(t, root); got != want {
		t.Errorf("DiskKB(%s) = %d, want du -sk's %d", root, got, want)
	}
	if got >= 64*1024 {
		t.Errorf("DiskKB(%s) = %d, counting the sparse file's 64 MB hole", root, got)
	}
}

func TestDiskKBFailsOnAMissingPath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone")
	got, err := (Files{}).DiskKB(missing)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("DiskKB(%s) error = %v, want one wrapping fs.ErrNotExist", missing, err)
	}
	if got != 0 {
		t.Errorf("DiskKB(%s) = %d, want 0", missing, got)
	}
}
