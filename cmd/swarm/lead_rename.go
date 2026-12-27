package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadlabel"
	"github.com/redscaresu/swarm-dev/internal/leadsession"
)

const (
	// leadRenameWaitEnv is the setting for how many seconds each herdr call may take, and
	// leadRenameWaitDefault its default.
	leadRenameWaitEnv     = "SWARM_LEAD_HERDR_WAIT"
	leadRenameWaitDefault = "5"
	// leadRenameHook is the hook, under the plugin root, that tells the lead's session apart: a copy of
	// bin/ alone (a test's stand-in plugin) has none, so no lead.
	leadRenameHook = "/hooks/lead-session.sh"
)

func init() {
	// bash's lead_rename (bin/lib/lifecycle.sh) runs it before every command, past its guards.
	register("_lead-rename", entry{needsFrame: true, run: func(c *call) int { return leadRename(c, git.Repo{}, os.Exit) }})
}

// leadRename is _lead-rename: it labels the herdr workspace and tab the lead runs this command in
// (leadlabel.Label), each herdr call cut at SWARM_LEAD_HERDR_WAIT seconds, 5 by default and at least 1.
// It does nothing, and exits 0, for anyone but this project's lead (leadRenameOwn), and says so when the
// setting is no number of seconds. The label is no part of the user's command, so nothing herdr does
// fails it. Each herdr runs in a process group of its own, which a cut kills whole, as bash's within did;
// a TERM, HUP or INT kills it too, records nothing and ends the run through exit with 128+N
// (signalsWaitCatch). Started from a background job (SIGINT ignored), it ignores SIGQUIT too
// (signalsJobQuit), so its herdr runs as bash's did. An argument dies with exitUsage.
func leadRename(c *call, repo iface.Repo, exit func(int)) int {
	signalsJobQuit()
	if len(c.args) != 0 {
		return c.die(exitUsage, fmt.Sprintf("_lead-rename takes no argument, and was given %d", len(c.args)))
	}
	leadDir, err := c.frame.leadDir()
	if err != nil {
		return c.die(1, err.Error())
	}
	if !leadRenameOwn(c, repo) {
		return 0
	}
	wait := leadEnvOr(os.Getenv(leadRenameWaitEnv), leadRenameWaitDefault)
	bound, ok := workspacesBound(wait)
	if !ok {
		_, _ = fmt.Fprintf(c.stderr, "swarm: %s is %s, not a number of seconds, so the lead's workspace is not labelled\n", leadRenameWaitEnv, strconv.Quote(wait))
		return 0
	}
	ctx, stop := signalsWaitCatch(c.readCtx(), func() {}, exit)
	defer stop()
	h := herdr.Runner{Group: true, Ctx: ctx, PanesWait: bound}
	leadlabel.Label(leadlabel.Deps{Store: c.store, Workspaces: h, Panes: h, Stderr: c.stderr},
		leadlabel.Lead{Workspace: os.Getenv("HERDR_WORKSPACE_ID"), Tab: os.Getenv("HERDR_TAB_ID"),
			Project: c.frame.project, Board: c.frame.board, LeadDir: leadDir, Sep: swarmsSep, Bound: bound})
	return 0
}

// leadRenameOwn says whether the lead of the frame's project runs this command. The project whose folder
// the cwd is in, found with no project set, must be this one, so a command for another project labels
// nothing. A folder in no project (a board kept outside the repo) is the lead's of SWARM_PROJECT's.
func leadRenameOwn(c *call, repo iface.Repo) bool {
	if !c.store.IsFile(c.frame.home + leadRenameHook) {
		return false
	}
	s := leadsession.Session{Dir: os.Getenv("PWD"), Agent: os.Getenv("SWARM_AGENT"), GhCaller: os.Getenv("SWARM_GH_CALLER")}
	if own, ok := leadsession.Project(repo, c.store, s); ok {
		return own == c.frame.project
	}
	s.Project = os.Getenv("SWARM_PROJECT")
	_, ok := leadsession.Project(repo, c.store, s)
	return ok
}
