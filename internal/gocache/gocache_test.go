package gocache

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var now = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

// plenty is a disk with room to spare.
const plenty = 100 * gb

// entry is one of n GB, last used age ago.
func entry(path string, n int64, age time.Duration) iface.GoCacheEntry {
	return iface.GoCacheEntry{Path: path, Bytes: n * gb, Used: now.Add(-age)}
}

// hours is n hours.
func hours(n int) time.Duration { return time.Duration(n) * time.Hour }

// If a trim stopped starting at the limit, took the newest entries first, went on past three quarters of
// the limit, took one a build may be reading, or stopped emptying the cache on a low disk, a case goes red.
func TestPlan(t *testing.T) {
	cache := []iface.GoCacheEntry{entry("new", 4, hours(1)), entry("day", 4, hours(24)), entry("week", 4, hours(168)), entry("three", 4, hours(3))}
	for _, c := range []struct {
		name        string
		limit, free int64
		want        []string
	}{
		{"under the limit", 17 * gb, plenty, nil},
		{"at the limit", 16 * gb, plenty, nil},
		{"just over it: down to 11.25 GB, the oldest first", 15 * gb, plenty, []string{"week", "day"}},
		{"far over it: the entry used an hour ago stays", 1 * gb, plenty, []string{"week", "day", "three"}},
		{"a low disk, under the limit", 17 * gb, LowDisk - 1, []string{"week", "day", "three"}},
		{"a disk with just enough", 17 * gb, LowDisk, nil},
	} {
		var got []string
		for _, e := range Plan(cache, c.limit, c.free, now) {
			got = append(got, e.Path)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: Plan removes %v, want %v", c.name, got, c.want)
		}
	}
}

// fakeCache is a cache in memory. used is each entry's mtime as Lstat reads it, where it differs from the
// one listed; stuck is entries that cannot be removed.
type fakeCache struct {
	iface.GoCacheStore // nil: a method the trim should not call panics
	entries            []iface.GoCacheEntry
	free               int64
	listErr, freeErr   error
	used               map[string]time.Time
	stuck              map[string]error
	removed            []string
}

func (f *fakeCache) GoCacheEntries(string) ([]iface.GoCacheEntry, error) { return f.entries, f.listErr }
func (f *fakeCache) DiskFree(string) (int64, error)                      { return f.free, f.freeErr }
func (f *fakeCache) RemoveAll(path string) error {
	if err := f.stuck[path]; err != nil {
		return err
	}
	f.removed = append(f.removed, path)
	return nil
}
func (f *fakeCache) Lstat(path string) (fs.FileInfo, error) {
	for _, e := range f.entries {
		if e.Path != path {
			continue
		}
		used, moved := f.used[path]
		if !moved {
			used = e.Used
		}
		if used.IsZero() {
			return nil, fs.ErrNotExist
		}
		return fstest.MapFS{"e": &fstest.MapFile{ModTime: used}}.Stat("e")
	}
	return nil, fmt.Errorf("Lstat of %s, which is no entry", path)
}

// If the line stopped saying the size, why it trimmed or what it freed, counted an entry that was used or
// removed since the listing, or a limit of 0 trimmed, a case goes red.
func TestTrim(t *testing.T) {
	old := []iface.GoCacheEntry{entry("a", 4, hours(168)), entry("b", 4, hours(48)), entry("c", 4, hours(24)), entry("d", 4, hours(1))}
	for _, c := range []struct {
		name    string
		cache   fakeCache
		limit   int64
		line    string
		removed []string
	}{
		{"over the limit", fakeCache{entries: old, free: plenty}, 12,
			"go cache: 16.0 GB in /c, over go_cache_gb = 12: freed 8.0 GB (2 entries, the longest unused first), leaving 8.0 GB", []string{"a", "b"}},
		{"within it", fakeCache{entries: old, free: plenty}, 16, "", nil},
		{"a limit of 0 on a low disk", fakeCache{entries: old, free: 1}, 0, "", nil},
		{"a number too large to multiply", fakeCache{entries: old, free: plenty}, 1<<63 - 1, "", nil},
		{"a low disk", fakeCache{entries: old, free: 3 * gb}, 30,
			"go cache: 16.0 GB in /c, with only 3.0 GB of disk free: freed 12.0 GB (3 entries, the longest unused first), leaving 4.0 GB", []string{"a", "b", "c"}},
		{"all in use", fakeCache{entries: old[3:], free: plenty}, 1,
			"go cache: 4.0 GB in /c, over go_cache_gb = 1: freed nothing, as no entry could go (each used in the last 2 hours is kept)", nil},
		{"one used and one gone since the listing", fakeCache{entries: old, free: plenty, used: map[string]time.Time{"a": now, "b": {}}}, 1,
			"go cache: 16.0 GB in /c, over go_cache_gb = 1: freed 4.0 GB (1 entries, the longest unused first), leaving 12.0 GB", []string{"c"}},
		{"no cache", fakeCache{freeErr: fs.ErrNotExist}, 1, "", nil},
	} {
		line, err := Trim(&c.cache, "/c", c.limit, now)
		if line != c.line || err != nil {
			t.Errorf("%s: Trim = %q, %v; want %q", c.name, line, err, c.line)
		}
		if !slices.Equal(c.cache.removed, c.removed) {
			t.Errorf("%s: removed %v, want %v", c.name, c.cache.removed, c.removed)
		}
	}
}

// If an entry that cannot be removed stopped the trim, counted as freed or went unsaid, or a disk that
// cannot be read trimmed anyway, this goes red.
func TestTrimErrors(t *testing.T) {
	denied := errors.New("denied")
	entries := []iface.GoCacheEntry{entry("a", 4, hours(168)), entry("b", 4, hours(48))}
	f := &fakeCache{entries: entries, free: plenty, stuck: map[string]error{"a": denied}}
	line, err := Trim(f, "/c", 1, now)
	if !errors.Is(err, denied) || !strings.Contains(line, "freed 4.0 GB (1 entries") || !slices.Equal(f.removed, []string{"b"}) {
		t.Errorf("one stuck entry: %q, %v, removed %v; want 4.0 GB freed, the error and b removed", line, err, f.removed)
	}
	f = &fakeCache{entries: entries, freeErr: denied}
	if line, err := Trim(f, "/c", 1, now); !errors.Is(err, denied) || line != "" || f.removed != nil {
		t.Errorf("an unread disk: %q, %v, removed %v; want the error alone", line, err, f.removed)
	}
}
