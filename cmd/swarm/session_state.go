package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// sessionIDArgs is how many arguments _session-id takes: <agents.tsv> <name>.
const sessionIDArgs = 2

// sessionStateArgs is how many arguments _session-state takes: <agents.tsv> <name> <read>.
const sessionStateArgs = 3

// The <read> words _session-state takes: whether bash's read of `claude agents --json` worked.
const (
	listRead   = "ok"
	listFailed = "failed"
)

// sessionHerdr is what _session-state prints when herdr answers for the agent (codex, or no session
// recorded), as the inline program printed panes.py's None.
const sessionHerdr = "herdr"

func init() {
	// bash's recorded_session and session_state (bin/lib/agents.sh) run them in place of the inline
	// Python that called panes.py's session_id and session_state.
	register("_session-id", entry{needsFrame: true, run: sessionID})
	register("_session-state", entry{needsFrame: true, run: sessionState})
}

// sessionID is the _session-id entry, which bash's recorded_session runs as
// `binary_run _session-id <agents.tsv> <name>`. It prints sessions.SessionID on one line, as the
// inline program printed session_id's answer: <name>'s Claude session id from its last agents.tsv
// line, or an empty line for none (no line, a codex agent, no session, or a file it cannot read). It
// reads the file through the store, writes nothing and exits 0. With any other number of arguments it
// exits exitUsage with one line.
func sessionID(c *call) int {
	if len(c.args) != sessionIDArgs {
		return c.die(exitUsage, "_session-id takes <agents.tsv> <name>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	id := sessions.Sessions{Store: c.store}.SessionID(c.args[0], c.args[1])
	// A stdout that fails to take the line leaves bash an empty answer, as a failed python3 did.
	_, _ = c.stdout.Write([]byte(id + "\n"))
	return 0
}

// sessionState is the _session-state entry, which bash's session_state runs as
// `binary_run _session-state <agents.tsv> <name> <read>`, with the text of `claude agents --json` on
// stdin. <read> is ok when that call worked and failed when it did not, in place of the environment
// flag the inline program read. With failed, stdin is not read, as the program read it only when
// that flag was set. It prints sessions.SessionState for <name>'s session (sessions.SessionID)
// on one line, as the program printed session_state's answer: herdr when no session is recorded, else
// the state, with ": <waitingFor>" after it when that is not empty. It writes nothing and exits 0.
// With any other number of arguments, or another <read>, it exits exitUsage with one line; a stdin it
// cannot read exits 1 with one line, as the program's failed read did, so bash reads unknown.
func sessionState(c *call) int {
	if len(c.args) != sessionStateArgs {
		return c.die(exitUsage, "_session-state takes <agents.tsv> <name> <read>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	log, name, read := c.args[0], c.args[1], c.args[2]
	if read != listRead && read != listFailed {
		return c.die(exitUsage, "_session-state: <read> is "+listRead+" or "+listFailed+", not '"+read+"'")
	}
	// The failed call's listing reads as none: SessionState takes "" for it.
	listing := ""
	if read == listRead {
		in, err := io.ReadAll(c.stdin)
		if err != nil {
			return c.die(1, "_session-state: reading the session list: "+err.Error())
		}
		listing = string(in)
	}
	st, ok := sessions.SessionState(sessions.Sessions{Store: c.store}.SessionID(log, name), listing)
	out := sessionHerdr
	if ok {
		out = st.Status
		if st.Why != "" {
			out += ": " + st.Why
		}
	}
	// A stdout that fails to take the line leaves bash an empty answer, which it reads as unknown.
	_, _ = c.stdout.Write([]byte(out + "\n"))
	return 0
}
