package main

// wait --lead's desktop notification through the whole command: one for what newly waits, a question and a login the
// moment the poll finds them, and a signal that ends it with nothing left running. lead_notify_test.go holds the step.

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Four reviewed PRs held for the user, and nobody reading the run's output, give one notification that counts them,
// and a second run none. If each PR had its own, or the run kept no record, this goes red.
func TestMovedLeadNotifyOnce(t *testing.T) {
	t.Parallel()
	f := leadNotifyFix(t)
	for i, slug := range []string{"s1", "s2", "s3", "s4"} {
		waitsReadyTestStory(f, slug, 7+i)
		f.write("proj/.swarm/board-state/stories/"+slug, "protected: "+waitsReadyTestURL(7+i)+" "+movedMergeGatesHead+" 1 .github/x\n")
	}
	code, out := f.lead("60000", f.extra...)
	if code != 0 || strings.Count(out, "merge: s") != 4 {
		t.Errorf("wait --lead exited %d and printed\n%s\nwant 0 and a merge: line for each PR", code, out)
	}
	const want = "proj: 4 new: 4 merge. See swarm.sh waits\n"
	if got := f.read("posts"); got != want {
		t.Errorf("the desktop was given %q, want %q", got, want)
	}
	f.write("proj/.swarm/lead/seen", "") // the lines are new again to the lead, so the run ends at its first poll
	if code, out := f.lead("60000", f.extra...); code != 0 {
		t.Errorf("the second wait --lead exited %d and printed\n%s\nwant 0", code, out)
	}
	if got := f.read("posts"); got != want {
		t.Errorf("after a second run the desktop was given %q, want %q alone", got, want)
	}
}

// A question and an expired login are in the notification of the poll that finds them, with the pane, while waits
// lists no question before question_minutes. If the step kept question_minutes, this goes red.
func TestMovedLeadNotifyStops(t *testing.T) {
	for _, c := range []struct{ screen, want string }{
		{"prompt.txt", "proj: question b1 w:p1\n"},
		{"login.txt", "proj: login b1 w:p1\n"},
	} {
		t.Run(c.screen, func(t *testing.T) {
			m := movedLeadQueueLocal(t, "notify_minutes=30", "quiet_hours=")
			desk := m.root + "/desk"
			if err := os.Mkdir(desk, 0o755); err != nil {
				t.Fatal(err)
			}
			bin, err := movedLeadQueueBin()
			if err != nil {
				t.Fatal(err)
			}
			m.env = append(m.env, append(leadNotifyStubs(t, desk), "PATH="+desk+":"+bin+":/usr/bin:/bin", "SSH_TTY=", "SSH_CONNECTION=", "SSH_CLIENT=")...)
			m.stopped("blocked", c.screen)
			m.polls(2) // the first ends the run, with its line
			if !strings.Contains(m.out, "prompt: b1 (") {
				t.Errorf("the poll said\n%s\nwant b1's prompt: line", m.out)
			}
			if got := leadWaitTestLog(m.root, "posts"); got != c.want {
				t.Errorf("the desktop was given %q, want %q", got, c.want)
			}
			if c.screen != "prompt.txt" {
				return
			}
			call, out, _ := m.call(t, m.env)
			if code := waitsCmd(call); code != 0 || strings.Contains(out.String(), "b1") {
				t.Errorf("waits exited %d and printed\n%s\nwant 0 and no b1 before question_minutes", code, out)
			}
		})
	}
}

// A TERM while the step reads, or while the desktop hangs, ends the run at once, and ends what the step started. If the
// run let the step end first, or left its program behind, this goes red.
func TestMovedLeadNotifySignal(t *testing.T) {
	t.Parallel()
	for name, hang := range map[string]func(f *movedMergeGatesFix){
		"in a read": func(f *movedMergeGatesFix) { // the PR's lookup by its branch, which no other step of the poll makes
			const answer = `exec cat "$root/branch.${repo/\//_}"`
			gh := f.read("bin/gh")
			if !strings.Contains(gh, answer) {
				f.t.Fatalf("the stub gh has no %s", answer)
			}
			writeExecutable(f.t, f.bin+"/gh", strings.Replace(gh, answer, `echo $$ > "$root/posts.pid"; exec /bin/sleep 60`, 1))
		},
		"in the post": func(f *movedMergeGatesFix) { f.write("posts.hang", "") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := leadNotifyFix(t)
			leadNotifyBoardPR(f)
			f.write("branch.o_r", `{"url":"`+waitsReadyTestURL(7)+`","headRefName":"board/x"}`)
			f.write("proj/.swarm/lead/seen", "")
			hang(f)
			cmd := exec.Command(os.Args[0], "wait", "--lead", "120000")
			cmd.Dir, cmd.WaitDelay = f.proj, childWait
			cmd.Env = append(f.environ(), "HERDR_PANE_ID=w:me", leadEnvDrive+"=off", leadEnvPoll+"=1", "SWARM_SLEEP_SCALE=1")
			var out bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			pid := watchTestPid(t, f.root+"/posts.pid")
			began := time.Now()
			if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Wait()
			if took := time.Since(began); took > 4*time.Second { // under the desktop's own 5 s
				t.Errorf("the run ended %v after the TERM, want at once", took)
			}
			if !movedMergeGatesGone(pid, time.Second) {
				t.Errorf("process %d still runs after the run ended", pid)
			}
			if rows := f.read("proj/.swarm/notified.tsv"); strings.Contains(rows, "sent\t") {
				t.Errorf("notified.tsv holds\n%s\nwant nothing sent", rows)
			}
			if want := "wait-failed: exit 143, exit: swarm.sh wait --lead\n"; cmd.ProcessState.ExitCode() != 143 || out.String() != want {
				t.Errorf("the run exited %d and printed\n%s\nwant 143 and\n%s", cmd.ProcessState.ExitCode(), out.String(), want)
			}
		})
	}
}
