package main

// What status leaves behind when a read was cut at its deadline and its reader has gone or a TERM ends it, and
// what it says of a pane list that fails at once. status_test.go and status_cmd_test.go hold the cut itself.

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// movedStatusDeadlineClaude sleeps past the report's deadline in place of listing its sessions.
const movedStatusDeadlineClaude = `#!/bin/sh
[ "$1" != agents ] || exec sleep 120
exit 1
`

// movedStatusDeadlinePs is the real ps, but once a read was cut (a skip file is in TMPDIR) the upgrade
// line's read writes its pid to PS_PID and sleeps.
const movedStatusDeadlinePs = `#!/bin/sh
for f in "$TMPDIR"/swarm-report.*; do
  if [ -e "$f" ] && [ "$*" = "-A -ww -o pid=,command=" ]; then
    echo $$ > "$PS_PID.tmp" && mv "$PS_PID.tmp" "$PS_PID"
    exec sleep 60
  fi
done
exec /bin/ps "$@"
`

// movedStatusDeadlineTries are the deadlines the TERM case gives status, in seconds. On a busy machine one of
// herdr's lists can be cut before claude's: that run draws no rows and reads no ps, so the next gets longer.
var movedStatusDeadlineTries = []int{movedReportsStatusDeadline, 20, 60}

// movedStatusDeadlineCmd is swarm.sh status, not started, on a new project with one agent and no story, its
// deadline seconds. It gives the run's temp folder and the file its ps notes its pid in too.
func movedStatusDeadlineCmd(t *testing.T, seconds int) (cmd *exec.Cmd, tmp, psPid string) {
	t.Helper()
	root := movedReportsRoot(t)
	p, tmp, psPid := root+"/proj", root+"/tmp", root+"/ps.pid"
	for _, dir := range []string{root + "/bin", tmp, p + "/docs/stories", p + "/docs/epics"} {
		tellMust(t, os.MkdirAll(dir, 0o755))
	}
	for name, body := range map[string]string{"herdr": movedReportsStatusHerdr, "gh": movedReportsStatusGh,
		"claude": movedStatusDeadlineClaude, "ps": movedStatusDeadlinePs} {
		writeExecutable(t, root+"/bin/"+name, body)
	}
	tellWrite(t, p+"/.claude/swarm/config", "")
	tellWrite(t, p+"/.swarm/state/child", "w:1 child\n")
	movedReportsGit(t, p, "init", "-q")
	cmd = exec.Command("bash", tellRepo(t)+"/bin/swarm.sh", "status")
	cmd.Dir = p
	cmd.Env = movedReportsEnv(t, root, "SWARMDEV_BIN="+os.Args[0], "TMPDIR="+tmp, "PS_PID="+psPid, "STATUS_LOG="+root+"/log",
		"HERDR_ENV=1", "HERDR_PANE_ID=w:me", nextEnvSeconds+"="+strconv.Itoa(seconds))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, tmp, psPid
}

// movedStatusDeadlineEnded wants cmd, whose Wait gave err, to have exited code with no skip file in tmp.
func movedStatusDeadlineEnded(t *testing.T, cmd *exec.Cmd, err error, tmp string, code int) {
	t.Helper()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	if got := cmd.ProcessState.ExitCode(); got != code {
		t.Errorf("status ended with %d (%v); want %d", got, cmd.ProcessState, code)
	}
	if left, _ := filepath.Glob(tmp + "/swarm-report.*"); len(left) != 0 {
		t.Errorf("status left %q behind; want its skip file gone", left)
	}
}

// If status died of the SIGPIPE its first line gets when its reader has gone, the skip file of the read it
// had cut would stay in TMPDIR: this goes red.
func TestMovedStatusDeadlineReaderGone(t *testing.T) {
	t.Parallel()
	cmd, tmp, _ := movedStatusDeadlineCmd(t, movedReportsStatusDeadline)
	r, w, err := os.Pipe()
	tellMust(t, err)
	tellMust(t, r.Close())
	cmd.Stdout = w
	tellMust(t, errors.Join(cmd.Start(), w.Close()))
	movedStatusDeadlineEnded(t, cmd, cmd.Wait(), tmp, 0)
}

// If a TERM to swarm.sh did not reach status, or its catch left the skip file of a read already cut or the
// read in flight, this goes red: the TERM lands while the upgrade line's ps runs.
func TestMovedStatusDeadlineTerm(t *testing.T) {
	t.Parallel()
	for _, seconds := range movedStatusDeadlineTries {
		if movedStatusDeadlineTerm(t, seconds) {
			return
		}
	}
	t.Errorf("status never read ps for its upgrade line after a cut read, at deadlines of %v s", movedStatusDeadlineTries)
}

// movedStatusDeadlineTerm is the TERM case at one deadline. It is false when status ended before it ran ps.
func movedStatusDeadlineTerm(t *testing.T, seconds int) bool {
	t.Helper()
	cmd, tmp, psPid := movedStatusDeadlineCmd(t, seconds)
	tellWrite(t, cmd.Dir+"/.swarm/upgrade.pid", "1 - "+tmp+"/upgrade.log\n") // so the upgrade line reads ps
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	tellMust(t, cmd.Start())
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	for {
		if _, err := os.Stat(psPid); err == nil {
			break
		}
		select {
		case err := <-ended:
			t.Logf("status ended before it read ps, at a deadline of %d s (%v):\n%s", seconds, err, out.String())
			return false
		case <-time.After(20 * time.Millisecond):
		}
	}
	pid := statusCmdPid(t, psPid)
	tellMust(t, cmd.Process.Signal(syscall.SIGTERM))
	movedStatusDeadlineEnded(t, cmd, <-ended, tmp, signalsExitBase+int(syscall.SIGTERM))
	if !statusCmdGone(pid) {
		t.Errorf("the upgrade line's ps (pid %d) outlived status, which printed:\n%s", pid, out.String())
	}
	return true
}

// If a pane list that herdr fails at once were named as cut, status would blame its deadline for herdr's
// failure; if its output were used, the rows would be drawn from a list herdr did not stand by: red here.
func TestMovedStatusDeadlinePaneListFails(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	const list = `echo '{"result":{"panes":[]}}'`
	closeTestWrite(t, fx.root+"/bin/herdr", strings.Replace(statusTestHerdr, list, list+"; exit 3", 1))
	out, _ := statusRowsEntry(t, fx)
	if want := "Agents: herdr gave no pane list, so their states are not available\n"; !strings.Contains(out, want) || strings.Contains(out, "skipped (") {
		t.Errorf("status printed\n%s\nwant %q and nothing named as skipped", out, want)
	}
}
