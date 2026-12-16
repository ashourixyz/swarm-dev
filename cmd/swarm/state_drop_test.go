package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// stateDropNoRepo answers every git status as git does outside a checkout.
type stateDropNoRepo struct{ iface.Repo }

func (stateDropNoRepo) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{Code: 128, Stderr: "fatal: not a git repository (or any of the parent directories): .git\n"}, nil
}

// stateDropProject is stateProject's story s with its state file, its lock and its escalated block
// made. It returns the dir, s's file and the three paths.
func stateDropProject(t *testing.T) (dir, item string, drops []string) {
	t.Helper()
	dir, item, state, lock := stateProject(t)
	block := filepath.Join(dir, ".swarm", "escalated", "s")
	for path, text := range map[string]string{state: "status: ready\n", filepath.Join(lock, "holder"): "1\n", block: "block\n"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, item, []string{state, lock, block}
}

// stateDropGone fails the test for each path that is still there.
func stateDropGone(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("lstat %s = %v; want it gone", p, err)
		}
	}
}

// stateDropRun runs the entry with lockFrame's frame (and SWARMDEV_BOARD_IN_REPO=1 when inRepo) and
// repo, as main runs it.
func stateDropRun(t *testing.T, dir string, inRepo bool, repo iface.Repo, args ...string) result {
	t.Helper()
	env := lockFrame(dir)
	if inRepo {
		env = append(env, "SWARMDEV_BOARD_IN_REPO=1")
	}
	var stdout, stderr bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, frame: readFrame(env), store: store.Files{}, args: args}
	code := stateDrop(c, repo)
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// If _state-drop were not in the table, state_drop's binary_run would fail; if it kept the state file,
// the lock or the block, or printed a line, a later story with the slug would read the old one's state,
// or reconcile's output would change: this goes red.
func TestStateDropRemovesTheStateLockAndBlockSilently(t *testing.T) {
	dir, item, drops := stateDropProject(t)
	got := runFixture(t, lockFrame(dir), "", stateDropName, item)
	if got.code != 0 || got.stdout != "" || got.stderr != "" {
		t.Errorf("_state-drop: code %d, stdout %q, stderr %q; want 0 and nothing", got.code, got.stdout, got.stderr)
	}
	stateDropGone(t, drops...)
	if _, err := os.Stat(item); err != nil {
		t.Errorf("the story file: %v; want it kept, as state_drop drops only the state", err)
	}
}

// If --item on a board in the repo kept the file or the state, or printed another line, reconcile and
// retire_fixes would leave the story or its state behind: this goes red.
func TestStateDropItemInTheRepoDeletesTheFile(t *testing.T) {
	dir, item, drops := stateDropProject(t)
	got := stateDropRun(t, dir, true, stateDropNoRepo{}, stateDropItemFlag, item)
	if got.code != 0 || got.stdout != "deleted: "+item+"\n" || got.stderr != "" {
		t.Errorf("_state-drop --item in the repo: code %d, stdout %q, stderr %q; want 0, %q and nothing", got.code, got.stdout, got.stderr, "deleted: "+item+"\n")
	}
	stateDropGone(t, append(drops, item)...)
}

// If --item on a board outside the repo deleted the file in place of moving it into done/ with
// status: done, the board's only record of the story would be lost (issue 2035); if it kept the state,
// a later story with the slug would read it: this goes red.
func TestStateDropItemOutsideTheRepoMovesTheFileToDone(t *testing.T) {
	dir, item, drops := stateDropProject(t)
	done := filepath.Join(dir, "docs", "stories", "done", "s.md")
	got := stateDropRun(t, dir, false, stateDropNoRepo{}, stateDropItemFlag, item)
	want := "moved: " + item + " -> " + done + "\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("_state-drop --item outside the repo: code %d, stdout %q, stderr %q; want 0, %q and nothing", got.code, got.stdout, got.stderr, want)
	}
	stateDropGone(t, append(drops, item)...)
	b, err := os.ReadFile(done)
	if err != nil || !strings.Contains(string(b), "\nstatus: done\n") {
		t.Errorf("%s: %q, %v; want the story with status: done", done, b, err)
	}
}

// If --item took a file off the board, or dropped state for one it refused, or said nothing of why,
// `_state-drop --item` would delete what it was never meant to, and delete_item's caller would not
// know it stopped: this goes red.
func TestStateDropItemRefusesAFileOffTheBoardAsDieDoes(t *testing.T) {
	for _, inRepo := range []bool{true, false} {
		dir, _, drops := stateDropProject(t)
		file := filepath.Join(dir, "docs", "notes.md")
		if err := os.WriteFile(file, []byte("notes\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		got := stateDropRun(t, dir, inRepo, stateDropNoRepo{}, stateDropItemFlag, file)
		if got.code != stateDropFailed || got.stdout != "" || !strings.HasPrefix(got.stderr, "swarm: "+stateDropName+": ") {
			t.Errorf("in repo %v: code %d, stdout %q, stderr %q; want %d, nothing and a swarm: line", inRepo, got.code, got.stdout, got.stderr, stateDropFailed)
		}
		for _, p := range append(drops, file) {
			if _, err := os.Lstat(p); err != nil {
				t.Errorf("in repo %v: %s: %v; want it kept", inRepo, p, err)
			}
		}
		if b, err := os.ReadFile(filepath.Join(dir, "die")); err != nil || !strings.HasPrefix(string(b), stateDropName+": ") {
			t.Errorf("in repo %v: die file %q, %v; want the refusal", inRepo, b, err)
		}
	}
}

// If a call with no <file>, or more than one, ran, a slip in bash would drop the wrong item's state:
// this goes red.
func TestStateDropRefusesWrongArguments(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{nil, {stateDropItemFlag}, {"a", "b"}, {stateDropItemFlag, "a", "b"}} {
		got := runFixture(t, lockFrame(dir), "", append([]string{stateDropName}, args...)...)
		if got.code != exitUsage || !strings.HasPrefix(got.stderr, "swarm: "+stateDropUsage) {
			t.Errorf("_state-drop %q: code %d, stderr %q; want %d and the usage", args, got.code, got.stderr, exitUsage)
		}
	}
}
