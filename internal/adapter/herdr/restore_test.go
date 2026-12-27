package herdr

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// restoreTTYOut, set in the environment, makes TestRestoreOnARealTerminal the child it starts on a
// terminal: the file it writes what it found to.
const restoreTTYOut = "RESTORE_TEST_TTY_OUT"

// restoreShellNames are the variables a stub's own sh sets, which no caller gave it.
var restoreShellNames = []string{"PWD", "OLDPWD", "SHLVL", "_"}

// restoreClaudeIn writes a claude that runs script with /bin/sh into a new folder, at mode, and gives
// the folder.
func restoreClaudeIn(t *testing.T, script string, mode os.FileMode) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"+script+"\n"), mode); err != nil {
		t.Fatal(err)
	}
	return dir
}

// restoreOutput makes *std, os.Stdout or os.Stderr, a file until the test ends, and gives its path.
func restoreOutput(t *testing.T, std **os.File) string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	old := *std
	*std = f
	t.Cleanup(func() {
		*std = old
		_ = f.Close()
	})
	return f.Name()
}

// restoreRead gives the text of the file at path.
func restoreRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// restoreWant checks how a run ended: exit code exit, or -1 and the signal sig.
func restoreWant(t *testing.T, got iface.StartResult, exit int, sig syscall.Signal) {
	t.Helper()
	if got.Exit != exit || got.Signal != int(sig) || got.NoStart != nil || got.Cut || got.Stop != nil || got.Output != nil {
		t.Errorf("RunAttached gave %+v; want exit %d, signal %d and nothing else", got, exit, sig)
	}
}

// If RunAttached drops an argument, the caller's stdin, stdout or stderr, or the exit code, a restored
// agent starts wrong or its end is lost; if it finds claude on this process's PATH, or lets one of
// this process's variables through, the user's environment reaches the agent: this goes red.
func TestRestoreRunAttachedPassesArgsFilesAndExit(t *testing.T) {
	stub(t, "claude", `echo "the claude on this process's PATH"`)
	t.Setenv("RESTORE_TEST_SECRET", "this process's own")
	dir := restoreClaudeIn(t, `printf '[%s]' "$@"
read -r line
echo " stdin:$line"
echo problem >&2
/usr/bin/env
exit 7`, 0o755)
	pluginStdin(t, "typed\n")
	stdout, stderr := restoreOutput(t, &os.Stdout), restoreOutput(t, &os.Stderr)
	env := []string{"PATH=" + dir, "RESTORE_TEST_VAR=a b"}
	restoreWant(t, Runner{}.RunAttached([]string{"--resume", "a b", ""}, env), 7, 0)
	first, rest, _ := strings.Cut(restoreRead(t, stdout), "\n")
	if want := "[--resume][a b][] stdin:typed"; first != want {
		t.Errorf("claude printed %q, want %q", first, want)
	}
	if got, want := restoreRead(t, stderr), "problem\n"; got != want {
		t.Errorf("claude's stderr was %q, want %q", got, want)
	}
	got := slices.DeleteFunc(strings.Fields(strings.ReplaceAll(rest, "a b", "a_b")), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(restoreShellNames, name)
	})
	slices.Sort(got)
	if want := []string{"PATH=" + dir, "RESTORE_TEST_VAR=a_b"}; !slices.Equal(got, want) {
		// This process's own may hold a credential, so none of what claude got is printed.
		t.Errorf("claude's environment held %d variables, want the %d it was given and no other", len(got), len(want))
	}
}

// If a nil environment reaches os/exec as nil, claude gets this process's own: this goes red.
func TestRestoreTryGivesNoEnvironmentForNone(t *testing.T) {
	t.Setenv("RESTORE_TEST_SECRET", "this process's own")
	stdout := restoreOutput(t, &os.Stdout)
	cmd, err := restoreTry(restoreClaudeIn(t, `echo "secret:${RESTORE_TEST_SECRET-unset}"`, 0o755), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if got, want := restoreRead(t, stdout), "secret:unset\n"; got != want {
		t.Errorf("claude printed %q, want %q", got, want)
	}
}

// If the lookup stops at a claude that cannot start, reads another PATH than env's last, or loses why
// none started, a restore fails where os.execvpe's worked, or says nothing is there when one is: this
// goes red.
func TestRestoreLooksClaudeUpAsExecvpe(t *testing.T) {
	good := restoreClaudeIn(t, "exit 5", 0o755)
	other := restoreClaudeIn(t, "exit 6", 0o755)
	unrunnable := restoreClaudeIn(t, "exit 6", 0o644)
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	none, file := t.TempDir(), filepath.Join(good, "claude")
	t.Chdir(good)
	for _, c := range []struct {
		name string
		env  []string
		exit int
		why  error // what NoStart wraps, or nil when claude starts
	}{
		{"the first of two", []string{"PATH=" + good + ":" + other}, 5, nil},
		{"past a missing folder, a file and a folder without it", []string{"PATH=" + none + "/gone:" + file + ":" + none + ":" + good}, 5, nil},
		{"past one that is not executable", []string{"PATH=" + unrunnable + ":" + good}, 5, nil},
		{"past a folder called claude", []string{"PATH=" + folder + ":" + good}, 5, nil},
		{"on the last PATH", []string{"PATH=" + other, "PATH=" + good}, 5, nil},
		{"in the current folder for an empty element", []string{"PATH=" + none + ":"}, 5, nil},
		{"none, one not executable", []string{"PATH=" + none + ":" + unrunnable + ":" + none}, -1, syscall.EACCES},
		{"none at all", []string{"PATH=" + none}, -1, syscall.ENOENT},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := Runner{}.RunAttached(nil, c.env)
			if got.Exit != c.exit || !errors.Is(got.NoStart, c.why) || got.Signal != 0 {
				t.Errorf("RunAttached gave %+v; want exit %d, no start %v", got, c.exit, c.why)
			}
		})
	}
	if got, want := restoreDirs([]string{"XPATH=/x"}), []string{"/bin", "/usr/bin"}; !slices.Equal(got, want) {
		t.Errorf("with no PATH in env the folders are %q, want os.defpath's %q", got, want)
	}
}

// restoreSignalled runs a claude that notes sig in a file and then dies of it, sends sig to this
// process once that claude is up, and gives the result and the note. A claude that never got sig is
// KILLed once killBound has passed.
func restoreSignalled(t *testing.T, sig syscall.Signal, name string) (iface.StartResult, string) {
	t.Helper()
	guard := make(chan os.Signal, 1) // so a RunAttached that catches nothing fails its test, and does not end the run
	signal.Notify(guard, sig)
	defer signal.Stop(guard)
	pids, log := filepath.Join(t.TempDir(), "pids"), filepath.Join(t.TempDir(), "log")
	dir := restoreClaudeIn(t, `trap 'echo got >> "$RESTORE_TEST_LOG"; trap - `+name+`; kill -`+name+` $$' `+name+`
echo $$ > "$RESTORE_TEST_PIDS"
n=0
while [ $n -lt `+sleepSecs+`0 ]; do sleep 0.1; n=$((n + 1)); done`, 0o755)
	done := make(chan iface.StartResult, 1)
	go func() {
		done <- Runner{}.RunAttached(nil, []string{"PATH=" + dir + stubPath, "RESTORE_TEST_PIDS=" + pids, "RESTORE_TEST_LOG=" + log})
	}()
	for waited := time.Duration(0); len(pluginPids(pids)) == 0 && waited < startBound; waited += pollEvery {
		time.Sleep(pollEvery)
	}
	if err := syscall.Kill(os.Getpid(), sig); err != nil {
		t.Fatal(err)
	}
	var got iface.StartResult
	select {
	case got = <-done:
	case <-time.After(killBound):
		pluginKill(pids)
		got = <-done
	}
	b, _ := os.ReadFile(log) // a missing file is a signal that never came, which the caller checks for
	return got, string(b)
}

// If a TERM, HUP or INT sent to this process is not passed to claude, a stop of the restore leaves
// the agent running, or ends the restore alone; if the result loses the signal, the caller cannot
// exit 128+N: this goes red.
func TestRestorePassesSignalsOn(t *testing.T) {
	for name, sig := range map[string]syscall.Signal{"TERM": syscall.SIGTERM, "HUP": syscall.SIGHUP, "INT": syscall.SIGINT} {
		t.Run(name, func(t *testing.T) {
			if signal.Ignored(sig) {
				t.Skipf("this run started with %s ignored, so RunAttached leaves it ignored", name)
			}
			got, log := restoreSignalled(t, sig, name)
			restoreWant(t, got, -1, sig)
			if log != "got\n" {
				t.Errorf("claude noted %q, want %q: the %s to this process did not reach it once", log, "got\n", name)
			}
		})
	}
}

// If a claude something else killed reads as a plain -1, the caller has no signal to exit 128+N for:
// this goes red.
func TestRestoreNamesTheSignalThatKilledClaude(t *testing.T) {
	dir := restoreClaudeIn(t, "kill -KILL $$", 0o755)
	restoreWant(t, Runner{}.RunAttached(nil, []string{"PATH=" + dir}), -1, syscall.SIGKILL)
}

// If RunAttached catches a signal this process has ignored, claude no longer inherits the ignore, and
// one started under nohup dies on the HUP it was to outlive: this goes red.
func TestRestoreLeavesIgnoredSignalsIgnored(t *testing.T) {
	sigs := []os.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT}
	signal.Ignore(sigs...)
	defer func() { // signal.Reset would leave them ignored, for every later test and its stubs
		back := make(chan os.Signal, len(sigs))
		signal.Notify(back, sigs...)
		signal.Stop(back)
	}()
	dir := restoreClaudeIn(t, "kill -HUP $$; kill -INT $$; kill -TERM $$; exit 3", 0o755)
	restoreWant(t, Runner{}.RunAttached(nil, []string{"PATH=" + dir}), 3, 0)
}

// If TTYName names a terminal for a stdin that is none, such as tty's "not a tty", the agent's GPG_TTY
// names no terminal: this goes red.
func TestRestoreTTYNameGivesNoneForAFile(t *testing.T) {
	pluginStdin(t, "typed\n")
	if got := (Runner{}).TTYName(); got != "" {
		t.Errorf("TTYName() on a file = %q, want none", got)
	}
}

// restoreOnTerminal is what TestRestoreOnARealTerminal's child does on its terminal: it writes out
// whether TTYName names the terminal stdin is, then runs a claude that adds the line it reads there.
func restoreOnTerminal(t *testing.T, out string) {
	named := "other"
	in, inErr := os.Stdin.Stat()
	if tty, err := os.Stat(Runner{}.TTYName()); err == nil && inErr == nil && os.SameFile(in, tty) {
		named = "stdin's"
	}
	if err := os.WriteFile(out, []byte("tty:"+named+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// macOS's script types an end of file (^D) ahead of the line, which ends the first read.
	dir := restoreClaudeIn(t, `read -r line || read -r line; echo "claude:$line" >> "$RESTORE_TEST_LOG"`, 0o755)
	restoreWant(t, Runner{}.RunAttached(nil, []string{"PATH=" + dir, "RESTORE_TEST_LOG=" + out}), 0, 0)
}

// If RunAttached starts claude in a group of its own, the terminal stops it at its first read, and if
// TTYName names another terminal, or none, gpg asks for the passphrase nowhere: this goes red. script
// gives this test's child a real terminal, with one typed line waiting on it.
func TestRestoreOnARealTerminal(t *testing.T) {
	if out := os.Getenv(restoreTTYOut); out != "" {
		restoreOnTerminal(t, out)
		return
	}
	out := filepath.Join(t.TempDir(), "out")
	ctx, cancel := context.WithTimeout(context.Background(), startBound)
	defer cancel()
	// The timeout ends a child whose claude the terminal has stopped: script's own end does not.
	child := []string{os.Args[0], "-test.run=^TestRestoreOnARealTerminal$", "-test.timeout=" + startBound.String()}
	args := append([]string{"-q", "/dev/null"}, child...) // BSD's script
	if runtime.GOOS == "linux" {
		args = []string{"-qec", "'" + strings.Join(child, "' '") + "'", "/dev/null"}
	}
	cmd := exec.CommandContext(ctx, "script", args...)
	cmd.Env = append(os.Environ(), restoreTTYOut+"="+out, "SHELL=/bin/sh")
	cmd.Stdin = strings.NewReader("typed\n")
	cmd.WaitDelay = killBound
	said, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("script: %v\n%s", err, said)
	}
	if got, want := restoreRead(t, out), "tty:stdin's\nclaude:typed\n"; got != want {
		t.Errorf("on a terminal the child wrote %q, want %q; script said:\n%s", got, want, said)
	}
}
