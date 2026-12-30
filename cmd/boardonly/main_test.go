package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardonly"
)

// mainTestRunEnv names the variable that makes TestMain call main() in place of the tests, so a test
// can run this test binary as the command itself.
const mainTestRunEnv = "BOARDONLY_TEST_RUN_MAIN"

const (
	mainTestPlugin  = ".claude-plugin/plugin.json"
	mainTestRelease = "board-only: true (a version-only release on main's latest, green commit)\n"
	// mainTestLimit is the read limit of the case whose gh hangs; mainTestSoon is how soon that run ends.
	mainTestLimit = time.Second
	mainTestSoon  = 15 * time.Second
)

func TestMain(m *testing.M) {
	if os.Getenv(mainTestRunEnv) == "1" {
		main()
		// main() must exit; reaching here means it returned.
		os.Exit(99)
	}
	os.Exit(m.Run())
}

// mainTestGh is a gh that logs each call beside itself and answers for a main whose tip is the file
// tip and whose CI is the file ci's next line, the last one again once they run out: green, pending or
// hang, which starts a child, writes its pid and waits on it. With no argument it does nothing.
const mainTestGh = `#!/bin/sh
[ $# -gt 0 ] || exit 0
cd "$(dirname "$0")" || exit 1
echo "$*" >> log
case "$*" in
  "api repos/o/r/commits/main --jq .sha") cat tip ;;
  *"/check-runs?per_page=1 --jq .total_count") echo 1 ;;
  *"/status?per_page=1 --jq .total_count") echo 0 ;;
  *"/status?per_page=100") echo '{"total_count": 0, "statuses": []}' ;;
  *"/check-runs?per_page=100")
    ci="$(head -n 1 ci)"
    [ "$(grep -c . ci)" = 1 ] || { tail -n +2 ci > rest; mv rest ci; }
    case "${ci}" in
      green) state='"completed", "conclusion": "success"' ;;
      pending) state='"in_progress", "conclusion": null' ;;
      hang) sleep 60 & echo $! > child; wait ;;
    esac
    echo '{"total_count": 1, "check_runs": [{"name": "test", "status": '"${state}"'}]}' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
`

// mainTestPR is a checkout of a pull request, the stub gh's folder first on PATH, and the environment
// CI gives the gate. change makes the pull request's edits on main's one commit.
func mainTestPR(t *testing.T, ci string, change func(git func(...string) string)) (bin, output string) {
	t.Helper()
	bin, output = t.TempDir(), filepath.Join(t.TempDir(), "output")
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
		"GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t", "GITHUB_EVENT_NAME": "pull_request",
		"GITHUB_REPOSITORY": "o/r", "GITHUB_OUTPUT": output, "PATH": bin + ":" + os.Getenv("PATH")} {
		t.Setenv(k, v)
	}
	t.Chdir(t.TempDir())
	git := func(args ...string) string {
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	mainTestWrite(t, mainTestPlugin, `{"name": "p", "version": "1.0.0"}`)
	mainTestWrite(t, "board/stories/a.md", "story")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	base := git("rev-parse", "HEAD")
	t.Setenv("BASE_SHA", base)
	change(git)
	git("add", "-A")
	git("commit", "-q", "-m", "pr")

	mainTestWrite(t, filepath.Join(bin, "tip"), base)
	mainTestWrite(t, filepath.Join(bin, "ci"), ci)
	gh := filepath.Join(bin, "gh")
	// Under ForkLock, so no child another start forks holds the program open for writing: Linux then
	// refuses to run it.
	syscall.ForkLock.RLock()
	err := os.WriteFile(gh, []byte(mainTestGh), 0o755)
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	// macOS checks a new script on its first run, for seconds on a busy machine: run it once here, so no
	// read's limit is spent on the check.
	if err := exec.Command(gh).Run(); err != nil {
		t.Fatal(err)
	}
	return bin, output
}

func mainTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// mainTestRead is path's text, "" when there is no such file.
func mainTestRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

// mainTestBump makes the pull request a version-only release.
func mainTestBump(t *testing.T) func(func(...string) string) {
	return func(func(...string) string) { mainTestWrite(t, mainTestPlugin, `{"name": "p", "version": "1.1.0"}`) }
}

// mainTestStart runs this test binary as the command, and gives its exit code, stdout and stderr.
func mainTestStart(t *testing.T) (code int, stdout, stderr string) {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), mainTestRunEnv+"=1")
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errs.String()
}

// If the program gave the gate no git, no gh or another run's environment, or wrote another key or no
// output, every release PR and board PR would run all of CI, or a job would skip on nothing: each goes
// red.
func TestMainWritesTheVerdict(t *testing.T) {
	bin, output := mainTestPR(t, "green", mainTestBump(t))
	mainTestWrite(t, output, "kept=1") // the runner's file may hold an earlier line of the step
	code, stdout, stderr := mainTestStart(t)
	if got := mainTestRead(t, output); code != 0 || stdout != mainTestRelease || got != "kept=1\nboard_only=true\n" {
		t.Errorf("a version-only release: exit %d, stdout %q, output %q, stderr %q; want 0, %q and board_only=true after kept=1", code, stdout, got, stderr, mainTestRelease)
	}
	if log := mainTestRead(t, filepath.Join(bin, "log")); strings.Count(log, "\n") != 6 {
		t.Errorf("a version-only release called gh %d times; want 6:\n%s", strings.Count(log, "\n"), log)
	}

	bin, output = mainTestPR(t, "green", func(func(...string) string) { mainTestWrite(t, "board/stories/b.md", "new") })
	code, stdout, stderr = mainTestStart(t)
	want := "board-only: true (every path is under board/)\n"
	if got := mainTestRead(t, output); code != 0 || stdout != want || got != "board_only=true\n" {
		t.Errorf("a board-only PR: exit %d, stdout %q, output %q, stderr %q; want 0, %q and board_only=true", code, stdout, got, stderr, want)
	}
	if log := mainTestRead(t, filepath.Join(bin, "log")); log != "" {
		t.Errorf("a board-only PR called gh:\n%s", log)
	}
}

// If a verdict the program could not write exited 0, the job would go on with no word that its gate
// failed: this goes red.
func TestMainFailsOnAnOutputItCannotWrite(t *testing.T) {
	mainTestPR(t, "green", func(func(...string) string) { mainTestWrite(t, "board/stories/b.md", "new") })
	t.Setenv("GITHUB_OUTPUT", filepath.Join(t.TempDir(), "missing", "output"))
	if code, stdout, stderr := mainTestStart(t); code == 0 || !strings.Contains(stderr, "cannot write the verdict") {
		t.Errorf("exit %d, stdout %q, stderr %q; want a failure that says the verdict cannot be written", code, stdout, stderr)
	}
}

// If the program's reads had no limit, or a limit's end left what gh started running, a hung gh would
// hold the job, or outlive it: this goes red.
func TestMainEndsAHungGh(t *testing.T) {
	bin, output := mainTestPR(t, "hang", mainTestBump(t))
	mainReadLimit = mainTestLimit
	t.Cleanup(func() { mainReadLimit = boardonly.ReadLimit })
	var stdout, stderr bytes.Buffer
	start := time.Now()
	code := mainRun(&stdout, &stderr)
	if took := time.Since(start); took > mainTestSoon {
		t.Errorf("a hung gh held the gate for %s; want about its %s limit", took, mainTestLimit)
	}
	if got := mainTestRead(t, output); code != 0 || got != "board_only=false\n" || !strings.Contains(stdout.String(), "the read took over 1 s") {
		t.Errorf("exit %d, stdout %q, output %q, stderr %q; want 0, a read over its limit and board_only=false", code, &stdout, got, &stderr)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(mainTestRead(t, filepath.Join(bin, "child"))))
	if err != nil {
		t.Fatalf("the stub started no child: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	for until := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil && time.Now().Before(until); {
		time.Sleep(50 * time.Millisecond)
	}
	if syscall.Kill(pid, 0) == nil {
		t.Errorf("the child of the hung gh, pid %d, still runs past the read's limit", pid)
	}
}

// If the program gave the gate no sleep, it would crash on the first release whose base still runs its
// CI: this goes red. The real sleep runs, for a moment in place of each wait.
func TestMainWaitsForMainsCI(t *testing.T) {
	mainTestPR(t, "pending\ngreen", mainTestBump(t))
	var stdout, stderr bytes.Buffer
	d := mainDeps(&stdout, &stderr)
	var waits []time.Duration
	sleep := d.Sleep
	d.Sleep = func(w time.Duration) {
		waits = append(waits, w)
		sleep(time.Millisecond)
	}
	skip, why := boardonly.Gate(d, boardonly.In{Event: "pull_request", BaseSHA: os.Getenv("BASE_SHA"), Repo: "o/r"})
	if !skip || !slices.Equal(waits, []time.Duration{240 * time.Second}) {
		t.Errorf("%t (%s) after waits of %v; want true after one of 240 s\n%s%s", skip, why, waits, &stdout, &stderr)
	}
}
