package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// conductFixture is the child TestConductCatchClosesTheTab runs: this test binary, run as the command
// through TestMain.
const conductFixture = "conduct-fixture"

func init() {
	register(conductFixture, entry{fixture: true, run: conductFixtureRun})
}

// conductFixtureRun arms conductCatch over a tab whose close prints "closed <id>", and an exit that
// prints "exit <code>" and ends the child with it. With the argument placed, the tab is L:t first, as
// epic_workspace's line sets it; with writing, it is too, and the child holds a board-state lock through
// lockWith, whose release prints "released", until a line on stdin, then prints "written" and lets it
// go. It prints "armed" with the name of each stop signal it started with ignored after it, then waits
// for stdin's end, or childWait, and exits 1: no signal came.
func conductFixtureRun(c *call) int {
	say := func(line string) { _, _ = fmt.Fprintln(c.stdout, line) }
	armed := "armed"
	for _, st := range stops {
		if signal.Ignored(st.sig) {
			armed += " " + st.name
		}
	}
	tab := &conductTab{shut: func(id string) { say("closed " + id) }}
	mode := strings.Join(c.args, " ")
	if mode == "placed" || mode == "writing" {
		tab.set("L:t")
	}
	defer conductCatch(tab, func(code int) { say(fmt.Sprintf("exit %d", code)); os.Exit(code) })()
	in := bufio.NewReader(c.stdin)
	if mode == "writing" {
		lock := tab.lockWith(func(string, time.Duration) (func() error, error) {
			return func() error { say("released"); return nil }, nil
		})
		release, _ := lock("e", 0)
		say(armed)
		_, _ = in.ReadString('\n')
		say("written")
		_ = release()
	} else {
		say(armed)
	}
	read := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, in); close(read) }()
	select {
	case <-read:
	case <-time.After(childWait):
	}
	return 1
}

// A TERM or HUP mid-start closes the placeholder tab once epic_workspace has made it, and ends the run
// with 128+N, as bash's EXIT trap closed it and bash died of the signal; before the tab is made it
// closes nothing. A TERM during a board-state write waits for the write and the lock's release, as
// _state-set's ignore did, then closes the tab and exits. A signal this test started with ignored (a CI runner starts it with HUP ignored), and
// so the child too, stays ignored: the child closes nothing and lives on until its stdin ends. If the
// catch skips the close, exits with another code, lets the signal end the run at Go's default, or
// catches a signal that was ignored, a case goes red.
func TestConductCatchClosesTheTab(t *testing.T) {
	cases := []struct {
		name, mode string
		sig        syscall.Signal
		want       []string
		code       int
	}{
		{"TERM once the tab is made", "placed", syscall.SIGTERM, []string{"closed L:t", "exit 143"}, 143},
		{"HUP once the tab is made", "placed", syscall.SIGHUP, []string{"closed L:t", "exit 129"}, 129},
		{"TERM before the tab", "bare", syscall.SIGTERM, []string{"exit 143"}, 143},
		{"TERM during a board-state write", "writing", syscall.SIGTERM, []string{"written", "released", "closed L:t", "exit 143"}, 143},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(os.Args[0], conductFixture, tc.mode)
			cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") }), runMainEnv+"=1")
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = stdin.Close() }()
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = cmd.Process.Kill() }()
			sc := bufio.NewScanner(out)
			sc.Scan()
			armed := strings.Fields(sc.Text())
			if len(armed) == 0 || armed[0] != "armed" {
				t.Fatalf("the child did not arm: %q", sc.Text())
			}
			if err := cmd.Process.Signal(tc.sig); err != nil {
				t.Fatal(err)
			}
			want, code := tc.want, tc.code
			if tc.mode == "writing" {
				time.Sleep(settle) // a catch that does not wait for the write ends the child in this time
				_, _ = io.WriteString(stdin, "done\n")
			}
			if slices.Contains(armed[1:], stopName(tc.sig)) { // the child started with it ignored
				want, code = nil, 1
				time.Sleep(settle) // a signal caught in error has this long to show
				_ = stdin.Close()
			}
			var got []string
			for sc.Scan() {
				got = append(got, sc.Text())
			}
			var exit *exec.ExitError
			if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != code || !slices.Equal(got, want) {
				t.Errorf("after %s: printed %q and ended %v; want %q and exit %d", tc.sig, got, err, want, code)
			}
		})
	}
}

// The placeholder closes once, whichever of Start's own close and the signal's comes first, and not at
// all before epic_workspace gave one. If either close shuts it again, or one shuts a tab never made,
// this goes red.
func TestConductTabClosesOnce(t *testing.T) {
	var shut []string
	tab := &conductTab{shut: func(id string) { shut = append(shut, id) }}
	tab.close()
	tab.set("L:t")
	tab.close()
	tab.close()
	if !slices.Equal(shut, []string{"L:t"}) {
		t.Errorf("closes: %q, want only L:t", shut)
	}
}

// conduct dies with require_herdr's line outside a herdr pane, and with its own with no epic, or an
// empty one, as bash's ${1:?epic} died, each before it reads anything. If either check goes, or the
// order flips, a case goes red.
func TestConductRunRefusals(t *testing.T) {
	cases := []struct {
		name    string
		environ []string
		args    []string
		want    string
	}{
		{"outside herdr", nil, []string{"e"}, "swarm: " + conductNoHerdr + "\n"},
		{"outside herdr with no epic", nil, nil, "swarm: " + conductNoHerdr + "\n"},
		{"no epic", []string{"HERDR_ENV=1"}, nil, "swarm: " + conductNoEpic + "\n"},
		{"an empty epic", []string{"HERDR_ENV=1"}, []string{""}, "swarm: " + conductNoEpic + "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			st := &recordingStore{}
			c := &call{args: tc.args, stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, frame: readFrame(handoff()), store: st}
			exited := false
			code := conductRun(c, tc.environ, func(int) { exited = true })
			if code != 1 || stdout.Len() != 0 || stderr.String() != tc.want || len(st.paths) != 0 || exited {
				t.Errorf("code %d, stdout %q, stderr %q, writes %v; want 1, nothing, %q and no write", code, stdout.String(), stderr.String(), st.paths, tc.want)
			}
		})
	}
}

// If conduct writes its brief from any settings but the frame's, this goes red: with stack_on_clash on,
// the brief says to start a story stacked on one it only clashes with.
func TestConductBriefReadsTheSettings(t *testing.T) {
	c := &call{stderr: io.Discard, store: store.Files{}, frame: readFrame(append(handoff(), "SWARMDEV_CAP_ROUND=4", "SWARMDEV_PROJECT_BRIEF="))}
	for _, set := range []string{"off", unblockOn} {
		c.frame.settings = []setting{{key: unblockStackOnClashKey, value: set}}
		text, err := conductBrief(c, "backlog")
		if got := strings.Contains(text, "With stack_on_clash on"); err != nil || got != (set == unblockOn) {
			t.Errorf("stack_on_clash %s: the brief names it: %v, %v", set, got, err)
		}
	}
}

// A conduct whose conductor another process is starting (its start lock names a pid that runs) exits 1
// saying so, and leaves that lock alone; a lock whose pid is gone does not stop it. If conductRun handed
// Start no lock, or another path's, this goes red.
func TestConductRefusedWhileAnotherStarts(t *testing.T) {
	root := t.TempDir()
	lock := filepath.Join(root, ".swarm", "locks", "conduct-e")
	for _, dir := range []string{lock, filepath.Join(root, "docs", "epics")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(root, "docs", "epics", "e.md"), "---\nstatus: active\n---\n")
	var frame []string
	for _, kv := range handoff() {
		frame = append(frame, strings.ReplaceAll(kv, "/proj", root))
	}
	// merge = agent with no allow rule in this config dir refuses the start at Start's next check.
	environ := []string{"HERDR_ENV=1", "HOME=" + root}
	run := func() (int, string) {
		var stdout, stderr bytes.Buffer
		c := &call{args: []string{"e"}, stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, frame: readFrame(frame), store: store.Files{}}
		return conductRun(c, environ, func(int) {}), stderr.String()
	}
	const held = "swarm: conduct: another swarm.sh conduct is starting conduct-e, so this one started none ("
	put(filepath.Join(lock, "pid"), fmt.Sprintf("%d\n", os.Getpid()))
	if code, said := run(); code != 1 || !strings.HasPrefix(said, held) {
		t.Errorf("with the lock held: exit %d, stderr %q; want 1 and %q", code, said, held)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Errorf("the other start's lock is gone: %v", err)
	}
	put(filepath.Join(lock, "pid"), "0\n")
	if code, said := run(); code != 1 || strings.HasPrefix(said, held) || !strings.Contains(said, "swarm.sh merge") {
		t.Errorf("with a dead holder: exit %d, stderr %q; want 1 and the merge rule's stop", code, said)
	}
	if _, err := os.Stat(lock); err == nil {
		t.Error("the start's own lock is still there once it returned")
	}
}

// A signal's exit frees the start lock, once and only when held, so the next start need not find its pid gone.
func TestConductLockFree(t *testing.T) {
	l := &conductLock{st: store.Files{}, project: t.TempDir()}
	l.free()
	if _, err := l.take("conduct-e"); err != nil {
		t.Fatal(err)
	}
	other := &conductLock{st: store.Files{}, project: l.project}
	if _, err := other.take("conduct-e"); err == nil {
		t.Error("a second take of a held lock passed")
	}
	other.free()
	dir := l.project + conductLockPrefix + "conduct-e"
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("a refused taker's free removed the holder's lock: %v", err)
	}
	l.free()
	if _, err := os.Stat(dir); err == nil {
		t.Error("the lock is still there after free")
	}
}

// A TERM once the workspace is made closes the placeholder tab its line names, exits 143 and logs the
// command as interrupted. If the entry did not hand the tab to its catch, the close is missing and this
// goes red.
func TestConductTermClosesTheTabItMade(t *testing.T) {
	root := mainFixture(t)
	stub := `#!/bin/sh
echo "$*" >> "$HOME/herdr.log"
case "$1 $2" in
  "--version "*) echo "herdr 9.9.9" ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"w:t0"},"root_pane":{"pane_id":"w:p0"}}}' ;;
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  "tab list") echo '{"result":{"tabs":[]}}' ;;
  "tab create") echo $$ > "$HOME/held.new" && mv "$HOME/held.new" "$HOME/held"; exec sleep ` + signalsReadSeconds + ` ;;
esac
`
	for path, text := range map[string]string{"boards/epics/e.md": "---\nstatus: active\n---\n", "bin/herdr": stub,
		"bin/claude": "#!/bin/sh\necho 9.9.9\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		writeExecutable(t, filepath.Join(root, path), text)
	}
	cmd := exec.Command(os.Args[0], conductEntry, "e")
	cmd.Dir = root + "/plain"
	cmd.Env = mainEnv(root, envHome+"=/plugin", envDispatched+"=1", agentHerdrEnv+"=1", "PATH="+root+"/bin:"+os.Getenv("PATH"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := watchTestPid(t, root+"/held")
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait() // it ends on the TERM, as below
	if got := cmd.ProcessState.ExitCode(); got != 143 {
		t.Errorf("exit %d (%s); want 143", got, cmd.ProcessState)
	}
	log, err := os.ReadFile(root + "/herdr.log")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(log), "\ntab close w:t0\n") {
		t.Errorf("herdr ran:\n%s\nwant the placeholder tab's close last", log)
	}
	if got, want := mainLoggedLines(t, root+"/plain"), []string{"conduct|e|interrupted"}; !slices.Equal(got, want) {
		t.Errorf("events.tsv has %q; want %q", got, want)
	}
}

// A TERM to a start whose herdr call hangs ends the call too, and the exit is the signal's. If the entry
// exits as os.Exit does, the call outlives it and this goes red.
func TestConductLeavesNoHerdrCall(t *testing.T) {
	root := mainFixture(t)
	stub := "#!/bin/sh\necho $$ > \"$HOME/held.new\" && mv \"$HOME/held.new\" \"$HOME/held\"\nexec sleep " + signalsReadSeconds + "\n"
	for path, text := range map[string]string{"boards/epics/e.md": "---\nstatus: active\n---\n", "bin/herdr": stub,
		"bin/claude": "#!/bin/sh\necho 9.9.9\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		writeExecutable(t, filepath.Join(root, path), text)
	}
	cmd := exec.Command(os.Args[0], conductEntry, "e")
	cmd.Dir = root + "/plain" // whose config leaves the merge to the user, so it needs no allow rule
	cmd.Env = mainEnv(root, envHome+"=/plugin", envDispatched+"=1", agentHerdrEnv+"=1", "PATH="+root+"/bin:"+os.Getenv("PATH"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := watchTestPid(t, root+"/held")
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait() // it ends on the TERM, as below
	if got := cmd.ProcessState.ExitCode(); got != 143 {
		t.Errorf("exit %d (%s); want 143", got, cmd.ProcessState)
	}
	frameStopGone(t, "herdr call", pid)
}
