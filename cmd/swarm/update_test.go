package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// updateTestPoll is how often the signal tests look for a file the stubs write, or for a group to be gone.
const updateTestPoll = 20 * time.Millisecond

// updateTestReap is how long a test lets a process KILLed with its group stay a zombie, before init
// reaps it once its parent is gone. A process the stop missed lives on for its whole sleep.
const updateTestReap = time.Second

// updateTestBound is how long an update may take when the new copy has 2 seconds.
const updateTestBound = 10 * time.Second

// The stubs: a claude that sleeps when CLAUDE_SLEEP is set, writing its pid, which leads its group, to
// claude.pid; and a new copy whose swarm.sh version writes its own pid to group, then starts a nested
// sleep in that group and waits for it. With TERM_DEAF set both ignore TERM, so only the KILL after the
// grace stops them.
const (
	updateTestClaude = `#!/bin/sh
[ -n "${CLAUDE_SLEEP:-}" ] || exit 0
echo $$ > "$UPDATE_TEST_DIR/claude.pid"
sleep 60 &
wait
`
	updateTestCopy = `[ -z "${TERM_DEAF:-}" ] || trap '' TERM
echo $$ > "$UPDATE_TEST_DIR/group"
sleep 60 &
wait
`
)

// updateTestRun is the update entry, running as a child of the test with the claude stub first on PATH
// and an installed_plugins.json whose one user entry of swarm-dev@swarm-dev names the stub new copy.
type updateTestRun struct {
	t      *testing.T
	dir    string
	cmd    *exec.Cmd
	exited chan struct{}
	out    bytes.Buffer // stdout and stderr, read only once exited is closed
}

// updateTestStart starts the entry as a copy outside the plugin cache, with env added.
func updateTestStart(t *testing.T, env ...string) *updateTestRun {
	t.Helper()
	dir := t.TempDir()
	stubs, copyDir, config := filepath.Join(dir, "bin"), filepath.Join(dir, "new"), filepath.Join(dir, "config")
	for _, d := range []string{stubs, filepath.Join(copyDir, "bin"), filepath.Join(config, "plugins")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, filepath.Join(stubs, "claude"), updateTestClaude)
	writeExecutable(t, filepath.Join(copyDir, "bin", "swarm.sh"), updateTestCopy)
	record := `{"version": 2, "plugins": {"swarm-dev@swarm-dev": [{"scope": "user", "installPath": ` + strconv.Quote(copyDir) + `}]}}`
	if err := os.WriteFile(filepath.Join(config, "plugins", "installed_plugins.json"), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &updateTestRun{t: t, dir: dir, exited: make(chan struct{})}
	r.cmd = exec.Command(os.Args[0], "update", "swarm-dev@swarm-dev", "swarm-dev", "", "")
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	r.cmd.Env = append(append(base, runMainEnv+"=1", "PATH="+stubs+":"+os.Getenv("PATH"),
		"CLAUDE_CONFIG_DIR="+config, "UPDATE_TEST_DIR="+dir), env...)
	r.cmd.Stdout, r.cmd.Stderr = &r.out, &r.out
	// A group the stop missed holds the output pipe open: Wait returns this long after update exits, so
	// the test names the exit code and the live group, not a hang.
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

// pid is the pid a stub wrote to name under the run's folder, once it has, failing the test if the
// entry ends or childWait passes first.
func (r *updateTestRun) pid(name string) int {
	r.t.Helper()
	for until := time.Now().Add(childWait); time.Now().Before(until); time.Sleep(updateTestPoll) {
		select {
		case <-r.exited:
			r.t.Fatalf("update ended before %s was written: %s", name, r.out.String())
		default:
		}
		b, err := os.ReadFile(filepath.Join(r.dir, name))
		if n, convErr := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && convErr == nil {
			return n
		}
	}
	r.t.Fatalf("no %s in %s", name, childWait)
	return 0
}

// stop sends sig once the group in name runs, and fails the test unless update exits 128 plus its
// number, no sooner than least after the signal, with no process of that group left.
func (r *updateTestRun) stop(name string, sig syscall.Signal, least time.Duration) {
	r.t.Helper()
	pgid := r.pid(name)
	r.t.Cleanup(func() { _ = signalsKillGroup(pgid) })
	sent := time.Now()
	if err := r.cmd.Process.Signal(sig); err != nil {
		r.t.Fatal(err)
	}
	select {
	case <-r.exited:
	case <-time.After(childWait):
		r.t.Fatalf("update did not end in %s after %s", childWait, sig)
	}
	if took := time.Since(sent); took < least {
		r.t.Errorf("update ended %s after %s, before the grace of %s", took, sig, least)
	}
	if got, want := r.cmd.ProcessState.ExitCode(), signalsExitBase+int(sig); got != want {
		r.t.Errorf("update exited %d on %s, want %d: %s", got, sig, want, r.out.String())
	}
	for until := time.Now().Add(updateTestReap); !signalsGroupGone(pgid); time.Sleep(updateTestPoll) {
		if time.Now().After(until) {
			r.t.Fatalf("%s's group %d still has a process after update exited on %s", name, pgid, sig)
		}
	}
}

// If update stops catching a signal (a context from context.Background), exits with another code, or
// leaves the new copy's nested child running when it returns, the case for that signal goes red.
func TestUpdateSignalStopsTheNewCopysGroup(t *testing.T) {
	// Written out here, not taken from signals.go's stops, so a change there goes red.
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()
			updateTestStart(t).stop("group", sig, 0)
		})
	}
}

// If the stop KILLs at once, or never KILLs a group that ignores TERM, or returns before that group is
// gone, this goes red.
func TestUpdateSignalKillsATermDeafGroupAfterTheGrace(t *testing.T) {
	t.Parallel()
	updateTestStart(t, "TERM_DEAF=1").stop("group", syscall.SIGTERM, updateGrace)
}

// If a signal while claude runs leaves claude's group running, or update goes on to the new copy, this
// goes red.
func TestUpdateSignalStopsClaudesGroup(t *testing.T) {
	t.Parallel()
	r := updateTestStart(t, "CLAUDE_SLEEP=1")
	r.stop("claude.pid", syscall.SIGTERM, 0)
	if _, err := os.Stat(filepath.Join(r.dir, "group")); err == nil {
		t.Errorf("the new copy ran after update was stopped in claude")
	}
}

// If update runs with other than its four arguments, which bin/swarm.sh never passes, it must refuse.
func TestUpdateRefusesOtherArguments(t *testing.T) {
	if got := runFixture(t, nil, "", "update", "swarm-dev@swarm-dev"); got.code != exitUsage || got.stdout != "" || got.stderr == "" {
		t.Errorf("one argument: code %d, stdout %q, stderr %q; want %d and a line on stderr", got.code, got.stdout, got.stderr, exitUsage)
	}
}

// updateTestLogs is a claude that logs its arguments, and on plugin update writes Claude Code's record from
// next.json, when there is one, as the real one does.
const updateTestLogs = `#!/bin/sh
echo "$*" >> "$UPDATE_TEST_DIR/log"
[ "$1 $2" = "plugin update" ] && [ -f "$UPDATE_TEST_DIR/next.json" ] || exit 0
cp "$UPDATE_TEST_DIR/next.json" "$CLAUDE_CONFIG_DIR/plugins/installed_plugins.json"
`

// updateTestVersion is a new copy's swarm.sh that logs its path, its arguments and SWARMDEV_BIN.
const updateTestVersion = `echo "$0 $* ${SWARMDEV_BIN-unset}" >> "$UPDATE_TEST_DIR/log"
echo "new copy ran"
`

// updateTestGh serves a release whose files are all UPDATE_TEST_ASSET's bytes, then hangs in the first
// call that checks one, with its pid in gh.pid, deaf to TERM when TERM_DEAF is set.
const updateTestGh = `#!/bin/sh
[ "$1" != --version ] || { echo "gh version 99.0.0 (2026-09-15)"; exit 0; }
if [ "$1" != release ]; then
  [ -z "${TERM_DEAF:-}" ] || trap '' TERM
  echo $$ > "$UPDATE_TEST_DIR/gh.pid"
  exec sleep 60
fi
names=
while [ $# -gt 1 ]; do
  case "$1" in --dir) dir=$2 ;; --pattern) names="$names $2" ;; esac
  shift
done
for n in $names; do
  [ "$n" != SHA256SUMS ] || continue
  printf %s "$UPDATE_TEST_ASSET" > "$dir/$n"
  echo "$UPDATE_TEST_SUM  $n" >> "$dir/SHA256SUMS"
done
`

const (
	updateTestID  = "swarm-dev@swarm-dev"
	updateTestPre = "swarm-dev@swarm-dev-pre"
	// updateTestRestart ends what update prints once the plugin is updated.
	updateTestRestart = "Restart Claude Code to load the new version.\n"
)

// updateTestRecord is Claude Code's record of the user installs of one plugin at each of paths.
func updateTestRecord(t *testing.T, id string, paths ...string) string {
	t.Helper()
	installs := []map[string]string{}
	for _, path := range paths {
		installs = append(installs, map[string]string{"scope": "user", "installPath": path, "version": filepath.Base(path)})
	}
	b, err := json.Marshal(map[string]any{"version": 2, "plugins": map[string]any{id: installs}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// updateTestWrite writes a plain file, and its folder.
func updateTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// updateTestEnd runs update to its end over the claude that logs, in a folder dir that may hold next.json
// and more stubs in bin/, with now as Claude Code's record before it. It gives stdout and the log.
func updateTestEnd(t *testing.T, dir, now string, env []string, args ...string) (stdout, log string) {
	t.Helper()
	config, stubs := filepath.Join(dir, "config"), filepath.Join(dir, "bin")
	updateTestWrite(t, filepath.Join(config, "plugins/installed_plugins.json"), now)
	if err := os.MkdirAll(stubs, 0o700); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(stubs, "claude"), updateTestLogs)
	code, stdout, stderr := runMain(t, append([]string{"PATH=" + stubs + ":" + os.Getenv("PATH"),
		"CLAUDE_CONFIG_DIR=" + config, "UPDATE_TEST_DIR=" + dir}, env...), "", append([]string{"update"}, args...)...)
	if code != 0 {
		t.Errorf("update exited %d, want 0: %s", code, stderr)
	}
	b, err := os.ReadFile(filepath.Join(dir, "log"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return stdout, string(b)
}

// updateTestClaudes is the log of the two claude calls that update one plugin.
func updateTestClaudes(id string) string {
	_, market, _ := strings.Cut(id, "@")
	return "plugin marketplace update " + market + "\nplugin update " + id + "\n"
}

// If update ran another claude command, another plugin than the copy's own or the one install Claude Code
// records, or guessed one when there is none or two, a row goes red.
func TestUpdateCallsClaudeForOnePlugin(t *testing.T) {
	t.Parallel()
	one := func(id string) string { return `"` + id + `": [{"scope": "user", "installPath": "/none"}]` }
	for name, row := range map[string]struct{ id, cached, installs, want string }{
		"in the cache, both recorded":    {updateTestPre, "1", one(updateTestID) + "," + one(updateTestPre), updateTestPre},
		"from a checkout, one recorded":  {updateTestID, "", one(updateTestPre), updateTestPre},
		"from a checkout, both recorded": {updateTestID, "", one(updateTestID) + "," + one(updateTestPre), ""},
		"from a checkout, none recorded": {updateTestID, "", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, market, _ := strings.Cut(row.id, "@")
			stdout, log := updateTestEnd(t, t.TempDir(), `{"version": 2, "plugins": {`+row.installs+`}}`, nil, row.id, market, row.cached, "")
			if row.want == "" {
				if log != "" || !strings.HasPrefix(stdout, "warning: the plugin was not updated: ") || strings.Count(stdout, "\n") != 1 {
					t.Errorf("claude was called with %q and stdout is %q; want no call and one warning", log, stdout)
				}
			} else if log != updateTestClaudes(row.want) {
				t.Errorf("claude was called with %q, want %q", log, updateTestClaudes(row.want))
			}
		})
	}
}

// If update did not run the new copy once, after the plugin update and from where Claude Code records it,
// handed it a SWARMDEV_BIN, waited for it past its bound, or went quiet when it could not run it, a row
// goes red. A newer version's folder is always there.
func TestUpdateRunsTheNewCopy(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		id   string
		at   []string // the folders recorded once claude has updated the plugin
		runs bool
	}{
		"an older folder recorded":         {updateTestID, []string{"0.9.0"}, true},
		"no user install":                  {updateTestID, nil, false},
		"two user installs":                {updateTestID, []string{"0.9.0", "2.0.0"}, false},
		"no swarm.sh there":                {updateTestID, []string{"empty"}, false},
		"only another marketplace's":       {updateTestPre, []string{"0.9.0"}, false},
		"one that outlives update's bound": {updateTestID, []string{"slow"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for version, body := range map[string]string{"0.9.0": updateTestVersion, "2.0.0": updateTestVersion, "slow": "sleep 60\n"} {
				updateTestWrite(t, filepath.Join(dir, version, "bin/swarm.sh"), body)
			}
			var paths []string
			for _, version := range row.at {
				paths = append(paths, filepath.Join(dir, version))
			}
			updateTestWrite(t, filepath.Join(dir, "next.json"), updateTestRecord(t, row.id, paths...))
			began := time.Now()
			stdout, log := updateTestEnd(t, dir, updateTestRecord(t, updateTestID, "/none"), nil, updateTestID, "swarm-dev", "1", "2")
			if took := time.Since(began); took > updateTestBound {
				t.Errorf("update took %s, want at most %s", took, updateTestBound)
			}
			want, line := updateTestClaudes(updateTestID), "new copy ran\n"
			if row.runs {
				want += paths[0] + "/bin/swarm.sh version unset\n"
			} else if line, _, _ = strings.Cut(stdout, "\n"); !strings.Contains(line, "swarm.sh version") {
				t.Errorf("stdout %q does not say to run swarm.sh version", stdout)
			} else {
				line += "\n"
			}
			if log != want || stdout != line+updateTestRestart {
				t.Errorf("the calls were %q and stdout is %q; want %q, one line and the restart line", log, stdout, want)
			}
		})
	}
}

// If update's bound passed while the new copy's fetch waited for gh, and gh ran on, a row goes red. gh is in
// a group of its own there, so the new copy must stop it, and must still be there to KILL one deaf to TERM.
func TestUpdateLeavesNoGhOfTheNewCopys(t *testing.T) {
	t.Parallel()
	for _, deaf := range []string{"", "1"} {
		t.Run("deaf="+deaf, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			tree := filepath.Join(dir, "plugins/cache/swarm-dev/swarm-dev/2.0.0")
			for _, name := range []string{"bin", ".claude-plugin"} {
				if err := os.CopyFS(filepath.Join(tree, name), os.DirFS(filepath.Join("../..", name))); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"scripts/build.sh", "bin/binary.sh"} {
				b, err := os.ReadFile(filepath.Join("../..", name))
				if err != nil {
					t.Fatal(err)
				}
				text := string(b)
				if deaf != "" && name == "bin/binary.sh" {
					grace := regexp.MustCompile(`(?m)^BINARY_WITHIN_GRACE=\d+`)
					if n := len(grace.FindAllString(text, -1)); n != 1 {
						t.Fatalf("%s sets BINARY_WITHIN_GRACE on %d lines, want 1", name, n)
					}
					text = grace.ReplaceAllString(text, "BINARY_WITHIN_GRACE=1") // below updateGrace, which ends the new copy itself
				}
				updateTestWrite(t, filepath.Join(tree, name), text)
			}
			if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o700); err != nil {
				t.Fatal(err)
			}
			writeExecutable(t, filepath.Join(dir, "bin/gh"), updateTestGh)
			env := []string{"TERM_DEAF=" + deaf, "UPDATE_TEST_ASSET=asset", fmt.Sprintf("UPDATE_TEST_SUM=%x", sha256.Sum256([]byte("asset")))}
			record := updateTestRecord(t, updateTestID, tree)
			// A slow machine may not get to gh within the first bound.
			var pid int
			for _, wait := range []string{"4", "15", "60"} {
				stdout, _ := updateTestEnd(t, dir, record, env, updateTestID, "swarm-dev", "1", wait)
				b, err := os.ReadFile(filepath.Join(dir, "gh.pid"))
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if pid, err = strconv.Atoi(strings.TrimSpace(string(b))); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(stdout, "did not finish within "+wait+" s") {
					t.Errorf("stdout %q does not say the new copy was stopped", stdout)
				}
				break
			}
			if pid == 0 {
				t.Fatal("the new copy's fetch never got to gh")
			}
			if syscall.Kill(pid, syscall.SIGKILL) == nil {
				t.Errorf("gh, pid %d, was still running once update returned", pid)
			}
		})
	}
}
