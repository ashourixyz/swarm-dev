package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentrecord"
	"github.com/redscaresu/swarm-dev/internal/boardlock"
)

// recordAgentStore is the real store, which runs held after each read of a lock's holder file: a take's
// look at a lock another writer holds.
type recordAgentStore struct {
	store.Files
	held func()
}

func (s recordAgentStore) ReadFile(path string) ([]byte, error) {
	data, err := s.Files.ReadFile(path)
	if filepath.Base(path) == boardlock.HolderName {
		s.held()
	}
	return data, err
}

// If a start's record took no lock on agents.tsv, or went on while another writer held it, that writer's
// replace of the log would drop the line, and nothing would know the agent ran; if a lock held past the
// wait wrote anyway, or gave up in other words, the user would not know what to remove: this goes red.
func TestRecordAgentForAHeldLock(t *testing.T) {
	for _, c := range []struct {
		name, wait string
		released   bool // the holder lets go once the take has looked twice
	}{{"let go while it waits", "60", true}, {"held past the wait", "0", false}} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			log := filepath.Join(dir, "agents.tsv")
			lock, version := log+agentrecord.LockSuffix, filepath.Join(dir, "versions", "s1-builder")
			nextTestWrite(t, dir+recordAgentPluginJSON, `{"name": "swarm-dev", "version": "9.8.7"}`)
			stateHeldLock(t, lock, os.Getpid(), "drop-rung")
			t.Setenv(stateLockWaitVar, c.wait)
			looks := 0
			st := recordAgentStore{held: func() {
				if looks++; !c.released || looks != 2 {
					return
				}
				if text, err := os.ReadFile(log); !os.IsNotExist(err) {
					t.Errorf("agents.tsv while another writer holds its lock: %q, %v; want none", text, err)
				}
				if err := os.RemoveAll(lock); err != nil {
					t.Error(err)
				}
			}}
			var stderr bytes.Buffer
			call := &call{stdout: &bytes.Buffer{}, stderr: &stderr, store: st,
				frame: frame{project: dir, home: dir, agentsLog: log, env: map[string]string{frameEnvVersionsDir: filepath.Dir(version)}}}
			before := time.Now().Format(time.DateOnly)
			err := recordAgentFor(call, agentrecord.Agent{Role: "code", Name: "s1-builder", Kind: "claude", Model: "opus", Effort: "high", Session: "u-1"})
			if looks == 0 {
				t.Error("the record never looked at the held lock")
			}
			got, _ := os.ReadFile(log)
			if !c.released {
				want := "board state: " + log + " is locked (" + lock + " is still there after 0s); if no swarm.sh is writing it, remove " + lock + " and run this again"
				if err == nil || err.Error() != want {
					t.Errorf("a lock held past the wait gave %v, want %q", err, want)
				}
				if _, err := os.Stat(version); len(got) != 0 || !os.IsNotExist(err) {
					t.Errorf("it wrote agents.tsv %q and the version file (%v), want neither", got, err)
				}
				return
			}
			if err != nil || stderr.Len() != 0 {
				t.Fatalf("a lock let go gave %v, stderr %q; want nil and nothing", err, stderr.String())
			}
			day, line, _ := strings.Cut(string(got), "\t")
			if after := time.Now().Format(time.DateOnly); line != "code\ts1-builder\tclaude\topus\thigh\tu-1\n" || day != before && day != after {
				t.Errorf("agents.tsv is %q, want one line dated %s", got, after)
			}
			if text, err := os.ReadFile(version); err != nil || strings.TrimSpace(string(text)) != "9.8.7" {
				t.Errorf("the version file is %q, %v; want 9.8.7", text, err)
			}
			if _, err := os.Stat(lock); !os.IsNotExist(err) {
				t.Errorf("stat of the lock after the record: %v, want it gone", err)
			}
		})
	}
}
