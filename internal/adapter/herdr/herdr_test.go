package herdr

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stubPath is the PATH a stub runs under: the stub's folder first, then the system's, for sleep and
// the rest a stub script runs.
const stubPath = ":/usr/bin:/bin"

const (
	cutBound   = 300 * time.Millisecond // the bound a test sets on a stub that sleeps
	killBound  = 10 * time.Second       // how soon a cut run must return: well under sleepSecs
	sleepSecs  = "30"
	runBound   = 10 * time.Second // the bound on a stub that answers at once, on a slow machine
	startBound = 20 * time.Second // how long a child may take to open its file, on a slow machine
	pollEvery  = 50 * time.Millisecond
	// holdBound is the bound on a herdr that exits at once but leaves a child holding its stdout for
	// holdSecs: long enough for the stub's sh to exit first on a slow machine, short of the child.
	holdBound = 3 * time.Second
	holdSecs  = "8"
)

// stub puts a program called name that runs script with /bin/sh first on PATH.
func stub(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+stubPath)
}

// timed runs fn and fails the test unless it returns within killBound.
func timed(t *testing.T, what string, fn func()) {
	t.Helper()
	start := time.Now()
	fn()
	if took := time.Since(start); took > killBound {
		t.Errorf("%s took %s past a %s bound: the bound did not kill it", what, took, cutBound)
	}
}

// If Processes dropped -A or -o, or the columns, the stub's echo of its arguments would differ.
func TestProcessesGivesPsOutput(t *testing.T) {
	stub(t, "ps", `echo "args: $*"; echo "1 0 init"`)
	got, err := Runner{}.Processes("pid=,ppid=,command=", runBound)
	if want := "args: -A -o pid=,ppid=,command=\n1 0 init\n"; err != nil || got != want {
		t.Errorf("Processes() = %q, %v; want %q, nil", got, err, want)
	}
}

// If Processes took a failed ps as a good read, a caller would walk a partial list.
func TestProcessesFailsOnFailedPs(t *testing.T) {
	stub(t, "ps", `echo partial; exit 1`)
	if _, err := (Runner{}).Processes("pid=", runBound); err == nil {
		t.Error("Processes() on a ps that exits 1 gave no error")
	}
}

// If Processes ran ps without its bound, a hung ps would hang the caller.
func TestProcessesFailsPastBound(t *testing.T) {
	stub(t, "ps", "exec sleep "+sleepSecs)
	timed(t, "Processes", func() {
		if _, err := (Runner{}).Processes("pid=", cutBound); err == nil {
			t.Error("Processes() on a ps past its bound gave no error")
		}
	})
}

// If ProcessesWide dropped -ww, ps would cut a long command line, and a merge named past the cut
// would not be seen; if it dropped -A, -o or the columns, the stub's echo would differ too.
func TestProcessesWideGivesPsOutput(t *testing.T) {
	stub(t, "ps", `echo "args: $*"; echo "1 0 init"`)
	got, err := Runner{}.ProcessesWide("command=", runBound)
	if want := "args: -A -ww -o command=\n1 0 init\n"; err != nil || got != want {
		t.Errorf("ProcessesWide() = %q, %v; want %q, nil", got, err, want)
	}
}

// If ProcessesWide took a failed ps as a good read, a caller would read a partial list as whole.
func TestProcessesWideFailsOnFailedPs(t *testing.T) {
	stub(t, "ps", `echo partial; exit 1`)
	if _, err := (Runner{}).ProcessesWide("command=", runBound); err == nil {
		t.Error("ProcessesWide() on a ps that exits 1 gave no error")
	}
}

// If ProcessesWide ran ps without its bound, a hung ps would hang the caller.
func TestProcessesWideFailsPastBound(t *testing.T) {
	stub(t, "ps", "exec sleep "+sleepSecs)
	timed(t, "ProcessesWide", func() {
		if _, err := (Runner{}).ProcessesWide("command=", cutBound); err == nil {
			t.Error("ProcessesWide() on a ps past its bound gave no error")
		}
	})
}

// heldFile makes an empty regular file to ask about.
func heldFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "task.output")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// If FileHeld missed a holder on this machine's route (/proc on Linux, lsof elsewhere), a task still
// writing its output would read as ended; if it saw a holder that had exited, no task would ever end.
func TestFileHeldByChild(t *testing.T) {
	path := heldFile(t)
	child := exec.Command("sh", "-c", "exec sleep "+sleepSecs+` 3<"$0"`, path)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	held, err := false, error(nil)
	for start := time.Now(); time.Since(start) < startBound; time.Sleep(pollEvery) {
		if held, err = (Runner{}).FileHeld(path, runBound); held || err != nil {
			break
		}
	}
	if !held || err != nil {
		t.Fatalf("FileHeld() on a file a child holds open = %v, %v; want true, nil", held, err)
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	if held, err := (Runner{}).FileHeld(path, runBound); held || err != nil {
		t.Errorf("FileHeld() once the child exited = %v, %v; want false, nil", held, err)
	}
}

// If FileHeld answered for a path that is no regular file, a task whose output file is gone, or a
// folder by its name, would read as ended.
func TestFileHeldUnknownForNoFile(t *testing.T) {
	stub(t, "lsof", `exit 1`)
	for what, path := range map[string]string{"a missing file": filepath.Join(t.TempDir(), "gone"), "a folder": t.TempDir()} {
		if held, err := fileHeldUnder(context.Background(), noProc(t), path, runBound); held || err == nil {
			t.Errorf("fileHeldUnder() on %s = %v, %v; want false and an error", what, held, err)
		}
	}
}

// noProc is a /proc folder with no self/fd in it, so fileHeldUnder asks lsof on Linux too.
func noProc(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "no-proc")
}

// If FileHeld read lsof's exit 1 alone as not held, an lsof that failed would end a running task;
// if it read exit 0 as anything but held, a task with a holder would end.
func TestFileHeldLsofExitRule(t *testing.T) {
	cases := []struct {
		name, script string
		held, known  bool
	}{
		{"exit 0 lists a holder", `echo "args: $*" >&2; echo 4242`, true, true},
		{"exit 1 and silent", `exit 1`, false, true},
		{"exit 1 with an error", `echo "lsof: status error" >&2; exit 1`, false, false},
		{"exit 1 with a pid", `echo 4242; exit 1`, false, false},
		{"exit 2", `exit 2`, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stub(t, "lsof", c.script)
			held, err := fileHeldUnder(context.Background(), noProc(t), heldFile(t), runBound)
			if held != c.held || (err == nil) != c.known {
				t.Errorf("fileHeldUnder() = %v, %v; want held %v, known %v", held, err, c.held, c.known)
			}
		})
	}
}

// fdLink makes proc/<pid>/fd/<fd> a link to target, as Linux lists an open file.
func fdLink(t *testing.T, proc, pid, fd, target string) {
	t.Helper()
	dir := filepath.Join(proc, pid, "fd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, fd)); err != nil {
		t.Fatal(err)
	}
}

// If the /proc route missed a pid's link to the file, took a link from a folder that is no pid,
// compared a relative path with the absolute links, scanned on past its bound, or ran lsof where
// /proc/self/fd is a folder, Linux would answer wrongly. The fake tree runs this
// route on every machine.
func TestFileHeldProcLinks(t *testing.T) {
	path := heldFile(t)
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	stub(t, "lsof", `echo "lsof ran" >&2; exit 2`)
	proc := filepath.Join(t.TempDir(), "proc")
	if err := os.MkdirAll(filepath.Join(proc, "self", "fd"), 0o755); err != nil {
		t.Fatal(err)
	}
	fdLink(t, proc, "net", "3", real)
	fdLink(t, proc, "77", "4", real+".other")
	if held, err := fileHeldUnder(context.Background(), proc, path, runBound); held || err != nil {
		t.Errorf("fileHeldUnder() with no pid linking the file = %v, %v; want false, nil", held, err)
	}
	fdLink(t, proc, "88", "5", real)
	if held, err := fileHeldUnder(context.Background(), proc, path, runBound); !held || err != nil {
		t.Errorf("fileHeldUnder() with pid 88 linking the file = %v, %v; want true, nil", held, err)
	}
	if held, err := fileHeldUnder(context.Background(), proc, path, 0); held || err == nil {
		t.Errorf("fileHeldUnder() on a spent bound = %v, %v; want false and an error", held, err)
	}
	t.Chdir(filepath.Dir(path))
	if held, err := fileHeldUnder(context.Background(), proc, filepath.Base(path), runBound); !held || err != nil {
		t.Errorf("fileHeldUnder() on the file's relative path = %v, %v; want true, nil", held, err)
	}
}

// If FileHeld passed lsof other arguments, lsof would list the holders of something else.
func TestFileHeldLsofArgs(t *testing.T) {
	path := heldFile(t)
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "args")
	stub(t, "lsof", `printf '%s\n' "$*" > "`+log+`"; exit 1`)
	if held, err := fileHeldUnder(context.Background(), noProc(t), path, runBound); held || err != nil {
		t.Fatalf("fileHeldUnder() = %v, %v; want false, nil", held, err)
	}
	got, _ := os.ReadFile(log)
	if want := "-t -w -- " + real + "\n"; string(got) != want {
		t.Errorf("lsof ran with %q, want %q", got, want)
	}
}

// If FileHeld ran lsof without its bound, a hung lsof would hang the caller.
func TestFileHeldLsofPastBound(t *testing.T) {
	stub(t, "lsof", "exec sleep "+sleepSecs)
	timed(t, "FileHeld", func() {
		if held, err := fileHeldUnder(context.Background(), noProc(t), heldFile(t), cutBound); held || err == nil {
			t.Errorf("fileHeldUnder() past its bound = %v, %v; want false and an error", held, err)
		}
	})
}

// If ReadPane changed herdr's arguments or dropped its stdout, the caller would read no screen.
func TestReadPaneGivesText(t *testing.T) {
	stub(t, "herdr", `echo "args: $*"; echo "screen"`)
	text, cut, err := Runner{}.ReadPane("w1-2", runBound)
	if want := "args: agent read w1-2 --source recent-unwrapped\nscreen\n"; text != want || cut || err != nil {
		t.Errorf("ReadPane() = %q, %v, %v; want %q, false, nil", text, cut, err, want)
	}
}

// If ReadPane dropped the text of a failed read, or called it cut, a caller could not tell a failed
// read from a slow one; status's pane read keeps what herdr printed.
func TestReadPaneFailedExit(t *testing.T) {
	stub(t, "herdr", `echo "half"; exit 3`)
	text, cut, err := Runner{}.ReadPane("w1-2", runBound)
	if text != "half\n" || cut || err == nil {
		t.Errorf("ReadPane() on a herdr that exits 3 = %q, %v, %v; want \"half\\n\", false and an error", text, cut, err)
	}
}

// If ReadPane ran herdr without its bound, or did not say the bound cut it, a hung herdr would hang
// the caller or read as an empty screen.
func TestReadPaneCutAtBound(t *testing.T) {
	stub(t, "herdr", "echo early; exec sleep "+sleepSecs)
	timed(t, "ReadPane", func() {
		text, cut, err := Runner{}.ReadPane("w1-2", cutBound)
		if text != "" || !cut || err == nil {
			t.Errorf("ReadPane() past its bound = %q, %v, %v; want \"\", true and an error", text, cut, err)
		}
	})
}

// If ReadPane waited on herdr's output past the bound, a child herdr left holding its stdout would
// hold the caller past its deadline, and a read that ran late would not say it was cut.
func TestReadPaneCutWhileChildHoldsOutput(t *testing.T) {
	stub(t, "herdr", `(sleep `+holdSecs+`; echo late) & echo screen`)
	text, cut, err := Runner{}.ReadPane("w1-2", holdBound)
	if text != "" || !cut || err == nil {
		t.Errorf("ReadPane() with a child holding herdr's stdout = %q, %v, %v; want \"\", true and an error", text, cut, err)
	}
}

// If ReadPane stopped reading a fixed grace after herdr exited, as exec's WaitDelay does, a child
// herdr left writing would lose its output, though it ends well within the bound.
func TestReadPaneWaitsForChildWithinBound(t *testing.T) {
	stub(t, "herdr", `(sleep 1.5; echo late) & echo screen`)
	text, cut, err := Runner{}.ReadPane("w1-2", runBound)
	if text != "screen\nlate\n" || cut || err != nil {
		t.Errorf("ReadPane() with a child writing within the bound = %q, %v, %v; want \"screen\\nlate\\n\", false, nil", text, cut, err)
	}
}

// If ReadPane started herdr on a bound already spent, a read due past the deadline would still run.
func TestReadPaneSpentBoundStartsNothing(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	stub(t, "herdr", `touch "`+ran+`"`)
	if text, cut, err := (Runner{}).ReadPane("w1-2", 0); text != "" || !cut || err == nil {
		t.Errorf("ReadPane() on a spent bound = %q, %v, %v; want \"\", true and an error", text, cut, err)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("ReadPane() on a spent bound started herdr")
	}
}

// server listens on a unix socket in a short temp folder (macOS caps a socket path near 104 bytes)
// and runs serve on the first connection.
func server(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "hs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { _ = ln.Close(); <-done })
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		serve(conn)
	}()
	return path
}

// dial opens a stream to path, closed when the test ends.
func dial(t *testing.T, path string) *stream {
	t.Helper()
	got, err := Runner{}.Events(path, time.Now().Add(runBound))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = got.Close() })
	return got.(*stream)
}

// If Send dropped the newline, or ReadLine split or joined lines wrongly, herdr would never see a
// request end and its replies would run together.
func TestEventsSendsAndReadsLines(t *testing.T) {
	got := make(chan string, 1)
	path := server(t, func(c net.Conn) {
		_ = c.SetReadDeadline(time.Now().Add(killBound))
		line, _ := bufio.NewReader(c).ReadString('\n')
		got <- line
		_, _ = c.Write([]byte("one\ntw"))
		time.Sleep(pollEvery)
		_, _ = c.Write([]byte("o\n\nthree\n"))
		time.Sleep(cutBound)
	})
	s := dial(t, path)
	if err := s.Send([]byte(`{"id":"swarm-get"}`), time.Now().Add(runBound)); err != nil {
		t.Fatal(err)
	}
	if line := <-got; line != "{\"id\":\"swarm-get\"}\n" {
		t.Errorf("the server read %q, want the line and a newline", line)
	}
	for _, want := range []string{"one", "two", "", "three"} {
		line, err := s.ReadLine(time.Now().Add(runBound))
		if err != nil || string(line) != want {
			t.Errorf("ReadLine() = %q, %v; want %q, nil", line, err, want)
		}
	}
}

// If Send let a newline through, one request would reach herdr as two.
func TestEventsSendRefusesNewline(t *testing.T) {
	s := dial(t, server(t, func(net.Conn) {}))
	if err := s.Send([]byte("a\nb"), time.Now().Add(runBound)); !errors.Is(err, errNewlineInLine) {
		t.Errorf("Send() of a line with a newline = %v, want %v", err, errNewlineInLine)
	}
}

// If ReadLine set no deadline, or dropped a part line at it, a quiet herdr would hang the wait, or
// the next line would lose its start.
func TestEventsReadLineTimesOutAtDeadline(t *testing.T) {
	more := make(chan struct{})
	path := server(t, func(c net.Conn) {
		_, _ = c.Write([]byte("par"))
		select {
		case <-more:
		case <-time.After(killBound): // a ReadLine with no deadline gets EOF here, not a hang
			return
		}
		_, _ = c.Write([]byte("tial\n"))
		time.Sleep(cutBound)
	})
	s := dial(t, path)
	timed(t, "ReadLine", func() {
		if line, err := s.ReadLine(time.Now().Add(cutBound)); !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("ReadLine() from a server that sends no newline = %q, %v; want os.ErrDeadlineExceeded", line, err)
		}
	})
	close(more)
	if line, err := s.ReadLine(time.Now().Add(runBound)); err != nil || string(line) != "partial" {
		t.Errorf("ReadLine() after the deadline = %q, %v; want \"partial\", nil", line, err)
	}
}

// If Send set no deadline, a herdr that stops reading would hang the wait once the socket's buffer
// filled.
func TestEventsSendTimesOutAtDeadline(t *testing.T) {
	stop := make(chan struct{})
	s := dial(t, server(t, func(net.Conn) {
		select {
		case <-stop:
		case <-time.After(killBound): // a Send with no deadline gets a broken pipe here, not a hang
		}
	}))
	defer close(stop)
	big := []byte(strings.Repeat("x", 16<<20))
	timed(t, "Send", func() {
		if err := s.Send(big, time.Now().Add(cutBound)); !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("Send() to a server that reads nothing = %v, want os.ErrDeadlineExceeded", err)
		}
	})
}

// If ReadLine took a closed connection as an empty line, a wait would spin on a dead stream.
func TestEventsReadLineEOF(t *testing.T) {
	s := dial(t, server(t, func(c net.Conn) { _, _ = c.Write([]byte("cut")) }))
	if line, err := s.ReadLine(time.Now().Add(runBound)); !errors.Is(err, io.EOF) {
		t.Errorf("ReadLine() once herdr closed = %q, %v; want io.EOF", line, err)
	}
}

// If Events gave a stream for a socket that is not there, the wait would read from nothing.
func TestEventsNoSocket(t *testing.T) {
	if _, err := (Runner{}).Events(filepath.Join(t.TempDir(), "none"), time.Now().Add(runBound)); err == nil {
		t.Error("Events() on a missing socket gave no error")
	}
}
