package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// loginExpiredArgs is how many arguments loginExpired takes: <agents.tsv> <name> <projects>.
const loginExpiredArgs = 3

// notExpired is loginExpired's exit code for a session that did not stop on an expired login, and
// for one whose log it could not read through, as the inline program's exit 1 and its traceback were.
const notExpired = 1

// loginExpired is bash's login_expired, which review-agent runs in process (review_agent.go) with the
// arguments `<agents.tsv> <name> <projects>`. It exits 0 when <name>'s Claude session,
// the one agents.tsv records for it (sessions.SessionID), stopped on an expired login
// (sessions.LoginExpired over the logs under <projects>, the folder taken as a glob pattern as
// panes.py takes it), and notExpired otherwise. It prints nothing and writes nothing. A log line
// LoginExpired cannot read through (one nested past the JSON limit, or a message that is no object),
// where the Python raised, exits notExpired with one line on stderr, and logs no outcome, as the
// traceback did not. With any other number of arguments it exits exitUsage with one line.
func loginExpired(c *call) int {
	if len(c.args) != loginExpiredArgs {
		return c.die(exitUsage, "_login-expired takes <agents.tsv> <name> <projects>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	s := sessions.Sessions{Store: c.store, Projects: c.args[2]}
	expired, err := s.LoginExpired(s.SessionID(c.args[0], c.args[1]))
	if err != nil {
		// A stderr that fails to take the line leaves the same exit code, which is what the caller reads.
		_, _ = c.stderr.Write([]byte("swarm: _login-expired: " + err.Error() + "\n"))
		return notExpired
	}
	if !expired {
		return notExpired
	}
	return 0
}
