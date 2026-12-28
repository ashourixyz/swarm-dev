package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/restart"
)

// restartSessionNone is _restart-session's exit code for a resume command that is missing or in
// neither form restart.Session reads.
const restartSessionNone = 1

func init() {
	// bash's restart_session (bin/lib/lifecycle.sh) runs it. restart (restart.go) and tell read
	// internal/restart's Session in process.
	register("_restart-session", entry{needsFrame: true, run: restartSessionCmd})
}

// restartSessionCmd is the _restart-session entry, which bash's restart_session runs as `binary_run
// _restart-session <session>`. It prints the --resume id of session's resume command in the frame's
// RESUME_DIR (restart.Session) and exits 0, or prints nothing and exits restartSessionNone when that
// file is missing or in neither form Session reads. It writes nothing. With any other number of
// arguments, or no RESUME_DIR in the frame, it exits exitUsage with one line.
func restartSessionCmd(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_restart-session takes <session>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	dir, err := c.frame.resumeDir()
	if err != nil {
		return c.die(exitUsage, "_restart-session: "+err.Error())
	}
	id, ok := restart.Session(c.store, dir, c.args[0])
	if !ok {
		return restartSessionNone
	}
	_, _ = io.WriteString(c.stdout, id+"\n")
	return 0
}

// restartSessionCurrent is restart.RecordedCurrent's follow of an already read recorded session rec: the
// session a /clear moved rec to, or rec when its resume command is missing or of another shape, or the
// frame has no RESUME_DIR.
func restartSessionCurrent(c *call, rec string) string {
	dir, err := c.frame.resumeDir()
	if err != nil {
		return rec
	}
	if id, ok := restart.Session(c.store, dir, rec); ok {
		return id
	}
	return rec
}
