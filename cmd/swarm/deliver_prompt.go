package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// agents.tsv's line as deliverPromptClaude reads it: its field count, and the name and kind fields.
const (
	deliverPromptFields     = 7
	deliverPromptNameField  = 2
	deliverPromptKindField  = 3
	deliverPromptClaudeKind = "claude"
)

// deliverPromptDeps are a delivery's reads: herdr, Claude Code's listing (claude agents --json: what it
// printed, and whether it failed) and the scaled sleep.
type deliverPromptDeps struct {
	agents iface.Prompts
	claude func() ([]byte, error)
	nap    func(seconds float64) error
}

// deliverPromptWith is prompt.DeliverDeps for agent name over d: its lines on stderr, and its Claude
// session read before each send and checked after (session_took), with line the prompt's line to find
// in the session's log. The agent entry (agent.go) sends a start's brief through it too.
func deliverPromptWith(c *call, d deliverPromptDeps, name, line string) prompt.DeliverDeps {
	return prompt.DeliverDeps{
		Agents:  d.agents,
		Nap:     d.nap,
		Say:     func(l string) { _, _ = fmt.Fprintln(c.stderr, l) },
		Session: func() prompt.Session { return deliverPromptSession(c, d, name, line) },
		Took: func(s prompt.Session) bool {
			ask := sessionTookAsk{agents: c.frame.agentsLog, name: name, projects: c.frame.claudeProjects, mark: s.Mark, line: s.Line}
			var listing func() ([]byte, error)
			if !s.LogOnly {
				// What claude printed, even on a failed exit, as session_took's `claude_agents || true` piped it.
				listing = func() ([]byte, error) { out, _ := d.claude(); return out, nil }
			}
			return sessionTookFor(c, ask, listing)
		},
	}
}

// deliverPromptNums parses the timeout in ms (over 0), then the reads, retries and backoff (any whole
// number, as bash's arithmetic took them), false when one is not.
func deliverPromptNums(ms string, rest ...string) ([]int, bool) {
	out := make([]int, 0, 1+len(rest))
	for i, s := range append([]string{ms}, rest...) {
		v, err := strconv.Atoi(s)
		if err != nil || i == 0 && v <= 0 {
			return nil, false
		}
		out = append(out, v)
	}
	return out, true
}

// deliverPromptSession is the session read bash's deliver_baseline made: for an agent with a claude line in
// agents.tsv, Claude Code's state for its session (session_state, over one listing, none when claude
// fails) and its log's size (session_mark, which says why on stderr when it cannot stat the log, and
// then leaves no session to read).
func deliverPromptSession(c *call, d deliverPromptDeps, name, line string) prompt.Session {
	if !deliverPromptClaude(c, name) {
		return prompt.Session{}
	}
	listing, err := d.claude()
	if err != nil {
		listing = nil
	}
	st, ok := sessions.SessionState(sessions.Sessions{Store: c.store}.SessionID(c.frame.agentsLog, name), string(listing))
	mark, err := sessionTookMark(c, c.frame.agentsLog, name, c.frame.claudeProjects)
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: _session-mark: "+err.Error())
		return prompt.Session{}
	}
	idle := ok && st.Status == sessions.StateIdle && st.Why == ""
	return prompt.Session{On: true, Mark: strconv.FormatInt(mark, 10), Line: line, Resend: idle, LogOnly: !idle}
}

// deliverPromptClaude is bash deliver_baseline's check of agents.tsv, `awk -F'\t' 'NF == 7 && $3 == name &&
// $4 == "claude"'`: some line of 7 tab-separated fields names the agent with kind claude. A file it
// cannot read has none.
func deliverPromptClaude(c *call, name string) bool {
	data, err := c.store.ReadFile(c.frame.agentsLog)
	if err != nil {
		return false
	}
	for l := range strings.SplitSeq(string(data), "\n") {
		if f := strings.Split(l, "\t"); len(f) == deliverPromptFields && f[deliverPromptNameField] == name &&
			f[deliverPromptKindField] == deliverPromptClaudeKind {
			return true
		}
	}
	return false
}
