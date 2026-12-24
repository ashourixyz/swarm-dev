package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// upgradeStatusTestHerdr puts a herdr on PATH that runs script for `herdr agent list`.
func upgradeStatusTestHerdr(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	nextTestWrite(t, filepath.Join(bin, "herdr"), "#!/bin/sh\n[ \"$*\" = \"agent list\" ] || exit 1\n"+script+"\n")
	if err := os.Chmod(filepath.Join(bin, "herdr"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// upgradeStatusTestScene is a project in dir whose plugin is on 0.1.0 and whose upgrade.pid holds
// pid with scope e and log upgrade-0.2.0.log. Stories b1 and b2 are of epic e, x of another. herdr's
// panes hold b1 (on 0.1.0), b2 (no version recorded), review-b1 (on 0.2.0) and x (on 0.1.0), all old
// but review-b1 against the log's version, and every one but review-b1 new against the plugin's.
func upgradeStatusTestScene(t *testing.T, dir, pid string) []string {
	t.Helper()
	nextTestWrite(t, filepath.Join(dir, ".claude-plugin", "plugin.json"), `{"name": "swarm-dev", "version": "0.1.0"}`+"\n")
	nextTestWrite(t, filepath.Join(dir, ".swarm", "upgrade.pid"), pid+" e "+dir+"/.swarm/upgrade-0.2.0.log\n")
	for slug, epic := range map[string]string{"b1": "e", "b2": "e", "x": "other"} {
		nextTestWrite(t, filepath.Join(dir, "docs", "stories", slug+".md"), "---\nepic: "+epic+"\n---\n")
	}
	agents := ""
	for _, n := range []string{"b1", "b2", "review-b1", "x"} {
		agents += "t\tbuild\t" + n + "\tclaude\ts\tp\tw\n"
	}
	nextTestWrite(t, filepath.Join(dir, ".swarm", "agents.tsv"), agents)
	nextTestWrite(t, filepath.Join(dir, ".swarm", "state", "rec"), "w1:p1 b1\nw1:p2 b2\nw1:p3 review-b1\nw1:p4 x\n")
	for n, v := range map[string]string{"b1": "0.1.0", "review-b1": "0.2.0", "x": "0.1.0"} {
		nextTestWrite(t, filepath.Join(dir, ".swarm", "versions", n), v+"\n")
	}
	return append(lockFrame(dir), "SWARMDEV_STATE_DIR="+dir+"/.swarm/state", "SWARMDEV_VERSIONS_DIR="+dir+"/.swarm/versions",
		"SWARMDEV_AGENTS_LOG="+dir+"/.swarm/agents.tsv")
}

// upgradeStatusTestList is herdr's agent list over the scene's four panes.
const upgradeStatusTestList = `printf '%s\n' '{"result":{"agents":[{"name":"b1","pane_id":"w1:p1"},{"name":"b2","pane_id":"w1:p2"},` +
	`{"name":"review-b1","pane_id":"w1:p3"},{"name":"x","pane_id":"w1:p4"}]}}'`

// If the version came from the plugin's own plugin.json, b1 (on 0.1.0, the plugin's) would read new
// and go unnamed; if the scope were dropped, x would be named; if a dead holder's file counted, status
// would show an upgrade that no longer runs: this goes red. A live holder of scope e prints the three
// lines naming b1 and b2; a dead one prints nothing.
func TestUpgradeStatusHolder(t *testing.T) {
	pidLockTestPS(t)
	upgradeStatusTestHerdr(t, upgradeStatusTestList)
	dir := t.TempDir()
	env := upgradeStatusTestScene(t, dir, pidLockTestUpgrade)

	got := runFixture(t, env, "", "_upgrade-status")
	want := "\nUpgrade of e running (pid " + pidLockTestUpgrade + ", log " + dir + "/.swarm/upgrade-0.2.0.log)\n" +
		"  still on an old version: b1 b2\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("a live holder of scope e: code %d, stdout %q, stderr %q; want 0, %q, nothing", got.code, got.stdout, got.stderr, want)
	}

	env = upgradeStatusTestScene(t, dir, pidLockTestOther)
	got = runFixture(t, env, "", "_upgrade-status")
	if got.code != 0 || got.stdout != "" {
		t.Errorf("a holder that runs no upgrade: code %d, stdout %q; want 0 and nothing", got.code, got.stdout)
	}
}

// If the entry skipped the holder check, status would print an Upgrade line with no upgrade running,
// beside _old-version's own lines: this goes red. With agents on an older version and no upgrade.pid,
// it prints nothing and exits 0.
func TestUpgradeStatusNoUpgrade(t *testing.T) {
	pidLockTestPS(t)
	upgradeStatusTestHerdr(t, upgradeStatusTestList)
	dir := t.TempDir()
	env := upgradeStatusTestScene(t, dir, pidLockTestUpgrade)
	if err := os.Remove(filepath.Join(dir, ".swarm", "upgrade.pid")); err != nil {
		t.Fatal(err)
	}

	got := runFixture(t, env, "", "_upgrade-status")
	if got.code != 0 || got.stdout != "" || got.stderr != "" {
		t.Errorf("no upgrade running: code %d, stdout %q, stderr %q; want 0 and nothing", got.code, got.stdout, got.stderr)
	}
}

// If herdr's read had no bound, a hung herdr would hold status until its own deadline killed it, with
// no Upgrade line; if a cut read named agents, it would name ones it never read: this goes red. With
// herdr hanging and UPGRADE_READ_MS at 1000, the Upgrade line comes, then none, within 10 s.
func TestUpgradeStatusHungHerdr(t *testing.T) {
	pidLockTestPS(t)
	upgradeStatusTestHerdr(t, "exec sleep 30")
	dir := t.TempDir()
	env := append(upgradeStatusTestScene(t, dir, pidLockTestUpgrade), "SWARM_UPGRADE_READ_MS=1000")

	done := make(chan result, 1)
	go func() { done <- runFixture(t, env, "", "_upgrade-status") }()
	select {
	case got := <-done:
		want := "\nUpgrade of e running (pid " + pidLockTestUpgrade + ", log " + dir + "/.swarm/upgrade-0.2.0.log)\n" +
			"  still on an old version: none\n"
		if got.code != 0 || got.stdout != want {
			t.Errorf("a hung herdr read: code %d, stdout %q; want 0 and %q", got.code, got.stdout, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("_upgrade-status still ran 10 s into a hung herdr read bound at 1 s")
	}
}

// If the entry took arguments it ignored, a caller's mistake would pass unseen: this goes red.
func TestUpgradeStatusUsage(t *testing.T) {
	dir := t.TempDir()
	got := runFixture(t, upgradeStatusTestScene(t, dir, pidLockTestUpgrade), "", "_upgrade-status", "x")
	if want := "swarm: _upgrade-status takes no arguments or -, and was given \"x\"\n"; got.code != exitUsage || got.stderr != want {
		t.Errorf("one argument: code %d, stderr %q; want %d and %q", got.code, got.stderr, exitUsage, want)
	}
}

// With -, herdr's list is stdin, the one bash's upgrade_status pipes from the _next-reads arm, as
// upgrade_list read the arm's list: if the entry read herdr itself, status would make a herdr read its
// report already made, and a report whose herdr is the arm's alone (a status test's, or one cut at its
// deadline) would name no agent; if an empty stdin read as agents, it would name ones never read. Here
// herdr on PATH fails, the list on stdin names b1 and b2, and an empty stdin names none.
func TestUpgradeStatusListOnStdin(t *testing.T) {
	pidLockTestPS(t)
	upgradeStatusTestHerdr(t, "exit 1")
	dir := t.TempDir()
	env := upgradeStatusTestScene(t, dir, pidLockTestUpgrade)
	list := `{"result":{"agents":[{"name":"b1","pane_id":"w1:p1"},{"name":"b2","pane_id":"w1:p2"},` +
		`{"name":"review-b1","pane_id":"w1:p3"},{"name":"x","pane_id":"w1:p4"}]}}` + "\n"
	head := "\nUpgrade of e running (pid " + pidLockTestUpgrade + ", log " + dir + "/.swarm/upgrade-0.2.0.log)\n"
	for _, tc := range []struct{ name, stdin, want string }{
		{"the arm's list", list, head + "  still on an old version: b1 b2\n"},
		{"an empty stdin", "", head + "  still on an old version: none\n"},
	} {
		if got := runFixture(t, env, tc.stdin, "_upgrade-status", "-"); got.code != 0 || got.stdout != tc.want || got.stderr != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, nothing", tc.name, got.code, got.stdout, got.stderr, tc.want)
		}
	}
}
