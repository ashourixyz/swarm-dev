package main

import (
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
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
// project and an environment that hands both over as bin/swarm.sh's frame does.
func handoverProject(t *testing.T) (root, proj string, environ []string) {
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
		writeExecutable(t, filepath.Join(bin, name), text)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HO", root)
	t.Setenv("SWARM_DASH_NOW", "1767323045")
	t.Chdir(root)
	return root, proj, []string{"SWARMDEV_PROJECT=" + proj, "SWARMDEV_BOARD=" + filepath.Join(proj, "docs"),
		"SWARMDEV_BOARD_PATHS=docs/stories/\ndocs/epics/"}
}

// If the entry stops handing Report the frame's board paths, board.patch takes docs/notes.md, which no
// board path names; if gh runs anywhere but the frame's project (gh.Host's Dir unset), gh-dir names the
// cwd; if HERDR_ENV or the clock go unread, snapshot.md loses the agent or the time; if a project with no store
// gets a store.db or another line for it, a user looks for what is not there. Each goes red.
func TestHandoverEntry(t *testing.T) {
	root, proj, environ := handoverProject(t)
	t.Setenv("HERDR_ENV", "1")
	out := filepath.Join(root, "h")
	got := runFixture(t, environ, "", "handover", out)
	line := "handover: wrote " + out + " (swarm/, board.patch, snapshot.md, RESTORE.md); 0 session logs left out, 1 paths skipped\n" +
		"handover: no store to copy, as .swarm/store.db is not made yet\n"
	if got.code != 0 || got.stdout != line || got.stderr != "" {
		t.Fatalf("handover: code %d, stdout %q, stderr %q; want 0, %q, nothing", got.code, got.stdout, got.stderr, line)
	}
	if _, err := os.Stat(filepath.Join(out, "swarm/store.db")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("with no store, swarm/store.db's stat gives %v, want none there", err)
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

// If handover leaves the store out, copies another project's, or has RESTORE.md tell the user to copy the
// store, its journal or its lock by hand, this goes red.
func TestHandoverStore(t *testing.T) {
	root, proj, environ := handoverProject(t)
	path := filepath.Join(proj, sqlite.File)
	handoverStoreSQL(t, path, "CREATE TABLE rows (v TEXT); INSERT INTO rows VALUES ('one'), ('two')")
	handoverMust(t, os.WriteFile(path+"-journal", []byte("\x00"), 0o600)) // SQLite takes one that starts so for a finished write's
	handoverMust(t, os.WriteFile(filepath.Join(filepath.Dir(path), "store.lock"), nil, 0o600))
	out := filepath.Join(root, "h")
	got := runFixture(t, environ, "", "handover", out)
	line := "\nhandover: swarm/store.db is a whole copy of the store, with the lead's request lines in it, and only you can read it\n"
	if got.code != 0 || !strings.HasSuffix(got.stdout, line) || got.stderr != "" {
		t.Fatalf("handover: code %d, stdout %q, stderr %q; want 0, a last line %q, nothing", got.code, got.stdout, got.stderr, line)
	}
	if rows := handoverStoreSQL(t, filepath.Join(out, "swarm/store.db"), "SELECT group_concat(v) FROM rows"); rows != "one,two" {
		t.Errorf("the copy holds the rows %q, want one,two", rows)
	}
	restore := handoverRead(t, filepath.Join(out, "RESTORE.md"))
	if !strings.Contains(restore, "swarm/state/") {
		t.Errorf("RESTORE.md lists no skipped path, so this test shows nothing:\n%s", restore)
	}
	for _, name := range []string{"store.db", "store.lock"} {
		if strings.Contains(restore, name) {
			t.Errorf("RESTORE.md names %s:\n%s", name, restore)
		}
	}
}

// handoverStoreSQL runs text on the SQLite file at path, and gives the first value of its first row, "" for none.
func handoverStoreSQL(t *testing.T, path, text string) (value string) {
	t.Helper()
	db, err := sql.Open("sqlite", path) // the driver cmd/swarm links
	handoverMust(t, err)
	err = db.QueryRow(text).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	handoverMust(t, errors.Join(err, db.Close()))
	return value
}

// If handover said a store it cannot read is not made yet, or went on without it, a user would leave the
// requests behind: this goes red.
func TestHandoverStoreItCannotCopy(t *testing.T) {
	root, proj, environ := handoverProject(t)
	handoverMust(t, os.WriteFile(filepath.Join(proj, sqlite.File), []byte(strings.Repeat("garbage ", 1000)), 0o600))
	out := filepath.Join(root, "h")
	got := runFixture(t, environ, "", "handover", out)
	line := "handover: copying into " + out + " failed; delete it before you try again"
	first, rest, _ := strings.Cut(got.stderr, "\n")
	if got.code != 1 || got.stdout != "" || got.die != line || rest != "swarm: "+line+"\n" {
		t.Errorf("handover: code %d, stdout %q, stderr %q; want 1, nothing and a last line %q", got.code, got.stdout, got.stderr, line)
	}
	if !strings.Contains(first, "the store cannot be read") || !strings.HasSuffix(first, "swarm.sh doctor") {
		t.Errorf("the reason is %q, want that the store cannot be read, and swarm.sh doctor at its end", first)
	}
	if _, err := os.Stat(filepath.Join(out, "swarm/store.db")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("swarm/store.db's stat gives %v, want none there", err)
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

// If a copy that failed loses its own error, prints it in another form, or keeps it for the log in
// place of handover_report's line, this goes red: herdr's list is one object, which Write cannot
// loop over, and bash printed Write's error as the _handover entry's line, then its own.
func TestHandoverCopyFailure(t *testing.T) {
	root, _, environ := handoverProject(t)
	handoverMust(t, os.WriteFile(filepath.Join(root, "agents"), []byte(`{"result":{"agents":{"name":"s1","pane_id":"w1:p1"}}}`), 0o600))
	t.Setenv("HERDR_ENV", "1")
	out := filepath.Join(root, "h")
	got := runFixture(t, environ, "", "handover", out)
	line := "handover: copying into " + out + " failed; delete it before you try again"
	stderr := "swarm: _handover: handover cannot write a note from this: a loop over a value that is no list\nswarm: " + line + "\n"
	if got.code != 1 || got.stdout != "" || got.stderr != stderr || got.die != line {
		t.Errorf("handover: code %d, stdout %q, stderr %q, kept %q; want 1, nothing, %q, %q", got.code, got.stdout, got.stderr, got.die, stderr, line)
	}
}

// If the entry runs on with SWARMDEV_BOARD_PATHS unset, which only a run outside bin/swarm.sh's
// binary_run leaves, it would take the board's whole folder for the patch: it must stop first, making
// no out folder.
func TestHandoverNeedsBoardPaths(t *testing.T) {
	root, _, environ := handoverProject(t)
	var frame []string
	for _, kv := range environ {
		if !strings.HasPrefix(kv, "SWARMDEV_BOARD_PATHS=") {
			frame = append(frame, kv)
		}
	}
	out := filepath.Join(root, "h")
	got := runFixture(t, frame, "", "handover", out)
	want := "swarm: SWARMDEV_BOARD_PATHS is unset: every frame sets it, so run this entry through bin/swarm.sh\n"
	if _, err := os.Stat(out); got.code != 1 || got.stderr != want || err == nil {
		t.Errorf("handover: code %d, stderr %q, out folder stat %v; want 1, %q, none", got.code, got.stderr, err, want)
	}
}
