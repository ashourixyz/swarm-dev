package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// releaseUpgradeTestMerge is the release's merge commit, which its tag and prerelease are on.
const releaseUpgradeTestMerge = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// releaseUpgradeTestPrompt is how soon after a signal the entry must have ended: its stop KILLs the
// child's group at once, so well under git's 30 s bound on a read it would otherwise wait out.
const releaseUpgradeTestPrompt = 10 * time.Second

// The stubs. gh answers the three reads that confirm v1.3.0 of o/r: its tag and prerelease on the
// merge commit, and a published release holding the two files build.sh --list names. claude answers at
// once. herdr lists no agent, so the upgrade runs in the project alone; with RELEASE_UPGRADE_TEST_CWD
// set it lists one agent in the run's folder proj, whose project is then found through git. git and
// the new copy's upgrade each write their pid, which leads their group, to group, then start a nested
// sleep in that group and wait for it; with TERM_DEAF set the upgrade ignores TERM.
const (
	releaseUpgradeTestGh = `#!/bin/sh
case "$*" in
  "api repos/o/r/git/ref/tags/v1.3.0" | "api repos/o/r/git/ref/heads/prerelease") echo '{"object":{"sha":"` + releaseUpgradeTestMerge + `"}}' ;;
  "api repos/o/r/releases/tags/v1.3.0") echo '{"draft":false,"assets":[{"name":"swarm-linux-amd64","state":"uploaded"},{"name":"SHA256SUMS","state":"uploaded"}]}' ;;
  *) exit 1 ;;
esac
`
	releaseUpgradeTestClaude = "#!/bin/sh\nexit 0\n"
	releaseUpgradeTestHerdr  = `#!/bin/sh
if [ -n "${RELEASE_UPGRADE_TEST_CWD:-}" ]; then
  printf '{"result":{"agents":[{"name":"a","cwd":"%s/proj"}]}}\n' "$RELEASE_UPGRADE_TEST_DIR"
else
  echo '{"result":{"agents":[]}}'
fi
`
	releaseUpgradeTestGit = `#!/bin/sh
echo $$ > "$RELEASE_UPGRADE_TEST_DIR/group"
sleep 60 &
wait
`
	releaseUpgradeTestBuild = "printf 'asset\\tlinux/amd64\\tswarm-linux-amd64\\nchecksums\\tSHA256SUMS\\tsha256\\n'\n"
	releaseUpgradeTestCopy  = `[ -z "${TERM_DEAF:-}" ] || trap '' TERM
echo $$ > "$RELEASE_UPGRADE_TEST_DIR/group"
sleep 60 &
wait
`
)

// releaseUpgradeTestRun is the _release-upgrade entry, running as a child of the test with --upgrade,
// over a plugin home whose plugin.json names o/r and a cached copy whose new version is the stub.
type releaseUpgradeTestRun struct {
	t      *testing.T
	dir    string
	cmd    *exec.Cmd
	exited chan struct{}
	out    bytes.Buffer // stdout and stderr, read only once exited is closed
}

// releaseUpgradeTestStart starts the entry with env added.
func releaseUpgradeTestStart(t *testing.T, env ...string) *releaseUpgradeTestRun {
	t.Helper()
	dir := t.TempDir()
	stubs, home, proj, config := filepath.Join(dir, "bin"), filepath.Join(dir, "home"), filepath.Join(dir, "proj"), filepath.Join(dir, "config")
	copyBin := filepath.Join(config, "plugins", "cache", "swarm-dev", "swarm-dev", "1.3.0", "bin")
	for _, d := range []string{stubs, filepath.Join(home, ".claude-plugin"), filepath.Join(home, "scripts"), proj, copyBin} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, filepath.Join(stubs, "gh"), releaseUpgradeTestGh)
	writeExecutable(t, filepath.Join(stubs, "claude"), releaseUpgradeTestClaude)
	writeExecutable(t, filepath.Join(stubs, "herdr"), releaseUpgradeTestHerdr)
	writeExecutable(t, filepath.Join(stubs, "git"), releaseUpgradeTestGit)
	writeExecutable(t, filepath.Join(home, "scripts", "build.sh"), releaseUpgradeTestBuild)
	writeExecutable(t, filepath.Join(copyBin, "swarm.sh"), releaseUpgradeTestCopy)
	if err := os.WriteFile(filepath.Join(home, ".claude-plugin", "plugin.json"), []byte(`{"repository":"https://github.com/o/r"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	path := stubs + ":" + os.Getenv("PATH")
	r := &releaseUpgradeTestRun{t: t, dir: dir, exited: make(chan struct{})}
	r.cmd = exec.Command(os.Args[0], "_release-upgrade", "o/r", releaseUpgradeTestMerge, "1.3.0", releaseUpgradeGreen, "main", "1", "1",
		"", "0", "", "0", "swarm-dev@swarm-dev", "swarm-dev", "1", filepath.Join(dir, "resume"), "/old/bin:"+path, "", "")
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	r.cmd.Env = append(append(base, runMainEnv+"=1", "PATH="+path, "CLAUDE_CONFIG_DIR="+config, "RELEASE_UPGRADE_TEST_DIR="+dir,
		"SWARMDEV_HOME="+home, "SWARMDEV_PROJECT="+proj, "SWARMDEV_BOARD="+proj+"/docs",
		"SWARM_FORBID_PROJECT="), env...) // no forbidden checkout: that check would run the git stub, which hangs
	r.cmd.Stdout, r.cmd.Stderr = &r.out, &r.out
	// A group the stop missed holds the output pipe open: Wait returns this long after the entry exits,
	// so the test names the exit code and the live group, not a hang.
	r.cmd.WaitDelay = updateTestReap
	if err := r.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = r.cmd.Wait()
		close(r.exited)
	}()
	t.Cleanup(func() {
		_ = r.cmd.Process.Kill()
		<-r.exited
	})
	return r
}

// group is the pid the upgrade or git stub wrote, which leads its group, once it has, failing the test
// if the entry ends or childWait passes first.
func (r *releaseUpgradeTestRun) group() int {
	r.t.Helper()
	for until := time.Now().Add(childWait); time.Now().Before(until); time.Sleep(updateTestPoll) {
		select {
		case <-r.exited:
			r.t.Fatalf("_release-upgrade ended before the stub started: %s", r.out.String())
		default:
		}
		b, err := os.ReadFile(filepath.Join(r.dir, "group"))
		if n, convErr := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && convErr == nil {
			return n
		}
	}
	r.t.Fatalf("no stub started in %s", childWait)
	return 0
}

// stop sends sig once the stub's group runs, and fails the test unless the entry exits 128 plus its
// number within releaseUpgradeTestPrompt, with no process of that group left.
func (r *releaseUpgradeTestRun) stop(sig syscall.Signal) {
	r.t.Helper()
	pgid := r.group()
	r.t.Cleanup(func() { _ = signalsKillGroup(pgid) })
	if err := r.cmd.Process.Signal(sig); err != nil {
		r.t.Fatal(err)
	}
	select {
	case <-r.exited:
	case <-time.After(releaseUpgradeTestPrompt):
		r.t.Fatalf("_release-upgrade did not end in %s after %s", releaseUpgradeTestPrompt, sig)
	}
	if got, want := r.cmd.ProcessState.ExitCode(), signalsExitBase+int(sig); got != want {
		r.t.Errorf("_release-upgrade exited %d on %s, want %d: %s", got, sig, want, r.out.String())
	}
	// A KILLed process can stay a zombie until init reaps it: the group counts as gone after that.
	for until := time.Now().Add(updateTestReap); !signalsGroupGone(pgid); time.Sleep(updateTestPoll) {
		if time.Now().After(until) {
			r.t.Fatalf("the stub's group %d still has a process after _release-upgrade exited on %s", pgid, sig)
		}
	}
}

// If the entry stops catching a signal (a context from context.Background), exits with another code,
// or leaves the upgrade's nested child running when it returns, the case for that signal goes red.
func TestReleaseUpgradeSignalStopsTheUpgradesGroup(t *testing.T) {
	// Written out here, not taken from signals.go's stops, so a change there goes red.
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()
			releaseUpgradeTestStart(t).stop(sig)
		})
	}
}

// If the stop TERMs the group and waits on it, in place of the KILL within gave, an upgrade that
// ignores TERM keeps the entry running, and this goes red.
func TestReleaseUpgradeSignalKillsATermDeafGroup(t *testing.T) {
	t.Parallel()
	releaseUpgradeTestStart(t, "TERM_DEAF=1").stop(syscall.SIGTERM)
}

// If the git that finds an agent's project runs outside the stop (a git.Repo with no Stop, or no
// Group), a signal while it runs leaves the entry waiting out git's bound, and this goes red.
func TestReleaseUpgradeSignalStopsProjectDiscovery(t *testing.T) {
	t.Parallel()
	releaseUpgradeTestStart(t, "RELEASE_UPGRADE_TEST_CWD=1").stop(syscall.SIGTERM)
}

// If the entry runs with other than its eighteen arguments, which bash's release_upgrade never passes,
// it must refuse with one line and run nothing.
func TestReleaseUpgradeRefusesOtherArguments(t *testing.T) {
	got := runFixture(t, handoff(), "", "_release-upgrade", "o/r")
	if got.code != exitUsage || got.stdout != "" || !strings.Contains(got.stderr, "_release-upgrade takes <owner/repo>") ||
		!strings.Contains(got.stderr, "was given 1 argument(s)") || len(got.writes) != 0 {
		t.Errorf("one argument: code %d, stdout %q, stderr %q, writes %q; want %d, the usage line on stderr and nothing else",
			got.code, got.stdout, got.stderr, got.writes, exitUsage)
	}
}
