package sqlite

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/requests"
)

// requestsExpireRun fails unless RequestsExpire at now deletes removed requests and leaves those with the lines left.
func requestsExpireRun(t *testing.T, r Record, now time.Time, removed int64, left ...string) {
	t.Helper()
	if got, err := r.RequestsExpire(now); got != removed || err != nil {
		t.Errorf("RequestsExpire gives %d, %v; want %d and no error", got, err, removed)
	}
	var lines []string
	for _, q := range requestsTestAll(t, r) {
		lines = append(lines, q.Line)
	}
	if !slices.Equal(lines, left) {
		t.Errorf("the store holds the requests %q, want %q", lines, left)
	}
}

// If a request went a millisecond before its 30 days or stayed at them, an open one went for its age, or a
// write ran with nothing due, this goes red.
func TestRequestsExpireAtThirtyDays(t *testing.T) {
	r := requestsTestRecord(t)
	all := requestsTestAdd(t, r, "open", "first", "second")
	ended := requestsTestAt.Add(time.Hour)
	for i, q := range all[1:] {
		if err := r.RequestEnd(q, requests.Dropped, ended.Add(time.Duration(i)*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	}
	due := ended.Add(30 * 24 * time.Hour)
	lock := filepath.Join(r.Project, lockFile)
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	requestsExpireRun(t, r, due.Add(-time.Millisecond), 0, "open", "first", "second")
	if _, err := os.Stat(lock); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("with nothing due the store's lock gives %v, want none, as each write makes one", err)
	}
	requestsExpireRun(t, r, due, 1, "open", "second")
	requestsExpireRun(t, r, due.AddDate(10, 0, 0), 1, "open")
}

// If the words of a request that was deleted stayed in a file of the store, while another process has the
// store open, this goes red.
func TestRequestsExpireOverwritesTheLine(t *testing.T) {
	const marker = "marker-of-an-old-request"
	r := requestsTestRecord(t)
	all := requestsTestAdd(t, r, "kept", marker)
	if err := r.RequestEnd(all[1], requests.Dropped, requestsTestAt); err != nil {
		t.Fatal(err)
	}
	checkTestExec(t, r, "CREATE TABLE rows (v TEXT)") // the second process writes there as it ends
	if len(fileHolding(t, r, marker)) == 0 {
		t.Fatal("no file of the store holds the marker before the delete, so this test shows nothing")
	}
	other := lockStart(t, r, lockWriter)
	requestsExpireRun(t, r, requestsTestAt.AddDate(0, 0, 31), 1, "kept")
	if names := fileHolding(t, r, marker); len(names) != 0 {
		t.Errorf("the marker is still in %q after its request was deleted", names)
	}
	other.end()
}

// If a request that is due had a damaged store moved aside, where the damage is on a page of another table,
// this goes red: the open requests would go with it.
func TestRequestsExpireLeavesADamagedStore(t *testing.T) {
	r := requestsTestRecord(t)
	all := requestsTestAdd(t, r, "open", "old")
	if err := r.RequestEnd(all[1], requests.Dropped, requestsTestAt); err != nil {
		t.Fatal(err)
	}
	checkTestExec(t, r, `CREATE TABLE rows (v TEXT);
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 600) INSERT INTO rows SELECT printf('%0100d', i) FROM n`)
	repairTestPage(t, r)
	before := repairTestAll(t, r)
	requestsTestAll(t, r) // fails the test when the damage reaches the requests
	if removed, err := r.RequestsExpire(requestsTestAt.AddDate(0, 0, 31)); removed != 0 || err == nil || !strings.HasPrefix(err.Error(), File+" is damaged: ") {
		t.Errorf("RequestsExpire gives %d, %v; want 0 and an error that says the store is damaged", removed, err)
	}
	repairTestSame(t, r, before)
}
