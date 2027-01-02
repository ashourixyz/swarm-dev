package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// tidyStoreStuck is the real store, but it removes no store that was moved aside.
type tidyStoreStuck struct{ store.Files }

func (s tidyStoreStuck) Remove(path string) error {
	if strings.Contains(path, "store.db.damaged-") {
		return errors.New("the disk refused")
	}
	return s.Files.Remove(path)
}

// tidy --yes removes a store that was moved aside 31 days ago and says so. If plain tidy removed or named
// it, or a removal that fails was silent or changed tidy's exit, a case goes red.
func TestTidyRemovesAnOldStoreMovedAside(t *testing.T) {
	const failed = "warning: tidy: a store that was moved aside could not be removed: the disk refused\n"
	for _, c := range []struct {
		name    string
		args    []string
		stuck   bool
		removes bool
		warns   string
	}{
		{"--yes", []string{"--yes"}, false, true, ""},
		{"the list form", nil, false, false, ""},
		{"--yes with a removal that fails", []string{"--yes"}, true, false, failed},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := tidyCmdSetup(t)
			name := ".swarm/store.db.damaged-" + time.Now().UTC().Add(-31*24*time.Hour).Format("20060102T150405Z")
			path := filepath.Join(w.proj, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			tidyCmdWrite(t, path, "a damaged store", 0o600)
			var stdout, stderr bytes.Buffer
			run := &call{stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, store: store.Files{},
				frame: readFrame(tidyCmdFrame(w, "HERDR_ENV=1", "HERDR_PANE_ID=w:1"))}
			if c.stuck {
				run.store = tidyStoreStuck{}
			}
			if code := runTidy(run, c.args, (&tidyCmdCloses{}).closers()); code != 0 || stderr.String() != c.warns {
				t.Errorf("code %d, stderr %q; want 0, %q", code, stderr.String(), c.warns)
			}
			want := "store: removed " + name + ", moved aside 31 days ago\n"
			if said := strings.Contains(stdout.String(), want); said != c.removes || !c.removes && strings.Contains(stdout.String(), "store.db") {
				t.Errorf("stdout %q; want the line %q: %v", stdout.String(), want, c.removes)
			}
			if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) != c.removes {
				t.Errorf("the file gives %v; want it gone: %v", err, c.removes)
			}
		})
	}
}
