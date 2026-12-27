package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// bigCacheStore is the real store on a disk with room, with each cache entry counted as 1 GB, so a test
// needs no gigabytes.
type bigCacheStore struct{ store.Files }

func (s bigCacheStore) GoCacheEntries(dir string) ([]iface.GoCacheEntry, error) {
	entries, err := s.Files.GoCacheEntries(dir)
	for i := range entries {
		entries[i].Bytes = 1 << 30
	}
	return entries, err
}
func (bigCacheStore) DiskFree(string) (int64, error) { return 1 << 40, nil }

// goCacheFixture makes a cache of n entries, each last used a day ago or longer, and names it in GOCACHE.
func goCacheFixture(t *testing.T, n int) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GOCACHE", dir)
	if err := os.MkdirAll(filepath.Join(dir, "0a"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		path := filepath.Join(dir, "0a", string(rune('a'+i))+"-d")
		used := time.Now().Add(-time.Duration(24+i) * time.Hour)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, used, used); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// If the entry stopped reading go_cache_gb from the file it is given, trimmed with 0 set or with a config
// it cannot read, or stopped removing the entries it says it freed, a case goes red.
func TestGoCacheTrim(t *testing.T) {
	for _, c := range []struct {
		name, config, out, err string
		code, left             int
	}{
		{"over the limit", "go_cache_gb = 4\n", "over go_cache_gb = 4: freed 5.0 GB (5 entries, the longest unused first), leaving 3.0 GB\n", "", 0, 3},
		{"no config: the default holds 8 GB", "", "", "", 0, 8},
		{"0 trims nothing", "go_cache_gb = 0\n", "", "", 0, 8},
		{"a bad value trims nothing", "go_cache_gb = lots\n", "", "go_cache_gb must be a non-negative whole number, not 'lots'", 1, 8},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := goCacheFixture(t, 8)
			config := filepath.Join(t.TempDir(), "config")
			if c.config != "" {
				if err := os.WriteFile(config, []byte(c.config), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			code := run(entries, []string{"_go-cache-trim", config},
				&call{stdout: &stdout, stderr: &stderr, frame: readFrame(nil), store: bigCacheStore{}})
			out := strings.TrimPrefix(stdout.String(), "go cache: 8.0 GB in "+dir+", ")
			if code != c.code || out != c.out || !strings.Contains(stderr.String(), c.err) || c.err == "" && stderr.Len() > 0 {
				t.Errorf("code %d, stdout %q, stderr %q; want %d, %q, %q", code, out, stderr.String(), c.code, c.out, c.err)
			}
			if left, err := os.ReadDir(filepath.Join(dir, "0a")); err != nil || len(left) != c.left {
				t.Errorf("%d entries left (%v), want %d", len(left), err, c.left)
			}
		})
	}
	if got := runFixture(t, nil, "", "_go-cache-trim"); got.code != exitUsage || !strings.Contains(got.stderr, goCacheUsage) {
		t.Errorf("no argument: code %d, stderr %q; want %d and the usage", got.code, got.stderr, exitUsage)
	}
}
