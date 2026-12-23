package git

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// stubGit puts a git on PATH that runs script under sh, and gives the folder it is in.
func stubGit(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

// readPID reads the process id the stub wrote to path.
func readPID(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

// If Run dropped -C, the args, the extra environment or the closed stdin, or gave stdout and stderr
// in place of each other, the stub's output here would differ.
func TestRunPassesCall(t *testing.T) {
	stubGit(t, `printf 'args:'; printf ' [%s]' "$@"; printf '\n'
printf 'X=%s Y=%s\n' "$X" "$Y"
if IFS= read -r line; then printf 'stdin: %s\n' "$line"; else echo 'stdin: none'; fi
printf 'to stderr\r\n' >&2
exit 3
`)
	t.Setenv("Y", "old")
	got, err := Repo{}.Run(iface.GitCall{Dir: "/some dir", Env: []string{"X=1", "Y=new"}, Bound: 10 * time.Second, Args: []string{"fetch", "-q", "a b"}})
	if err != nil {
		t.Fatal(err)
	}
	want := iface.GitResult{
		Code:   3,
		Stdout: "args: [-C] [/some dir] [fetch] [-q] [a b]\nX=1 Y=new\nstdin: none\n",
		Stderr: "to stderr\r\n",
	}
	if got != want {
		t.Errorf("Run = %#v\nwant %#v", got, want)
	}
}

// If Run gave Go's own ExitCode, a git a signal killed would give -1, not minus the signal, and
// report's "exit N" would differ from report.py's.
func TestRunSignalCode(t *testing.T) {
	stubGit(t, "kill -TERM $$\n")
	got, err := Repo{}.Run(iface.GitCall{Dir: ".", Bound: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if got.Code != -int(syscall.SIGTERM) || got.TimedOut {
		t.Errorf("Run of a git killed by SIGTERM = %#v, want Code %d and not TimedOut", got, -int(syscall.SIGTERM))
	}
}

// If Run dropped the bound's kill, git would sleep out its 30 s; if it read on past the bound, the
// child git leaves holding its stdout would keep Run waiting the same 30 s. Either way Run returns
// late. A Code of minus SIGKILL shows git itself was killed, and Run has reaped it.
func TestRunKillsAtBound(t *testing.T) {
	dir := stubGit(t, `sleep 30 & echo $! > "$(dirname "$0")/child"
exec sleep 30
`)
	child := filepath.Join(dir, "child")
	t.Cleanup(func() {
		if _, err := os.Stat(child); err == nil {
			_ = syscall.Kill(readPID(t, child), syscall.SIGTERM)
		}
	})
	const bound = 5 * time.Second // long enough for a loaded machine to start sh and its child
	start := time.Now()
	got, err := Repo{}.Run(iface.GitCall{Dir: ".", Bound: bound})
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if !got.TimedOut || got.Code != -int(syscall.SIGKILL) {
		t.Errorf("Run past the bound = %#v, want TimedOut and Code %d", got, -int(syscall.SIGKILL))
	}
	if limit := bound + 3*time.Second; took > limit {
		t.Errorf("Run took %v, want at most %v: the bound and slack", took, limit)
	}
	if _, err := os.Stat(child); err != nil {
		t.Errorf("the stub's child that holds stdout never started within %v, so the test did not check it: %v", bound, err)
	}
}

// gitGone reports whether pid has ended and been reaped within wait, as signal 0 then gives ESRCH. An
// orphan the kill ended is reaped by init, not by the test.
func gitGone(pid int, wait time.Duration) bool {
	for end := time.Now().Add(wait); ; time.Sleep(50 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

// With Group, the bound's end kills what git started too: a child that sleeps on, holding git's stdout,
// whether git itself hangs or has exited. If Run killed only git, or left the group alone once git had
// exited, the child would live out its 30 s and a check goes red. The fake ssh a hung fetch leaves is
// such a child, and status's diff fixtures saw it outlive the read.
func TestRunGroupKillsAtBound(t *testing.T) {
	for _, tc := range []struct {
		name, last string
		repo       Repo
	}{
		{"git hangs", "exec sleep 30", Repo{Group: true}},
		{"git exits, its child holds stdout", "exit 0", Repo{Group: true}},
		{"git hangs in its own session", "exec sleep 30", Repo{Session: true}},
	} {
		dir := stubGit(t, "sleep 30 & echo $! > \"$(dirname \"$0\")/child\"\n"+tc.last+"\n")
		child := filepath.Join(dir, "child")
		t.Cleanup(func() {
			if _, err := os.Stat(child); err == nil {
				_ = syscall.Kill(readPID(t, child), syscall.SIGTERM)
			}
		})
		const bound = 5 * time.Second // long enough for a loaded machine to start sh and its child, as above
		got, err := tc.repo.Run(iface.GitCall{Dir: ".", Bound: bound})
		if err != nil {
			t.Fatal(err)
		}
		if !got.TimedOut {
			t.Errorf("%s: Run = %#v, want TimedOut", tc.name, got)
		}
		if _, err := os.Stat(child); err != nil {
			t.Errorf("%s: the stub's child never started, so the test did not check it: %v", tc.name, err)
			continue
		}
		if pid := readPID(t, child); !gitGone(pid, 3*time.Second) {
			t.Errorf("%s: the child %d still runs 3 s after Run returned; want it killed with git's group", tc.name, pid)
		}
	}
}

// With Session, git leads a session of its own, so it has no terminal to prompt on. If Run dropped
// Setsid, git's session id would be the test's, not its own pid.
func TestRunSessionOwnSession(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	stubGit(t, "exec '"+self+"' "+signerHelperArg+"\n")
	got, err := Repo{Session: true}.Run(iface.GitCall{Dir: ".", Bound: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	var pid, sid string
	for line := range strings.SplitSeq(got.Stdout, "\n") {
		switch key, value, _ := strings.Cut(line, " "); key {
		case "pid":
			pid = value
		case "sid":
			sid = value
		}
	}
	if pid == "" || sid != pid {
		t.Errorf("git's session id is %q and its pid %q, want them equal: a session leader; its stdout:\n%s", sid, pid, got.Stdout)
	}
}

// If Run let a bound of zero through, the context would end before git started, and the caller
// would get "context deadline exceeded", which does not say the bound was wrong.
func TestRunRefusesNoBound(t *testing.T) {
	stubGit(t, "exit 0\n")
	if _, err := (Repo{}).Run(iface.GitCall{Dir: "."}); !errors.Is(err, errBound) {
		t.Errorf("Run with no bound gave %v, want %v", err, errBound)
	}
}

// If Run hid a git it could not start behind a result, its caller could not tell it from a git that
// ran and failed.
func TestRunNoGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := (Repo{}).Run(iface.GitCall{Dir: ".", Bound: time.Second}); err == nil {
		t.Error("Run with no git on PATH gave no error")
	}
}

// The blob ids git hash-object gives for "hello\n" and for no bytes, written out so a change to what
// reaches git's stdin goes red.
const (
	helloBlob = "ce013625030ba8dba906f756967f9e9ca394464a"
	emptyBlob = "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391"
)

// If Run dropped Stdin, git hash-object --stdin would hash no bytes and give the empty blob's id; if
// it gave git a stdin of its own for an empty Stdin (the test's, say), git would hash that or wait on
// it. The real git, not the stub, reads the bytes.
func TestRunPassesStdin(t *testing.T) {
	for _, c := range []struct{ name, stdin, want string }{
		{"Stdin reaches git", "hello\n", helloBlob},
		{"an empty Stdin gives git none", "", emptyBlob},
	} {
		got, err := Repo{}.Run(iface.GitCall{Dir: t.TempDir(), Bound: 30 * time.Second, Args: []string{"hash-object", "--stdin"}, Stdin: c.stdin})
		if err != nil {
			t.Fatal(err)
		}
		if got.Code != 0 || got.Stdout != c.want+"\n" || got.TimedOut {
			t.Errorf("%s: Run = %#v, want Code 0 and stdout %q", c.name, got, c.want+"\n")
		}
	}
}

// If Run held its end of git's stdin open, or waited on the write, past the bound, a git that never
// reads (here one that sleeps, with more than a pipe holds to write) would keep Run waiting the
// stub's 30 s.
func TestRunStdinUnreadAtBound(t *testing.T) {
	stubGit(t, "exec sleep 30\n")
	const bound = 3 * time.Second
	start := time.Now()
	got, err := Repo{}.Run(iface.GitCall{Dir: ".", Bound: bound, Stdin: strings.Repeat("x", 1<<20)})
	if err != nil {
		t.Fatal(err)
	}
	if !got.TimedOut {
		t.Errorf("Run of a git that never reads its stdin = %#v, want TimedOut", got)
	}
	if took, limit := time.Since(start), bound+3*time.Second; took > limit {
		t.Errorf("Run took %v, want at most %v: the bound and slack", took, limit)
	}
}

// With MaxLines, Run stops at the cut as head -n does: it keeps the first lines and kills git. The
// stub prints its 10 lines, then waits on a FIFO nobody writes. If Run read past the cut, it would
// wait out the 30 s bound for the stub's output to end, and the stub would be left waiting.
func TestRunCutsAtMaxLines(t *testing.T) {
	dir := stubGit(t, `echo $$ > "$(dirname "$0")/pid"
i=1; while [ $i -le 10 ]; do echo "line $i"; i=$((i+1)); done
read -r _ < "$(dirname "$0")/fifo"
`)
	fifo, pidFile := filepath.Join(dir, "fifo"), filepath.Join(dir, "pid")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := os.Stat(pidFile); err == nil {
			_ = syscall.Kill(readPID(t, pidFile), syscall.SIGKILL)
		}
	})
	start := time.Now()
	got, err := Repo{}.Run(iface.GitCall{Dir: ".", Bound: 30 * time.Second, MaxLines: 3})
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if got.Stdout != "line 1\nline 2\nline 3\n" || !got.Cut || got.TimedOut {
		t.Errorf("Run with MaxLines 3 = %#v, want the first 3 lines, Cut and not TimedOut", got)
	}
	if limit := 5 * time.Second; took > limit {
		t.Errorf("Run took %v, want at most %v: it read on past the cut", took, limit)
	}
	if !gitGone(readPID(t, pidFile), 2*time.Second) {
		t.Error("the stub git still runs after the cut")
	}
}

// With MaxLines 0, Run reads stdout to its end, as before it had a cut.
func TestRunNoMaxLinesReadsAll(t *testing.T) {
	stubGit(t, `i=1; while [ $i -le 10 ]; do echo "line $i"; i=$((i+1)); done
`)
	got, err := Repo{}.Run(iface.GitCall{Dir: ".", Bound: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(got.Stdout, "\n") != 10 || got.Cut || got.Code != 0 {
		t.Errorf("Run with MaxLines 0 = %#v, want all 10 lines, no Cut and Code 0", got)
	}
}
