package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/story"
)

// roleReasonFlag is story_role's form of _role: a refusal's reason goes on stdout, bare, and the
// entry exits 1 with nothing on stderr, as bash's story_role printed it for build_story's die. The story entry (story.go) calls story.Role itself.
const roleReasonFlag = "--reason"

func init() {
	// swarm.sh _role <slug> (a test hook) runs it through its marker, and `_role --reason <slug>` is
	// the form bash's story_role ran.
	register("_role", entry{needsFrame: true, run: roleEntry})
}

// roleEntry is the _role entry: it prints story.Role's role for <slug>, with a newline, and exits 0.
// A refusal (no story, an attempts: that is not a whole number, a story it cannot read) dies with the
// reason, as the _role arm's die did; with --reason first it prints the reason on stdout and exits 1,
// as story_role did. escalate_after, sonnet_share and AGENT_NAME_MAX come from the frame, and a value
// that is not a whole number dies. Any other arguments exit exitUsage with one line.
func roleEntry(c *call) int {
	args, reason := c.args, len(c.args) > 0 && c.args[0] == roleReasonFlag
	if reason {
		args = args[1:]
	}
	if len(args) != 1 {
		return c.die(exitUsage, "_role takes [--reason] <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	in, err := roleIn(c)
	if err != nil {
		return c.die(1, "_role: "+err.Error())
	}
	got, err := story.Role(in, args[0])
	if err != nil && reason {
		_, _ = fmt.Fprintln(c.stdout, err.Error())
		return 1
	}
	if err != nil {
		return c.die(1, err.Error())
	}
	if _, err := fmt.Fprintln(c.stdout, got); err != nil {
		return c.die(exitUsage, "_role: cannot print the role: "+err.Error())
	}
	return 0
}

// roleIn is story.Role's input from the frame.
func roleIn(c *call) (story.RoleIn, error) {
	f := c.frame
	in := story.RoleIn{
		Store: c.store, Board: f.board, ProjectDir: f.project,
		AgentKinds: strings.Fields(f.agentKinds), AgentsLog: f.agentsLog,
	}
	for _, n := range []struct {
		name, value string
		to          *int
	}{
		{"escalate_after", f.setting("escalate_after"), &in.EscalateAfter},
		{"sonnet_share", f.setting("sonnet_share"), &in.SonnetShare},
		{"AGENT_NAME_MAX", f.agentNameMax, &in.AgentNameMax},
	} {
		v, err := strconv.Atoi(n.value)
		if err != nil {
			return in, fmt.Errorf("%s is %q, not a whole number", n.name, n.value)
		}
		*n.to = v
	}
	return in, nil
}
