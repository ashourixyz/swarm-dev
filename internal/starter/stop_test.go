package starter

import (
	"context"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// stopHang is a gh or go that writes its pid to cut.<pid>, then hangs.
const stopHang = `#!/bin/sh
[ "$1" != --version ] || { echo "gh version $STUB_GH_VERSION"; exit 0; }
echo $$ > "$STUB_DIR/cut.$$"
` + stubSleep

// If a TERM to swarm.sh alone, in a build from source or in update's fetch, left go or gh running, the
// call waiting, or a file in the copy, a row goes red. TestFetchStopped holds a download that status starts.
func TestStopEndsBuildAndUpdate(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ call, program string }{{"status", "go"}, {"update", "go"}, {"update", "gh"}} {
		t.Run(row.call+" in "+row.program, func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, copyMarket)
			c.env["STUB_DOWNLOAD_ERROR"] = "no such host"
			stubWrite(t, filepath.Join(c.stubs, row.program), stopHang)
			ctx, cancel := context.WithTimeout(t.Context(), copyTimeout)
			defer cancel()
			cmd := c.command(ctx, "bash", filepath.Join(c.root, "bin/swarm.sh"), row.call)
			copyMust(t, cmd.Start())
			pid := strings.TrimSpace(copyRead(t, fetchHeld(c, "cut", 1)[0]))
			copyMust(t, cmd.Process.Signal(syscall.SIGTERM))
			if err := cmd.Wait(); err == nil || err.Error() != "signal: terminated" {
				t.Errorf("the stopped call ended with %v, want the TERM", err)
			}
			fetchGone(t, pid)
			if left := c.added(); left != "" {
				t.Errorf("the stopped call left %s", left)
			}
		})
	}
}
