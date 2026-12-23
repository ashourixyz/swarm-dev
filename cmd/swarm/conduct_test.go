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
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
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
			c := &call{args: tc.args, stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, frame: readFrame(handoff("", "")), store: st}
			exited := false
			code := conductRun(c, tc.environ, func(int) { exited = true })
			if code != 1 || stdout.Len() != 0 || stderr.String() != tc.want || len(st.paths) != 0 || exited {
				t.Errorf("code %d, stdout %q, stderr %q, writes %v; want 1, nothing, %q and no write", code, stdout.String(), stderr.String(), st.paths, tc.want)
			}
		})
	}
}
