package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const (
	// pullBoardTestItem is the fixture's story, and pullBoardTestState its state file.
	pullBoardTestItem  = "docs/stories/e.md"
	pullBoardTestState = ".swarm/board-state/stories/e"
	// pullBoardTestText is the story as committed, and pullBoardTestEdit as the main checkout holds it: an
	// edit to one of swarm.sh's own keys, which the pull moves to the story's state.
	pullBoardTestText  = "---\nstatus: ready\nkind: code\n---\n\n# e\n"
	pullBoardTestEdit  = "---\nstatus: ready\nkind: lead\n---\n\n# e\n"
	pullBoardTestMoved = "reconcile: " + pullBoardTestItem + " changed only swarm.sh's own keys; they are in its board state now, and the file is checked out\n"
)

// pullBoardWrite writes text to path, making its folder.
func pullBoardWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// pullBoardRead is the file's text, or "gone" when there is none.
func pullBoardRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "gone"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// pullBoardSetup is a project cloned from a bare origin that is one commit ahead, which adds a line to
// the story, with an uncommitted edit to the story's kind: here. It gives the project, and the frame's
// variables for it, which it also sets for this process.
func pullBoardSetup(t *testing.T) (proj string, env []string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(root, "gitconfig")
	pullBoardWrite(t, cfg, "[user]\n\tname = t\n\temail = t@t\n[init]\n\tdefaultBranch = main\n")
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, name := range []string{pullBoardNetVar, pullBoardLocalVar, stateLockWaitVar, stateCallLineVar} {
		t.Setenv(name, "")
	}
	proj = filepath.Join(root, "proj")
	refsGit(t, root, "init", "-q", "--bare", "origin.git")
	refsGit(t, root, "clone", "-q", "origin.git", "proj")
	pullBoardWrite(t, filepath.Join(proj, ".gitignore"), ".swarm/\n")
	pullBoardWrite(t, filepath.Join(proj, pullBoardTestItem), pullBoardTestText)
	refsGit(t, proj, "add", "-A")
	refsGit(t, proj, "commit", "-q", "-m", "board")
	refsGit(t, proj, "push", "-q", "-u", "origin", "main")
	pullBoardWrite(t, filepath.Join(proj, pullBoardTestItem), pullBoardTestText+"the base's line\n")
	refsGit(t, proj, "commit", "-q", "-a", "-m", "a line")
	refsGit(t, proj, "push", "-q", "origin", "main")
	refsGit(t, proj, "reset", "-q", "--hard", "HEAD~1")
	pullBoardWrite(t, filepath.Join(proj, pullBoardTestItem), pullBoardTestEdit)
	return proj, []string{envProject + "=" + proj, envBoard + "=" + proj + "/docs", envBoardRel + "=docs/", frameEnvBoardPaths + "=docs/stories/"}
}

// pullBoardCall is a call of the entry with env's frame, and its two streams.
func pullBoardCall(env []string) (c *call, stdout, stderr *bytes.Buffer) {
	stdout, stderr = &bytes.Buffer{}, &bytes.Buffer{}
	return &call{stdin: strings.NewReader(""), stdout: stdout, stderr: stderr, frame: readFrame(env), store: store.Files{}}, stdout, stderr
}

// If the entry drops a key move, moves it anywhere but the story's state, loses the pull's line or
// leaves the item's lock behind, this goes red.
func TestPullBoardMovesKeysAndPulls(t *testing.T) {
	proj, env := pullBoardSetup(t)
	c, stdout, stderr := pullBoardCall(env)
	if code := pullBoardEntry(c); code != 0 || stdout.String() != pullBoardTestMoved || stderr.String() != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout.String(), stderr.String(), pullBoardTestMoved)
	}
	if head, up := refsGit(t, proj, "rev-parse", "HEAD"), refsGit(t, proj, "rev-parse", "origin/main"); head != up {
		t.Errorf("HEAD is %s after the pull, want the base's %s", head, up)
	}
	if got := pullBoardRead(t, filepath.Join(proj, pullBoardTestState)); got != "kind: lead\nkind@base: code\n" {
		t.Errorf("the story's state is %q, want its moved kind:", got)
	}
	if got := pullBoardRead(t, filepath.Join(proj, pullBoardTestState+".lock", "holder")); got != "gone" {
		t.Errorf("the item's lock is still held by %q", got)
	}
}

// A pull that fails must end in its bare why on stderr, git's own words before it, and reconcile's Go
// must get that why with nothing of it printed: a prefix, or the why said twice, reaches the user.
func TestPullBoardFailedSaysWhyLast(t *testing.T) {
	const want = "cannot fetch; pull it by hand"
	proj, env := pullBoardSetup(t)
	refsGit(t, proj, "remote", "set-url", "origin", proj+"/missing.git")
	c, _, stderr := pullBoardCall(env)
	code := pullBoardEntry(c)
	if lines := strings.Split(stderr.String(), "\n"); code != pullBoardFailed || len(lines) < 3 || lines[len(lines)-2] != want {
		t.Errorf("exit %d, stderr %q; want %d, git's lines and then %q", code, stderr.String(), pullBoardFailed, want)
	}
	c, _, stderr = pullBoardCall(env)
	if code, why := reconcileArmsPull(c); code != pullBoardFailed || why != want || strings.Contains(stderr.String(), want) {
		t.Errorf("reconcileArmsPull: exit %d, why %q, stderr %q; want %d, %q and no why on stderr", code, why, stderr.String(), pullBoardFailed, want)
	}
}

// If the state write skips the item's lock, takes another one, or hides why it failed, this goes red: a
// live writer holds the lock, so the pull must stop, say so, and leave the edit.
func TestPullBoardWaitsOnTheItemsLock(t *testing.T) {
	proj, env := pullBoardSetup(t)
	t.Setenv(stateLockWaitVar, "0")
	lock := filepath.Join(proj, pullBoardTestState+".lock")
	if err := os.MkdirAll(filepath.Dir(lock), 0o700); err != nil {
		t.Fatal(err)
	}
	stateHeldLock(t, lock, os.Getppid(), "review e")
	c, _, stderr := pullBoardCall(env)
	code, why := pullBoard(c)
	if code != pullBoardFailed || !strings.Contains(why, "cannot move swarm.sh's keys in "+pullBoardTestItem) || !strings.Contains(stderr.String(), "swarm: ") ||
		!strings.Contains(stderr.String(), lock) {
		t.Errorf("exit %d, why %q, stderr %q; want %d, the story named, and the held lock on stderr", code, why, stderr.String(), pullBoardFailed)
	}
	if file, state := pullBoardRead(t, filepath.Join(proj, pullBoardTestItem)), pullBoardRead(t, filepath.Join(proj, pullBoardTestState)); file != pullBoardTestEdit || state != "gone" {
		t.Errorf("the story is %q and its state %q; want the edit back and no state", file, state)
	}
}

// A TERM while the merge runs must put the story's edit back, byte for byte, and take its state away. If
// the signal cut the put-back's own git reads, the story would be left empty; if the binary died at Go's
// default, the edit would be gone from the file. So too with the reader of its stderr gone, as bash is
// when the signal went to its whole group: git warns on each read of the put-back, and a write of that
// to the closed pipe must not end the binary. The git stub sends the TERM to the binary, its parent.
func TestPullBoardStopPutsTheEditBack(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, readerGone := range []bool{false, true} {
		t.Run("stderr's reader gone: "+strconv.FormatBool(readerGone), func(t *testing.T) {
			proj, env := pullBoardSetup(t)
			bin := t.TempDir()
			writeExecutable(t, filepath.Join(bin, "git"), `#!/bin/sh
case " $* " in
  *" merge -q --ff-only "*) kill -TERM $PPID; exec sleep 30 ;;
  *" cat-file "*) echo "a warning" >&2 ;;
esac
exec `+strconv.Quote(real)+` "$@"
`)
			cmd := exec.Command(os.Args[0], pullBoardName)
			cmd.Env = append(append(os.Environ(), runMainEnv+"=1", "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH")), env...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if readerGone {
				r, w, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = w.Close() }()
				if err := r.Close(); err != nil {
					t.Fatal(err)
				}
				cmd.Stderr = w
			}
			start := time.Now()
			err := cmd.Run()
			if want := 128 + int(syscall.SIGTERM); cmd.ProcessState.ExitCode() != want || stdout.String() != pullBoardTestMoved {
				t.Errorf("%v, stdout %q, stderr %q; want exit %d and the moved line", err, stdout.String(), stderr.String(), want)
			}
			if why := "git refused the pull (); fix what it names\n"; !readerGone && !strings.HasSuffix(stderr.String(), why) {
				t.Errorf("stderr %q; want it to end %q", stderr.String(), why)
			}
			if took := time.Since(start); took > 20*time.Second {
				t.Errorf("the pull ended %v after its start; want it stopped at the TERM", took)
			}
			if got := pullBoardRead(t, filepath.Join(proj, pullBoardTestItem)); got != pullBoardTestEdit {
				t.Errorf("the story is %q after the stop, want its edit %q", got, pullBoardTestEdit)
			}
			if got := pullBoardRead(t, filepath.Join(proj, pullBoardTestState)); got != "gone" {
				t.Errorf("the story's state is %q after the stop, want none", got)
			}
		})
	}
}

// If a setting that is no whole number above 0 cut the bound, as boundEnv alone would read it (0 and x
// as a second, 2m as two), a typo would kill a local git call mid-write: this goes red.
func TestPullBoardBound(t *testing.T) {
	const name, def = pullBoardLocalVar, 600 * time.Second
	for value, want := range map[string]time.Duration{"": def, "5": 5 * time.Second, "0": def, "07": def, "x": def, "2m": def, "1.5": def, "-3": def, "5\n": def} {
		t.Setenv(name, value)
		if got := pullBoardBound(name, def); got != want {
			t.Errorf("%s=%q gives %v, want %v", name, value, got, want)
		}
	}
}
