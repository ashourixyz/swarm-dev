package main

import (
	"fmt"
	"io"
	"os"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/hookinput"
)

// userCaughtUsage starts the line a run with the wrong arguments dies with.
const userCaughtUsage = "_user-caught-reminder takes <pwd>, the hook's own folder"

// userCaughtReminder is the line of context the lead's prompt gets.
const userCaughtReminder = `If this message points out a problem the swarm or the lead missed, log it first: swarm.sh intervene user-caught <cause> "<what they found>". The cause is one word from the list in /swarm-dev:swarm; an unknown one fails and lists them.`

func init() {
	// hooks/user-caught-reminder.sh runs it with no frame, on every prompt of every session.
	register("_user-caught-reminder", entry{run: func(c *call) int {
		return userCaught(c, hookLead{store: c.store, repo: git.Repo{}, agents: herdr.Runner{}, getenv: os.Getenv})
	}})
}

// userCaught is the _user-caught-reminder entry: _user-caught-reminder <pwd>, with the UserPromptSubmit
// hook's JSON on stdin. It prints userCaughtReminder in the lead's session and nothing anywhere else,
// and exits 0 either way; any other number of arguments dies with exitUsage. lead finds the lead's
// project, from the input's cwd as hookinput.Fields gives it (untrimmed, as the hook's command substitution
// left it), else <pwd>, and its session is set here from the input. It writes no file.
func userCaught(c *call, lead hookLead) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, fmt.Sprintf("%s, and was given %d arguments", userCaughtUsage, len(c.args)))
	}
	cwd := c.args[0]
	if in, err := io.ReadAll(c.stdin); err == nil {
		v := hookinput.Fields(in)
		lead.session = v.SessionID
		if !v.Fails(hookinput.KeyCwd) && v.Cwd != "" {
			cwd = v.Cwd
		}
	}
	if _, ok := lead.project(cwd); !ok {
		return 0
	}
	// A prompt that cannot take the line gets none; the hook's echo ignored that too.
	_, _ = fmt.Fprintln(c.stdout, userCaughtReminder)
	return 0
}
