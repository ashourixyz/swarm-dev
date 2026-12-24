package main

import (
	"os"
	"path/filepath"
	"testing"
)

// upgradePathRoot makes a plugin root at d: an executable bin/swarm.sh beside .claude-plugin/plugin.json.
func upgradePathRoot(t *testing.T, d string) string {
	t.Helper()
	for rel, mode := range map[string]os.FileMode{"bin/swarm.sh": 0o700, ".claude-plugin/plugin.json": 0o600} {
		p := filepath.Join(d, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, mode); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

// If _upgrade-path kept an old root's or a swarm-dev-pre cache root's bin, dropped the shared folder,
// or put another root than its argument first (SWARMDEV_HOME's, the copy that runs), this goes red.
// It writes no file.
func TestUpgradePathPutsTheGivenRootFirst(t *testing.T) {
	d := t.TempDir()
	old := upgradePathRoot(t, filepath.Join(d, "old"))
	pre := upgradePathRoot(t, filepath.Join(d, "cache", "swarm-dev-pre", "swarm-dev", "0.48.9"))
	running := upgradePathRoot(t, filepath.Join(d, "running"))
	shared := filepath.Join(d, "shared")
	if err := os.Mkdir(shared, 0o700); err != nil {
		t.Fatal(err)
	}
	environ := []string{"PATH=" + old + "/bin::" + pre + "/bin:" + shared, "SWARMDEV_HOME=" + running}
	got := runFixture(t, environ, "", "_upgrade-path", "/new")
	want := "/new/bin:" + shared + "\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.writes) != 0 {
		t.Errorf("code %d, stdout %q, stderr %q, writes %v; want 0 and %q", got.code, got.stdout, got.stderr, got.writes, want)
	}
}

// If _upgrade-path ran with no <home>, or with more than one argument, a row goes red.
func TestUpgradePathRefuses(t *testing.T) {
	for _, args := range [][]string{{"_upgrade-path"}, {"_upgrade-path", "/a", "/b"}} {
		got := runFixture(t, []string{"PATH=/usr/bin", "SWARMDEV_HOME=/plugin"}, "", args...)
		if got.code != exitUsage || got.stdout != "" || got.stderr == "" || len(got.writes) != 0 {
			t.Errorf("%q: code %d, stdout %q, stderr %q, writes %v; want %d, no output, one line",
				args, got.code, got.stdout, got.stderr, got.writes, exitUsage)
		}
	}
}
