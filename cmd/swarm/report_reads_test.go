package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// keptAge is the max age the kept form is given here: long enough that a form that waited on a lock
// would plainly overrun keptBound, short enough that such a run still ends.
const (
	keptAge   = "20"
	keptBound = 5 * time.Second
)

// keptRead is the kept form's read in these tests.
var keptRead = []string{"gh", "pr", "list", "-R", "o/r1"}

// keptPath is the poll cache's file for keptRead in dir, ending in ext: as the cache names it, the
// sha256 of the read's form, [argv, ""].
func keptPath(dir, ext string) string {
	sum := sha256.Sum256([]byte(merge.Dumps([]any{toAny(keptRead), ""})))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+ext)
}

func toAny(words []string) []any {
	out := make([]any, len(words))
	for i, w := range words {
		out[i] = w
	}
	return out
}

// runKept runs the kept form on keptRead in dir and gives its exit, its stdout and how long it took.
func runKept(t *testing.T, dir string) (int, string, time.Duration) {
	t.Helper()
	var out, errs bytes.Buffer
	c := &call{
		args:  append([]string{dir, keptAge, pollSeparator}, keptRead...),
		stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
	}
	start := time.Now()
	code := reportReads(c)
	return code, out.String(), time.Since(start)
}

// If the kept form waited while another live reader holds the read's lock, a report past its
// deadline would wait on that reader for each read: this goes red on the time it took.
func TestReportKeptGivesUpOnAHeldLock(t *testing.T) {
	dir := t.TempDir()
	// This test's own pid is alive, so the lock is held by a live reader.
	if err := os.WriteFile(keptPath(dir, ".lock"), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, took := runKept(t, dir)
	if code != notKept || out != "" || took > keptBound {
		t.Errorf("kept form = exit %d, %q after %s; want exit %d, nothing, within %s", code, out, took, notKept, keptBound)
	}
}

// If the kept form did not give a kept answer, a report past its deadline would name a read it had
// the answer to: this goes red.
func TestReportKeptGivesAKeptAnswer(t *testing.T) {
	dir := t.TempDir()
	at := float64(time.Now().UnixNano()) / float64(time.Second)
	entry := `{"form": ` + merge.Dumps([]any{toAny(keptRead), ""}) + `, "at": ` + merge.Dumps(at) + `, "out": "3 abc story/s1\n"}`
	if err := os.WriteFile(keptPath(dir, ".json"), []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := runKept(t, dir); code != 0 || out != "3 abc story/s1\n" {
		t.Errorf("kept form = exit %d, %q; want exit 0, the kept answer", code, out)
	}
}
