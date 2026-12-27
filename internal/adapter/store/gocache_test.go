package store

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// goCacheOutput is what a real program prints on stdout, trimmed.
func goCacheOutput(t *testing.T, name string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		t.Fatalf("%s %q: %v", name, args, err)
	}
	return strings.TrimSpace(string(out))
}

// GoCacheDir is go env GOCACHE worked out without go, so it must give what the real go prints. If it read
// the places in another order, or missed the env file go env -w writes, a case goes red.
func TestGoCacheDirIsGoEnvs(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH to compare with")
	}
	root := t.TempDir()
	envFile := filepath.Join(root, "env")
	if err := os.WriteFile(envFile, []byte("# a comment\nGOCACHE=/from/first\nGOFLAGS=\nGOCACHE=/from/file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, cache, env string }{
		{"the user's cache folder", "", "off"},
		{"the default env file", "", ""},
		{"GOENV's file", "", envFile},
		{"GOCACHE over the file", filepath.Join(root, "set"), envFile},
	} {
		t.Setenv("GOCACHE", c.cache)
		t.Setenv("GOENV", c.env)
		got, err := (Files{}).GoCacheDir()
		if want := goCacheOutput(t, "go", "env", "GOCACHE"); err != nil || got != want {
			t.Errorf("%s: GoCacheDir = %q, %v; go env GOCACHE is %q", c.name, got, err, want)
		}
	}
	for _, bad := range []string{"off", "rel/path"} {
		t.Setenv("GOCACHE", bad)
		if got, err := (Files{}).GoCacheDir(); err == nil {
			t.Errorf("GOCACHE=%s: GoCacheDir = %q, want an error", bad, got)
		}
	}
}

// If the listing took a file that is no cache entry (go's fuzz corpus, trim.txt), so a trim removed it,
// missed an executable's folder, or read a length in place of the blocks on disk, this goes red.
func TestGoCacheEntries(t *testing.T) {
	root := t.TempDir()
	used := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, p := range []string{"00/x-a", "ff/x-d", "ff/exe-d/prog", "ff/notes", "fuzz/m/x-d", "0/x-a", "0G/x-a", "trim.txt", "README"} {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, 100), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"00/x-a", "ff/x-d", "ff/exe-d"} {
		if err := os.Chtimes(filepath.Join(root, p), used, used); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := (Files{}).GoCacheEntries(root)
	if err != nil {
		t.Fatalf("GoCacheEntries = %v, want nil", err)
	}
	var got []string
	for _, e := range entries {
		rel, _ := filepath.Rel(root, e.Path)
		got = append(got, rel)
		if want := diskDuKB(t, e.Path) * 1024; e.Bytes != want || !e.Used.Equal(used) {
			t.Errorf("%s: %d bytes used %v, want du's %d and %v", rel, e.Bytes, e.Used, want, used)
		}
	}
	slices.Sort(got)
	if want := []string{"00/x-a", "ff/exe-d", "ff/x-d"}; !slices.Equal(got, want) {
		t.Errorf("GoCacheEntries lists %v, want %v", got, want)
	}
	if entries, err := (Files{}).GoCacheEntries(filepath.Join(root, "gone")); entries != nil || err != nil {
		t.Errorf("a missing cache: %v, %v; want none and no error", entries, err)
	}
	if _, err := (Files{}).GoCacheEntries(filepath.Join(root, "README")); err == nil {
		t.Error("a file in the cache's place: no error")
	}
}

// If DiskFree took the blocks kept for root, another field or another unit, it would leave df's number by
// far more than a busy machine moves it between two reads.
func TestDiskFreeIsDfs(t *testing.T) {
	dir := t.TempDir()
	df := func() int64 {
		lines := strings.Split(goCacheOutput(t, "df", "-Pk", dir), "\n")
		kb, err := strconv.ParseInt(strings.Fields(lines[len(lines)-1])[3], 10, 64)
		if err != nil {
			t.Fatalf("df printed %q: %v", lines, err)
		}
		return kb * 1024
	}
	const slack = 1 << 30
	before := df()
	got, err := (Files{}).DiskFree(dir)
	after := df()
	if err != nil || got < min(before, after)-slack || got > max(before, after)+slack {
		t.Errorf("DiskFree = %d, %v; df said %d before and %d after", got, err, before, after)
	}
	if _, err := (Files{}).DiskFree(filepath.Join(dir, "gone")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing path: %v, want one wrapping fs.ErrNotExist", err)
	}
}
