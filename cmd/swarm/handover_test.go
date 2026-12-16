package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// handoverTestGh is the gh stub: it logs the folder it runs in to $HO/gh-dir and prints one open PR.
const handoverTestGh = `#!/bin/sh
pwd -P > "$HO/gh-dir"
echo '[{"number":7,"title":"Add s1","headRefName":"story/s1","isDraft":false,"url":"https://github.com/o/r/pull/7"}]'
`

// handoverTestHerdr is the herdr stub: it prints $HO/agents.
const handoverTestHerdr = `#!/bin/sh
cat "$HO/agents"
`

// handoverTestAgents is herdr's list of one agent, in a pane the project's state/ names.
const handoverTestAgents = `{"result":{"agents":[{"name":"s1","pane_id":"w1:p1"}]}}`

// handoverMust fails the test at once on err, with what the call printed.
func handoverMust(t *testing.T, err error, said ...string) {
	t.Helper()
	if err != nil {
		t.Fatal(err, strings.Join(said, ""))
	}
}

// handoverRead is the file at path, failing the test when it cannot be read.
func handoverRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	handoverMust(t, err)
	return string(data)
}

// handoverProject is a project in git under a new root, its board docs/ with one story committed, then a
// second story and docs/notes.md left untracked, and a .swarm/ that names pane w1:p1. gh and herdr are
// stubs first on PATH, and the test's cwd is the root, outside the project. It gives the root, the
// project and an environment that hands both over as bin/swarm.sh's frame does, the die file as given.
func handoverProject(t *testing.T, dieFile string) (root, proj string, environ []string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	handoverMust(t, err)
	proj = filepath.Join(root, "proj")
	for _, d := range []string{"docs/stories", ".swarm/state", ".claude/swarm"} {
		handoverMust(t, os.MkdirAll(filepath.Join(proj, d), 0o700))
	}
	for p, text := range map[string]string{"docs/stories/s1.md": "# s1\n", ".gitignore": ".swarm/\n", ".claude/swarm/config": ""} {
		handoverMust(t, os.WriteFile(filepath.Join(proj, p), []byte(text), 0o600))
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-qm", "one"}} {
		out, err := exec.Command("git", append([]string{"-C", proj}, args...)...).CombinedOutput()
		handoverMust(t, err, string(out))
	}
	for p, text := range map[string]string{"docs/stories/s2.md": "# s2\n", "docs/notes.md": "not the board's\n",
		".swarm/state/build": "w1:p1 s1\n", "agents": handoverTestAgents} {
		dir := proj
		if p == "agents" {
			dir = root
		}
		handoverMust(t, os.WriteFile(filepath.Join(dir, p), []byte(text), 0o600))
	}
	bin := filepath.Join(root, "bin")
	handoverMust(t, os.Mkdir(bin, 0o700))
	for name, text := range map[string]string{"gh": handoverTestGh, "herdr": handoverTestHerdr} {
		handoverMust(t, os.WriteFile(filepath.Join(bin, name), []byte(text), 0o700))
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HO", root)
	t.Setenv("SWARM_DASH_NOW", "1767323045")
	t.Chdir(root)
	return root, proj, []string{"SWARMDEV_PROJECT=" + proj, "SWARMDEV_BOARD=" + filepath.Join(proj, "docs"),
		"SWARMDEV_BOARD_PATHS=docs/stories/\ndocs/epics/", "SWARMDEV_DIE_FILE=" + dieFile}
}

// If the entry stops handing Report the frame's board paths, board.patch takes docs/notes.md, which no
// board path names; if gh runs anywhere but the frame's project (gh.Host's Dir unset), gh-dir names the
// cwd; if HERDR_ENV or the clock go unread, snapshot.md loses the agent or the time. Each goes red.
func TestHandoverEntry(t *testing.T) {
	root, proj, environ := handoverProject(t, "")
	t.Setenv("HERDR_ENV", "1")
	out := filepath.Join(root, "h")
	got := runFixture(t, environ, "", "handover", out)
	line := "handover: wrote " + out + " (swarm/, board.patch, snapshot.md, RESTORE.md); 0 session logs left out, 1 paths skipped\n"
	if got.code != 0 || got.stdout != line || got.stderr != "" {
		t.Fatalf("handover: code %d, stdout %q, stderr %q; want 0, %q, nothing", got.code, got.stdout, got.stderr, line)
	}
	if patch := handoverRead(t, filepath.Join(out, "board.patch")); !strings.Contains(patch, "+++ b/docs/stories/s2.md") || strings.Contains(patch, "notes.md") {
		t.Errorf("board.patch takes the board paths' new story and nothing else of docs/; it is:\n%s", patch)
	}
	if dir := handoverRead(t, filepath.Join(root, "gh-dir")); dir != proj+"\n" {
		t.Errorf("gh ran in %q, want the project %q", dir, proj)
	}
	snapshot := handoverRead(t, filepath.Join(out, "snapshot.md"))
	for _, want := range []string{"Taken 2026-01-02 03:04 UTC from " + proj, "- #7 Add s1 (story/s1, open) https://github.com/o/r/pull/7\n", "- s1, pane w1:p1\n"} {
		if !strings.Contains(snapshot, want) {
			t.Errorf("snapshot.md lacks %q:\n%s", want, snapshot)
		}
	}
}

// If SWARM_HANDOVER_WAIT stops being read, or is read other than as within reads its seconds (at least
// 1), or the bound without it is not HANDOVER_WAIT's 60 s, this goes red.
func TestHandoverBound(t *testing.T) {
	for v, want := range map[string]time.Duration{"": 60 * time.Second, "7": 7 * time.Second, "0.2": time.Second, "2.5": 2500 * time.Millisecond} {
		got := handoverBound(func(k string) string {
			if k == "SWARM_HANDOVER_WAIT" {
				return v
			}
			return "wrong"
		})
		if got != want {
			t.Errorf("SWARM_HANDOVER_WAIT=%q: bound %v, want %v", v, got, want)
		}
	}
}

// If a copy that failed loses its own error, prints it in another form, or puts it in the die file in
// place of handover_report's line, this goes red: herdr's list is one object, which Write cannot
// loop over, and bash printed Write's error as the _handover entry's line, then its own.
func TestHandoverCopyFailure(t *testing.T) {
	die := filepath.Join(t.TempDir(), "die")
	root, _, environ := handoverProject(t, die)
	handoverMust(t, os.WriteFile(filepath.Join(root, "agents"), []byte(`{"result":{"agents":{"name":"s1","pane_id":"w1:p1"}}}`), 0o600))
	t.Setenv("HERDR_ENV", "1")
	out := filepath.Join(root, "h")
	got := runFixture(t, environ, "", "handover", out)
	line := "handover: copying into " + out + " failed; delete it before you try again"
	stderr := "swarm: _handover: handover cannot write a note from this: a loop over a value that is no list\nswarm: " + line + "\n"
	if got.code != 1 || got.stdout != "" || got.stderr != stderr {
		t.Errorf("handover: code %d, stdout %q, stderr %q; want 1, nothing, %q", got.code, got.stdout, got.stderr, stderr)
	}
	if logged := handoverRead(t, die); logged != line+"\n" {
		t.Errorf("the die file holds %q, want %q", logged, line+"\n")
	}
}

// If the entry runs on with SWARMDEV_BOARD_PATHS unset, which only a run outside bin/swarm.sh's
// binary_run leaves, it would take the board's whole folder for the patch: it must stop first, making
// no out folder.
func TestHandoverNeedsBoardPaths(t *testing.T) {
	root, _, environ := handoverProject(t, "")
	var frame []string
	for _, kv := range environ {
		if !strings.HasPrefix(kv, "SWARMDEV_BOARD_PATHS=") {
			frame = append(frame, kv)
		}
	}
	out := filepath.Join(root, "h")
	got := runFixture(t, frame, "", "handover", out)
	want := "swarm: SWARMDEV_BOARD_PATHS is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh\n"
	if _, err := os.Stat(out); got.code != 1 || got.stderr != want || err == nil {
		t.Errorf("handover: code %d, stderr %q, out folder stat %v; want 1, %q, none", got.code, got.stderr, err, want)
	}
}
