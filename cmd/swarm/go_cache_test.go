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

// goCacheProject is a project whose go.mod names module.
func goCacheProject(t *testing.T, dir, module string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+module+"\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// goCacheLeft is how many entries goCacheFixture's cache at dir still holds.
func goCacheLeft(t *testing.T, dir string) int {
	t.Helper()
	left, err := os.ReadDir(filepath.Join(dir, "0a"))
	if err != nil {
		t.Fatal(err)
	}
	return len(left)
}

// goCacheEvents is project's go-cache-trim lines in events.tsv.
func goCacheEvents(t *testing.T, project string) []string {
	t.Helper()
	log, err := os.ReadFile(filepath.Join(project, ".swarm", "events.tsv"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for line := range strings.Lines(string(log)) {
		if strings.Contains(line, "\tgo-cache-trim\t") {
			out = append(out, line)
		}
	}
	return out
}

// goCacheOver is the line of a trim of goCacheFixture's 8 entries at dir, under go_cache_gb = 4.
func goCacheOver(dir string) string {
	return "go cache: 8.0 GB in " + dir + ", over go_cache_gb = 4: freed 5.0 GB (5 entries, the longest unused first), leaving 3.0 GB"
}

// If the trim stopped reading the frame's go_cache_gb, trimmed with 0 or a bad value set, or stopped
// removing the entries it says it freed, a case goes red.
func TestGoCacheTrim(t *testing.T) {
	for _, c := range []struct {
		name, limit, err string
		left             int
	}{
		{"over the limit", "4", "", 3},
		{"under the limit", "30", "", 8},
		{"a number past an int64 is a high limit", "99999999999999999999", "", 8},
		{"0 trims nothing", "0", "", 8},
		{"a bad value trims nothing", "lots", "warning: tidy: the trim of go's build cache failed: go_cache_gb: ", 8},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, project := goCacheFixture(t, 8), t.TempDir()
			goCacheProject(t, project, "github.com/redscaresu/swarm-dev")
			var stdout, stderr bytes.Buffer
			goCacheTrim(&call{stdout: &stdout, stderr: &stderr, store: bigCacheStore{},
				frame: readFrame([]string{"SWARMDEV_PROJECT=" + project, "SWARMDEV_CFG_go_cache_gb=" + c.limit, "SWARMDEV_SRC_go_cache_gb=config"})})
			want := ""
			if c.left < 8 {
				want = goCacheOver(dir) + "\n"
			}
			if stdout.String() != want || !strings.HasPrefix(stderr.String(), c.err) || c.err == "" && stderr.Len() > 0 {
				t.Errorf("stdout %q, stderr %q; want %q, %q", stdout.String(), stderr.String(), want, c.err)
			}
			if left := goCacheLeft(t, dir); left != c.left {
				t.Errorf("%d entries left, want %d", left, c.left)
			}
		})
	}
}

// tidy --yes trims a cache past go_cache_gb in swarm-dev's own project alone, prints the line and logs
// it. If it trimmed for a project with another module, or in the list form, or logged no event, or a
// trim that fails changed tidy's exit, a case goes red.
func TestTidyTrimsTheGoCache(t *testing.T) {
	own := "github.com/redscaresu/swarm-dev"
	for _, c := range []struct {
		name, module, limit string
		args                []string
		trims, warns        bool
	}{
		{"--yes in swarm-dev's own project", own, "4", []string{"--yes"}, true, false},
		{"--yes in a project whose module only starts the same", own + "-site", "4", []string{"--yes"}, false, false},
		{"the list form", own, "4", nil, false, false},
		{"--yes with a trim that fails", own, "lots", []string{"--yes"}, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, dir := tidyCmdSetup(t), goCacheFixture(t, 8)
			t.Setenv("HERDR_PANE_ID", "w:1") // the event line's pane, read from the process
			goCacheProject(t, w.proj, c.module)
			var stdout, stderr bytes.Buffer
			code := runTidy(&call{stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, store: bigCacheStore{},
				frame: readFrame(tidyCmdFrame(w, "HERDR_ENV=1", "HERDR_PANE_ID=w:1",
					"SWARMDEV_CFG_go_cache_gb="+c.limit, "SWARMDEV_SRC_go_cache_gb=config"))}, c.args, (&tidyCmdCloses{}).closers())
			if code != 0 || strings.Contains(stderr.String(), "build cache failed") != c.warns || !c.warns && stderr.Len() > 0 {
				t.Errorf("code %d, stderr %q; want 0 and a warning %v", code, stderr.String(), c.warns)
			}
			left, line := 8, goCacheOver(dir)
			if c.trims {
				left = 3
			}
			if got := goCacheLeft(t, dir); got != left {
				t.Errorf("%d entries left, want %d", got, left)
			}
			if got := strings.HasSuffix(stdout.String(), "\n"+line+"\n"); got != c.trims || !c.trims && strings.Contains(stdout.String(), "go cache:") {
				t.Errorf("stdout %q; want it to end with the trim's line: %v", stdout.String(), c.trims)
			}
			logged := goCacheEvents(t, w.proj)
			if !c.trims && len(logged) != 0 || c.trims && (len(logged) != 1 || !strings.Contains(logged[0], "\tgo-cache-trim\t-\tw:1\t"+line)) {
				t.Errorf("events.tsv's go-cache-trim lines are %q; want the trim's line: %v", logged, c.trims)
			}
		})
	}
}
