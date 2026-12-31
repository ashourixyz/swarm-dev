package ghcache_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/cihealth"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// failedLog answers each gh call with log, and counts them.
type failedLog struct {
	log   string
	calls int
}

func (h *failedLog) Run(context.Context, ...string) iface.GhResult {
	h.calls++
	return iface.GhResult{Stdout: []byte(h.log)}
}

// If an empty failed log, one GitHub has not archived yet, were cached, its run's failed tests would never be
// read: the second read asks gh again, and keeps the log it then gets. If a record that cannot be written
// (its place is a folder) left its temp file, the cache would fill with them.
func TestFailedIsNotKept(t *testing.T) {
	dir := t.TempDir()
	host := &failedLog{}
	cache := ghcache.Cache{Store: store.Files{}, Dir: &dir}
	read := func() []string {
		t.Helper()
		st := cihealth.NewState(&report.GH{Host: host, Store: store.Files{}}, store.Files{})
		st.Cache = cache
		_, files, ok, err := st.FailedFiles("o/r", pyjson.Object{{Key: "databaseId", Value: int64(11)}}, 1)
		if err != nil || !ok {
			t.Fatalf("FailedFiles = %v, %v; want a log read", ok, err)
		}
		return files
	}
	kept := filepath.Join(dir, "o--r", "logs", "11-1.json")
	if files := read(); len(files) != 0 {
		t.Errorf("an empty log names %q", files)
	}
	if _, err := os.Stat(kept); !os.IsNotExist(err) {
		t.Errorf("an empty log was cached: %v", err)
	}
	host.log = "test\trun\t2026-10-01T10:04:00.000Z FAIL\texample.com/m/x\t3.012s\n"
	if files := read(); len(files) != 1 || host.calls != 2 {
		t.Errorf("the next read names %q after %d gh calls; want example.com/m/x after 2", files, host.calls)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("a whole log was not cached: %v", err)
	}

	pulls := filepath.Join(dir, "o--r", "pulls")
	if err := os.MkdirAll(filepath.Join(pulls, "1.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	cache.Put(ghcache.Key{Repo: "o/r", Name: "pulls/1"}, pyjson.Object{})
	left, err := os.ReadDir(pulls)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 {
		t.Errorf("a write that failed left %v; want the folder 1.json alone", left)
	}
}
