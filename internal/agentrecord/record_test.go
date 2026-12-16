package agentrecord

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// recordTestDay is the date testdata/bash was recorded on: bash's record_agent run with date stubbed
// to print it, plugin.json as SWARM_HOME's, and the two starts recordTestAgents lists.
var recordTestDay = time.Date(2026, 12, 16, 23, 59, 0, 0, time.UTC)

var recordTestAgents = []Agent{
	{Role: "code-opus", Name: "s1-builder", Kind: "claude", Model: "opus", Effort: "high", Session: "sess-1"},
	{Role: "review", Name: "s1-review", Kind: "codex", Model: "gpt-5", Effort: "high"},
}

// recordTestLock is a Lock that takes path with one mkdir and logs each take and release.
type recordTestLock struct {
	log  []string
	fail error
}

func (l *recordTestLock) take(path string, wait time.Duration) (func() error, error) {
	if l.fail != nil {
		return nil, l.fail
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		return nil, err
	}
	l.log = append(l.log, "take "+filepath.Base(path)+" "+wait.String())
	return func() error {
		l.log = append(l.log, "release")
		return os.Remove(path)
	}, nil
}

// recordTestRead is path's text, failing the test when it cannot be read.
func recordTestRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// recordTestGone fails the test when anything is at path.
func recordTestGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s is there (%v), want nothing", path, err)
	}
}

func recordTestPaths(dir string) Paths {
	return Paths{Log: dir + "/.swarm/agents.tsv", VersionsDir: dir + "/.swarm/versions", PluginJSON: "testdata/bash/plugin.json", Wait: 10 * time.Second}
}

// TestRecordWritesWhatBashWrote: two starts, one with no session, write agents.tsv and each versions
// file byte for byte as bash's record_agent did, each line under the log's lock.
func TestRecordWritesWhatBashWrote(t *testing.T) {
	dir := t.TempDir()
	lock := &recordTestLock{}
	d := Deps{Store: store.Files{}, Lock: lock.take, Now: func() time.Time { return recordTestDay }}
	for _, a := range recordTestAgents {
		if err := Record(d, recordTestPaths(dir), a); err != nil {
			t.Fatalf("Record(%s): %v", a.Name, err)
		}
	}
	if want, got := recordTestRead(t, "testdata/bash/agents.tsv"), recordTestRead(t, dir+"/.swarm/agents.tsv"); got != want {
		t.Errorf("agents.tsv = %q, bash wrote %q", got, want)
	}
	for _, a := range recordTestAgents {
		if want, got := recordTestRead(t, "testdata/bash/versions/"+a.Name), recordTestRead(t, dir+"/.swarm/versions/"+a.Name); got != want {
			t.Errorf("versions/%s = %q, bash wrote %q", a.Name, got, want)
		}
	}
	if want := []string{"take agents.tsv.lock 10s", "release", "take agents.tsv.lock 10s", "release"}; !slices.Equal(lock.log, want) {
		t.Errorf("lock calls = %q, want %q", lock.log, want)
	}
	recordTestGone(t, dir+"/.swarm/agents.tsv.lock")
}

// TestRecordLockFails: a take that fails writes nothing, and its error wraps ErrLock and the Lock's.
func TestRecordLockFails(t *testing.T) {
	dir := t.TempDir()
	held := errors.New("held")
	lock := &recordTestLock{fail: held}
	err := Record(Deps{Store: store.Files{}, Lock: lock.take, Now: time.Now}, recordTestPaths(dir), recordTestAgents[0])
	if !errors.Is(err, ErrLock) || !errors.Is(err, held) {
		t.Errorf("Record's error = %v, want one wrapping ErrLock and the Lock's", err)
	}
	recordTestGone(t, dir+"/.swarm/agents.tsv")
	recordTestGone(t, dir+"/.swarm/versions")
}

// TestRecordNoVersion: a plugin.json that cannot be read, or names no version, still records the line
// and leaves the last versions file as it was.
func TestRecordNoVersion(t *testing.T) {
	for name, plugin := range map[string]string{"missing": "", "no version": `{"name": "swarm-dev"}`} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			p := recordTestPaths(dir)
			p.PluginJSON = dir + "/plugin.json"
			if plugin != "" {
				if err := os.WriteFile(p.PluginJSON, []byte(plugin), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.MkdirAll(p.VersionsDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p.VersionsDir+"/s1-builder", []byte("0.40.0\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			lock := &recordTestLock{}
			if err := Record(Deps{Store: store.Files{}, Lock: lock.take, Now: func() time.Time { return recordTestDay }}, p, recordTestAgents[0]); err != nil {
				t.Fatalf("Record: %v", err)
			}
			if got, want := recordTestRead(t, p.Log), "2026-12-16\tcode-opus\ts1-builder\tclaude\topus\thigh\tsess-1\n"; got != want {
				t.Errorf("agents.tsv = %q, want %q", got, want)
			}
			if got := recordTestRead(t, p.VersionsDir+"/s1-builder"); got != "0.40.0\n" {
				t.Errorf("versions/s1-builder = %q, want the last one kept", got)
			}
		})
	}
}

// TestRecordAppendFails: a line not written is Record's error, and the lock is still let go of.
func TestRecordAppendFails(t *testing.T) {
	dir := t.TempDir()
	p := recordTestPaths(dir)
	if err := os.MkdirAll(p.Log, 0o755); err != nil { // a folder where the log should be
		t.Fatal(err)
	}
	lock := &recordTestLock{}
	err := Record(Deps{Store: store.Files{}, Lock: lock.take, Now: time.Now}, p, recordTestAgents[0])
	if err == nil || errors.Is(err, ErrLock) {
		t.Errorf("Record's error = %v, want the append's", err)
	}
	if want := []string{"take agents.tsv.lock 10s", "release"}; !slices.Equal(lock.log, want) {
		t.Errorf("lock calls = %q, want %q", lock.log, want)
	}
}
