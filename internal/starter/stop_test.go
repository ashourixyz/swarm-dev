package starter

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// stopHang is a gh or go that writes its pid to cut.<pid> and half a file to its -o, then hangs.
const stopHang = `#!/bin/sh
[ "$1" != --version ] || { echo "gh version $STUB_GH_VERSION"; exit 0; }
[ -z "$STUB_HANG" ] || [ "$1" = "$STUB_HANG" ] || exec "$0-release" "$@"
for a; do [ "$was" != -o ] || echo half > "$a"; was=$a; done
echo $$ > "$STUB_DIR/cut.$$"
` + stubSleep

// stopSlowKill, as BASH_ENV, makes each kill of the starter's give the shells above the process it ended
// time to go on before the next kill.
const stopSlowKill = "kill() { builtin kill \"$@\" || return; sleep 0.3; }\n"

// If a TERM to swarm.sh alone, in a build from source or in update's fetch, left go or gh running, started
// another, or left the call waiting or a file in the copy, a row goes red. TestFetchStopped holds a download
// that status starts.
func TestStopEndsBuildAndUpdate(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ call, program, hang string }{
		{"status", "go", ""}, {"update", "go", ""}, {"update", "gh", ""}, {"update", "gh", "attestation"},
	} {
		for _, kill := range []string{"", stopSlowKill} {
			name := row.call + " in " + strings.TrimSpace(row.program+" "+row.hang)
			if kill != "" {
				name += ", slow kills"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				c, cmd := stopStart(t, row.call, row.program, row.hang)
				copyWrite(t, c.env["BASH_ENV"], kill)
				copyMust(t, cmd.Start())
				fetchHeld(c, "cut", 1)
				copyMust(t, cmd.Process.Signal(syscall.SIGTERM))
				stopEnded(c, cmd)
			})
		}
	}
}

// If a second TERM, sent while the first one's cleanup runs, cut that short and left the download, this goes red.
func TestStopTwiceCleansUp(t *testing.T) {
	t.Parallel()
	c, cmd := stopStart(t, "update", "gh", "attestation")
	copyWrite(t, c.env["BASH_ENV"], stopSlowRm)
	copyMust(t, cmd.Start())
	for _, what := range []string{"cut", "rm"} {
		fetchHeld(c, what, 1)
		copyMust(t, cmd.Process.Signal(syscall.SIGTERM))
	}
	stopEnded(c, cmd)
}

// stopSlowRm, as BASH_ENV, makes the starter wait a second before it removes anything, once a program has hung.
const stopSlowRm = `rm() {
  local f
  for f in "$STUB_DIR"/cut.*; do [ ! -e "$f" ] || { echo $$ > "$STUB_DIR/rm.$$"; sleep 1; }; done
  command rm "$@"
}
`

// stopStart gives a call, not started, that hangs in program: at its first start, or at the first whose first
// argument is hang.
func stopStart(t *testing.T, call, program, hang string) (*installedCopy, *exec.Cmd) {
	t.Helper()
	c := newCopy(t, copyMarket)
	if c.env["STUB_HANG"] = hang; hang == "" {
		c.env["STUB_DOWNLOAD_ERROR"] = "no such host"
	}
	c.constant("BINARY_ATTEST_SECONDS", "20") // a red row ends sooner
	c.env["BASH_ENV"] = filepath.Join(c.state, "bash_env")
	copyWrite(t, c.env["BASH_ENV"], "")
	stub := filepath.Join(c.stubs, program)
	copyMust(t, os.Rename(stub, stub+"-release"))
	stubWrite(t, stub, stopHang)
	ctx, cancel := context.WithTimeout(t.Context(), copyTimeout)
	t.Cleanup(cancel)
	return c, c.command(ctx, "bash", filepath.Join(c.root, "bin/swarm.sh"), call)
}

// stopEnded fails unless the signalled call ended with the TERM, started what hung once, and left neither it
// nor a file.
func stopEnded(c *installedCopy, cmd *exec.Cmd) {
	c.t.Helper()
	if err := cmd.Wait(); err == nil || err.Error() != "signal: terminated" {
		c.t.Errorf("the stopped call ended with %v, want the TERM", err)
	}
	cut, err := filepath.Glob(filepath.Join(c.state, "cut.*"))
	copyMust(c.t, err)
	if len(cut) != 1 {
		c.t.Errorf("the stopped call started what hung %d times, want once", len(cut))
	}
	for _, file := range cut {
		fetchGone(c.t, strings.TrimSpace(copyRead(c.t, file)))
	}
	if left := c.added(); left != "" {
		c.t.Errorf("the stopped call left %s", left)
	}
}
