package main

import (
	"fmt"
	"io"
	"os"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/hookinput"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadsession"
)

// userCaughtUsage starts the line a run with the wrong arguments dies with.
const userCaughtUsage = "_user-caught-reminder takes <pwd>, the hook's own folder"

// userCaughtReminder is the line of context the lead's prompt gets.
const userCaughtReminder = `If this message points out a problem the swarm or the lead missed, log it first: swarm.sh intervene user-caught <cause> "<what they found>". The cause is one word from the list in /swarm-dev:swarm; an unknown one fails and lists them.`

// The variables the session folder is found from, as hooks/lead-session.sh's session_dir handed them on.
const (
	userCaughtProjectDirEnv = "CLAUDE_PROJECT_DIR"
	userCaughtConfigDirEnv  = "CLAUDE_CONFIG_DIR"
	userCaughtHomeEnv       = "HOME"
)

func init() {
	// hooks/user-caught-reminder.sh runs it with no frame, on every prompt of every session.
	register("_user-caught-reminder", entry{run: func(c *call) int { return userCaught(c, git.Repo{}, os.Getenv) }})
}

// userCaught is the _user-caught-reminder entry: _user-caught-reminder <pwd>, with the UserPromptSubmit
// hook's JSON on stdin. It prints userCaughtReminder in the lead's session and nothing anywhere else,
// and exits 0 either way; any other number of arguments dies with exitUsage. The session folder is
// leadsession.SessionDir's, from CLAUDE_PROJECT_DIR, else the input's cwd as hookinput.Fields gives it
// (untrimmed, as the hook's command substitution left it), else <pwd>. The lead is leadsession.Project's,
// with the agent, gh caller and project variables read through agentenv's names. It writes no file.
func userCaught(c *call, repo iface.Repo, getenv func(string) string) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, fmt.Sprintf("%s, and was given %d arguments", userCaughtUsage, len(c.args)))
	}
	cwd := c.args[0]
	if in, err := io.ReadAll(c.stdin); err == nil {
		if v := hookinput.Fields(in); !v.Fails(hookinput.KeyCwd) && v.Cwd != "" {
			cwd = v.Cwd
		}
	}
	dir, ok := leadsession.SessionDir(c.store, leadsession.Dirs{Cwd: cwd, ProjectDir: getenv(userCaughtProjectDirEnv),
		ConfigDir: getenv(userCaughtConfigDirEnv), Home: getenv(userCaughtHomeEnv)})
	if !ok {
		return 0
	}
	if _, ok := leadsession.Project(repo, c.store, leadsession.Session{Dir: dir, Agent: getenv(agentenv.SwarmAgent),
		GhCaller: getenv(agentenv.SwarmGhCaller), Project: getenv(agentenv.SwarmProject)}); !ok {
		return 0
	}
	// A prompt that cannot take the line gets none; the hook's echo ignored that too.
	_, _ = fmt.Fprintln(c.stdout, userCaughtReminder)
	return 0
}
