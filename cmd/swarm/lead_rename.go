package main

import (
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadlabel"
	"github.com/redscaresu/swarm-dev/internal/leadsession"
)

// leadRenameWaitEnv is the setting for how many seconds each herdr call may take, and
// leadRenameWaitDefault its default.
const (
	leadRenameWaitEnv     = "SWARM_LEAD_HERDR_WAIT"
	leadRenameWaitDefault = "5"
)

// leadRename labels the herdr workspace and tab the lead runs a command in (leadlabel.Label) and records
// the workspace, so a later command from any workspace there sends herdr nothing. main has run call it
// before the entry args names (call.label), unless another swarm.sh runs this one or its stderr is dropped
// (leadRenameDropped). It does nothing for an entry whose name starts with _, with no project in the
// frame, outside herdr (leadRenameHerdr), in a workspace the record holds, or for anyone but this
// project's lead (leadRenameOwn). It checks them in that order, so only a command in a workspace the
// record lacks starts a process.
//
// Each herdr call is cut at SWARM_LEAD_HERDR_WAIT seconds, 5 by default and at least 1; a setting that is
// no number of seconds is said on stderr and labels nothing. The label is no part of the user's command,
// so nothing herdr does fails it. Each herdr runs in a process group of its own, which a cut kills whole.
// A TERM, HUP or INT kills it too, records nothing and ends the run through exit with 128+N. One the run
// started with ignored stays ignored (signalsWaitCatch), but for status: there all three are
// caught (signalsReportCatch), as status catches them. In a command that logs an events.tsv line,
// frameStop catches them, and ends herdr and the run once its line is written: a catch here could exit
// before it. A rename frameStop ended says and records nothing (leadRenameRunner). Started with SIGINT ignored, the run ignores SIGQUIT too from here on (signalsJobQuit), so
// herdr runs as in a background job of bash's.
func leadRename(c *call, args []string, repo iface.Repo, exit func(int)) {
	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	workspace := os.Getenv("HERDR_WORKSPACE_ID")
	if strings.HasPrefix(command, "_") || c.frame.project == "" || workspace == "" || !leadRenameHerdr(c) {
		return
	}
	leadDir, err := c.frame.leadDir()
	if err != nil {
		_, _ = fmt.Fprintf(c.stderr, "swarm: the lead's workspace is not labelled: %v\n", err)
		return
	}
	if leadlabel.Recorded(c.store, leadDir, workspace) {
		return
	}
	signalsJobQuit()
	if !leadRenameOwn(c, repo) {
		return
	}
	wait := leadEnvOr(os.Getenv(leadRenameWaitEnv), leadRenameWaitDefault)
	bound, ok := workspacesBound(wait)
	if !ok {
		_, _ = fmt.Fprintf(c.stderr, "swarm: %s is %s, not a number of seconds, so the lead's workspace is not labelled\n", leadRenameWaitEnv, strconv.Quote(wait))
		return
	}
	ctx := c.readCtx()
	if !frameStopFirst() {
		catch := signalsWaitCatch
		if command == statusEntry {
			catch = signalsReportCatch
		}
		var stop func()
		ctx, stop = catch(ctx, func() {}, exit)
		defer stop()
	}
	h := herdr.Runner{Group: true, Ctx: ctx, PanesWait: bound}
	r := leadRenameRunner{h}
	leadlabel.Label(leadlabel.Deps{Store: c.store, Workspaces: r, Panes: r, Stderr: c.stderr},
		leadlabel.Lead{Workspace: workspace, Tab: os.Getenv("HERDR_TAB_ID"),
			Project: c.frame.project, Board: c.frame.board, LeadDir: leadDir, Sep: swarmsSep, Bound: bound})
}

// leadRenameRunner is herdr for the label, whose renames never return once frameStop is ending the run: one
// its TERM ended would read as refused, and be said and recorded so.
type leadRenameRunner struct{ herdr.Runner }

func (r leadRenameRunner) WorkspaceRename(workspace, label string, bound time.Duration) iface.HerdrCall {
	defer frameStopRest()
	return r.Runner.WorkspaceRename(workspace, label, bound)
}

func (r leadRenameRunner) TabRename(tab, label string) iface.HerdrCall {
	defer frameStopRest()
	return r.Runner.TabRename(tab, label)
}

// leadRenameHerdr says whether the run is inside herdr: HERDR_ENV is 1, with herdr's socket at
// HERDR_SOCKET_PATH, which the tests drop.
func leadRenameHerdr(c *call) bool {
	if os.Getenv("HERDR_ENV") != "1" {
		return false
	}
	info, err := c.store.Stat(os.Getenv("HERDR_SOCKET_PATH"))
	return err == nil && info.Mode()&fs.ModeSocket != 0
}

// leadRenameDropped says whether the run's stderr goes to /dev/null, as the Stop hook's calls send it: a
// rename herdr refuses is said once, and would be lost there.
func leadRenameDropped(st iface.Store) bool {
	same, ok := st.(iface.SameStore)
	return ok && same.SameFile("/dev/stderr", "/dev/null")
}

// leadRenameOwn says whether the lead of the frame's project runs this command. The project whose folder
// the cwd is in, found with no project set, must be this one, so a command for another project labels
// nothing. A folder in no project (a board kept outside the repo) is the lead's of SWARM_PROJECT's. A
// plugin with no leadsession.PluginHooks has no lead.
func leadRenameOwn(c *call, repo iface.Repo) bool {
	if !c.store.IsFile(c.frame.home + leadsession.PluginHooks) {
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
