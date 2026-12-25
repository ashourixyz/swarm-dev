package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// If _session-dir stops printing the folder on its own line with exit 0, prints anything or exits 0 for
// a folder in a plugin copy, writes a file, or takes the wrong number of arguments: this goes red. It
// runs with no frame, as the hook's wrapper runs it.
func TestSessionDirEntry(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proj, cache := root+"/proj", root+"/home/.claude/plugins/cache/p"
	for _, dir := range []string{proj, cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := runFixture(t, nil, "", "_session-dir", root, proj, "", root+"/home"); got.code != 0 || got.stdout != proj+"\n" ||
		got.stderr != "" || len(got.writes) != 0 {
		t.Errorf("_session-dir for a project: code %d, stdout %q, stderr %q, writes %q; want 0 and %q", got.code, got.stdout, got.stderr, got.writes, proj+"\n")
	}
	if got := runFixture(t, nil, "", "_session-dir", cache, "", "", root+"/home"); got.code != 1 || got.stdout != "" || got.stderr != "" {
		t.Errorf("_session-dir in the plugin cache: code %d, stdout %q, stderr %q; want 1 and nothing", got.code, got.stdout, got.stderr)
	}
	for _, args := range [][]string{nil, {proj, "", ""}, {proj, "", "", "", ""}} {
		got := runFixture(t, nil, "", append([]string{"_session-dir"}, args...)...)
		if got.code != exitUsage || !strings.Contains(got.stderr, sessionDirUsage) || got.stdout != "" {
			t.Errorf("_session-dir %q: code %d, stdout %q, stderr %q; want %d and the usage line", args, got.code, got.stdout, got.stderr, exitUsage)
		}
	}
}
