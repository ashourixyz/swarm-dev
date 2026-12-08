package git

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// signerHelperArg, as the test binary's first argument, makes the binary the program RunSigner's
// tests run: it reports on the process it is, writes a line to its stderr and exits signerHelperExit.
const signerHelperArg = "signer-helper"

// signerHelperExit is the helper's exit code, which no exec failure gives.
const signerHelperExit = 3

// signerBound is the bound the tests that run past it pass: long enough for a loaded machine to
// start sh and its child.
const signerBound = 5 * time.Second

// signerSlack is how long past its bound a cut run may take to return.
const signerSlack = 3 * time.Second

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == signerHelperArg {
		os.Exit(signerHelper(os.Args[2:]))
	}
	os.Exit(m.Run())
}

// signerHelper prints its arguments, its folder, whether its stdin and stderr are the null device,
// and its pid and session id, one key and value to a line. It writes a line to its stderr too.
func signerHelper(args []string) int {
	null, err := os.Stat(os.DevNull)
	if err != nil {
		fmt.Println("error", err)
		return 1
	}
	isNull := func(f *os.File) bool {
		info, err := f.Stat()
		return err == nil && os.SameFile(info, null)
	}
	wd, err := os.Getwd()
	if err != nil {
		fmt.Println("error", err)
		return 1
	}
	sid, err := ownSession()
	if err != nil {
		fmt.Println("error", err)
		return 1
	}
	fmt.Printf("args %q\ncwd %s\nstdin-null %t\nstderr-null %t\npid %d\nsid %d\n",
		args, wd, isNull(os.Stdin), isNull(os.Stderr), os.Getpid(), sid)
	fmt.Fprintln(os.Stderr, "to stderr")
	return signerHelperExit
}

// runHelper runs the test binary as the signer through RunSigner, in dir with args, and gives the
// result and the helper's report by key.
func runHelper(t *testing.T, dir string, args ...string) (iface.SignerResult, map[string]string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Repo{}.RunSigner(iface.SignerCall{Dir: dir, Bound: time.Minute, Argv: append([]string{self, signerHelperArg}, args...)})
	if err != nil {
		t.Fatal(err)
	}
	report := map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(got.Stdout, "\n"), "\n") {
		key, value, _ := strings.Cut(line, " ")
		report[key] = value
	}
	return got, report
}

// stubSigner writes a program that runs script under sh into a new folder, and gives its path.
//
// It holds syscall.ForkLock for reading while the file is open for writing, which guards an
// ETXTBSY race (golang/go#22315). The signer tests run in parallel. A test that forks while the
// stub is open hands its child the write descriptor, and the child holds it until its own exec.
// Linux then refuses to exec the stub: "text file busy". Every fork in the syscall package takes
// ForkLock for writing, so no fork can start while the stub is open. Writing to a temporary name
// and renaming it into place would not help: the renamed file is the same file the child holds.
func stubSigner(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "signer")
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755)
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// gone says whether the process pid has ended, giving a killed one up to signerSlack to be reaped by
// init.
func gone(pid int) bool {
	for end := time.Now().Add(signerSlack); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if syscall.Kill(pid, 0) != nil {
			return true
		}
	}
	return false
}

// If RunSigner dropped Argv's arguments, gave the program a stdin, or passed its stderr on or into
// stdout, the report here would differ; if it lost the exit code or the stdout, so would the result.
func TestRunSignerQuickProgram(t *testing.T) {
	t.Parallel()
	got, report := runHelper(t, "", "a b", "c")
	if got.Code != signerHelperExit || got.TimedOut {
		t.Errorf("RunSigner of a quick program = %#v, want Code %d and not TimedOut", got, signerHelperExit)
	}
	for key, want := range map[string]string{"args": `["a b" "c"]`, "stdin-null": "true", "stderr-null": "true"} {
		if report[key] != want {
			t.Errorf("the program's %s is %q, want %q; its stdout:\n%s", key, report[key], want, got.Stdout)
		}
	}
	if strings.Contains(got.Stdout, "to stderr") {
		t.Errorf("the program's stderr reached its stdout:\n%s", got.Stdout)
	}
}

// If RunSigner dropped Setsid, the program would stay in the test's session and process group, so
// the kill at the bound, sent to the group the program's pid names, would reach no group of its
// own. Its session id would then not be its pid.
func TestRunSignerOwnSession(t *testing.T) {
	t.Parallel()
	got, report := runHelper(t, "")
	if report["pid"] == "" || report["sid"] != report["pid"] {
		t.Errorf("the program's session id is %q and its pid %q, want them equal: a session leader; its stdout:\n%s",
			report["sid"], report["pid"], got.Stdout)
	}
}

// If RunSigner ignored Dir, the program would run in the caller's folder; if it gave "" a folder of
// its own, the program would not run in the caller's, as sign_call's does.
func TestRunSignerDir(t *testing.T) {
	t.Parallel()
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"", t.TempDir()} {
		want := dir
		if dir == "" {
			want = here
		}
		want, err := filepath.EvalSymlinks(want)
		if err != nil {
			t.Fatal(err)
		}
		got, report := runHelper(t, dir)
		cwd, err := filepath.EvalSymlinks(report["cwd"])
		if err != nil || cwd != want {
			t.Errorf("with Dir %q the program ran in %q, want %q; its stdout:\n%s", dir, report["cwd"], want, got.Stdout)
		}
	}
}

// If RunSigner killed only the program at the bound, not its process group, the grandchild the
// program left holding its stdout would live on. If it never set TimedOut, its caller would read a
// cut run as whole. If it read on past the bound, it would return 30 s late.
func TestRunSignerKillsGroupAtBound(t *testing.T) {
	t.Parallel()
	prog := stubSigner(t, `printf 'before\n'
sleep 30 & echo $! > "$(dirname "$0")/child"
exit 0
`)
	child := filepath.Join(filepath.Dir(prog), "child")
	t.Cleanup(func() {
		if _, err := os.Stat(child); err == nil {
			_ = syscall.Kill(readPID(t, child), syscall.SIGKILL)
		}
	})
	start := time.Now()
	got, err := Repo{}.RunSigner(iface.SignerCall{Bound: signerBound, Argv: []string{prog}})
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if want := (iface.SignerResult{Code: 0, Stdout: "before\n", TimedOut: true}); got != want {
		t.Errorf("RunSigner of a program whose grandchild holds its stdout = %#v, want %#v", got, want)
	}
	if limit := signerBound + signerSlack; took > limit {
		t.Errorf("RunSigner took %v, want at most %v: the bound and slack", took, limit)
	}
	if _, err := os.Stat(child); err != nil {
		t.Errorf("the grandchild never started within %v, so the test did not check it: %v", signerBound, err)
	} else if pid := readPID(t, child); !gone(pid) {
		t.Errorf("the grandchild %d the program left running outlived the bound", pid)
	}
}

// If RunSigner bounded only the read of stdout, a program that closes its stdout and runs on would
// keep it waiting the 30 s the program sleeps. Code minus SIGKILL shows the program itself was
// killed.
func TestRunSignerKillsProgramPastBound(t *testing.T) {
	t.Parallel()
	prog := stubSigner(t, "printf 'early\\n'\nexec >/dev/null\nexec sleep 30\n")
	start := time.Now()
	got, err := Repo{}.RunSigner(iface.SignerCall{Bound: signerBound, Argv: []string{prog}})
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if want := (iface.SignerResult{Code: -int(syscall.SIGKILL), Stdout: "early\n", TimedOut: true}); got != want {
		t.Errorf("RunSigner of a program that runs past the bound = %#v, want %#v", got, want)
	}
	if limit := signerBound + signerSlack; took > limit {
		t.Errorf("RunSigner took %v, want at most %v: the bound and slack", took, limit)
	}
}

// If RunSigner let a bound of zero or less through, the bound would cut every run at once, and the
// caller would read a mistake as a signer that hung.
func TestRunSignerRefusesNoBound(t *testing.T) {
	t.Parallel()
	prog := stubSigner(t, "exit 0\n")
	for _, bound := range []time.Duration{0, -time.Second} {
		if _, err := (Repo{}).RunSigner(iface.SignerCall{Bound: bound, Argv: []string{prog}}); !errors.Is(err, errBound) {
			t.Errorf("RunSigner with bound %v gave %v, want %v", bound, err, errBound)
		}
	}
}

// If RunSigner hid a program it could not start behind a result, its caller could not tell it from
// a signer that ran and failed. An Argv with no program would index past its end.
func TestRunSignerNoProgram(t *testing.T) {
	t.Parallel()
	for _, argv := range [][]string{{filepath.Join(t.TempDir(), "none")}, {"swarm-signer-none"}} {
		if _, err := (Repo{}).RunSigner(iface.SignerCall{Bound: time.Second, Argv: argv}); err == nil {
			t.Errorf("RunSigner of %q, which does not exist, gave no error", argv)
		}
	}
	if _, err := (Repo{}).RunSigner(iface.SignerCall{Bound: time.Second}); !errors.Is(err, errNoProgram) {
		t.Errorf("RunSigner with no Argv gave %v, want %v", err, errNoProgram)
	}
}

// stubOnPath writes an executable named name into dir.
func stubOnPath(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// If LookPath stopped searching PATH, or found a name PATH does not hold, gpg_blocked's bare-name
// gpg.program would resolve wrongly.
func TestLookPathFindsStub(t *testing.T) {
	dir := t.TempDir()
	stubOnPath(t, dir, "swarm-signer-stub")
	t.Setenv("PATH", filepath.Join(t.TempDir(), "empty")+string(os.PathListSeparator)+dir)
	if got, err := (Repo{}).LookPath("swarm-signer-stub"); err != nil || got != filepath.Join(dir, "swarm-signer-stub") {
		t.Errorf("LookPath of a stub on PATH = %q, %v; want %q", got, err, filepath.Join(dir, "swarm-signer-stub"))
	}
	if got, err := (Repo{}).LookPath("swarm-signer-none"); !errors.Is(err, exec.ErrNotFound) || got != "" {
		t.Errorf("LookPath of a missing name = %q, %v; want \"\" and %v", got, err, exec.ErrNotFound)
	}
}

// If LookPath gave a program found through PATH's empty entry, the caller's probe would run whatever
// program of that name sits in the caller's folder; shutil.which gives that relative path, and the
// Go says not found. A name the folder does not hold is still found further along PATH. RunSigner
// refuses the bare name the same way.
func TestLookPathEmptyEntry(t *testing.T) {
	here, there := t.TempDir(), t.TempDir()
	stubOnPath(t, here, "swarm-signer-here")
	stubOnPath(t, there, "swarm-signer-there")
	t.Chdir(here)
	t.Setenv("PATH", string(os.PathListSeparator)+there)
	if got, err := (Repo{}).LookPath("swarm-signer-here"); !errors.Is(err, exec.ErrDot) || got != "" {
		t.Errorf("LookPath of a name found through PATH's empty entry = %q, %v; want \"\" and %v", got, err, exec.ErrDot)
	}
	if got, err := (Repo{}).LookPath("swarm-signer-there"); err != nil || got != filepath.Join(there, "swarm-signer-there") {
		t.Errorf("LookPath past PATH's empty entry = %q, %v; want %q", got, err, filepath.Join(there, "swarm-signer-there"))
	}
	if _, err := (Repo{}).RunSigner(iface.SignerCall{Bound: time.Second, Argv: []string{"swarm-signer-here"}}); !errors.Is(err, exec.ErrDot) {
		t.Errorf("RunSigner of a name found through PATH's empty entry gave %v, want %v", err, exec.ErrDot)
	}
}

// If LookPath fell back to a default path with PATH unset, as shutil.which does, the Go would find
// /bin/sh where the iface doc says every name is an error. An empty PATH finds nothing either way.
func TestLookPathNoPath(t *testing.T) {
	t.Setenv("PATH", "")
	if got, err := (Repo{}).LookPath("sh"); !errors.Is(err, exec.ErrNotFound) || got != "" {
		t.Errorf("LookPath with PATH empty = %q, %v; want \"\" and %v", got, err, exec.ErrNotFound)
	}
	if err := os.Unsetenv("PATH"); err != nil { // t.Setenv puts PATH back when the test ends
		t.Fatal(err)
	}
	if got, err := (Repo{}).LookPath("sh"); !errors.Is(err, exec.ErrNotFound) || got != "" {
		t.Errorf("LookPath with PATH unset = %q, %v; want \"\" and %v", got, err, exec.ErrNotFound)
	}
}
