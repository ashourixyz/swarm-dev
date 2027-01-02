package main

import (
	"errors"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// The words of tidy's arguments, and the variables it reads beside the frame's fields.
const (
	tidyCmdBoard  = "--board"
	tidyCmdYes    = "--yes"
	tidyCmdPaneID = "HERDR_PANE_ID"
	tidyCmdGitDir = "/.git"
)

// tidyCmdBoardDie is bin/swarm.sh's die for `tidy --board` with anything after it, word for word.
const tidyCmdBoardDie = "tidy: --board takes nothing after it (swarm.sh tidy --board)"

// tidyCmdHerdrBound bounds tidy_panes' herdr agent list and pane list, as internal/tidy bounds its own
// herdr runs. Bash ran them with no bound; a list cut at it reads as a herdr that gave no list.
const tidyCmdHerdrBound = 10 * time.Second

// runTidy is `tidy [--yes]` and `tidy --board`, as bin/swarm.sh's tidy branch runs them, and
// `tidy --stop-old-lead` (tidy_stop.go) and `tidy --delete-origin` (tidy_origin.go), each of which takes
// any call that holds its flag. --board, with
// nothing after it, is tidy.Board, and runs no herdr check; anything after it dies. Any other form dies
// outside herdr with require_herdr's line, then runs tidy.Panes and, unless Panes died, tidy.Worktrees,
// whose exit is the run's; --yes as the first argument closes and removes, and any other first argument
// only lists, as bash's [[ $1 != --yes ]] read it. The list form alone ends with tidy.OldLeads, whatever
// Worktrees' exit, so the drive's --yes reads no ps for it.
// --yes alone then runs tidyStoreAside (tidy_store.go), which removes the old stores that were moved
// aside, and tidyRequests (tidy_requests.go), which removes the user's requests that ended long ago, and
// ends with goCacheTrim (go_cache.go), which trims Go's build cache in swarm-dev's own project. All three
// leave the exit as Worktrees gave it. closers reads the open PRs and logs closed panes.
// tidy_entry.go registers it as the tidy entry, beside its marker, with newTidyClosers.
func runTidy(c *call, args []string, closers tidy.Closers) int {
	if tidyStopAsked(args) {
		return tidyStopForm(c, args)
	}
	if tidyOriginAsked(args) {
		return tidyOriginForm(c, args)
	}
	if len(args) > 0 && args[0] == tidyCmdBoard {
		return tidyCmdBoardForm(c, args)
	}
	if c.frame.env["HERDR_ENV"] != "1" {
		return c.die(1, tellNoHerdr)
	}
	d, err := tidyCmdDeps(c, closers)
	if err != nil {
		return c.die(1, err.Error())
	}
	yes := len(args) > 0 && args[0] == tidyCmdYes
	if err := tidy.Panes(d, yes); err != nil {
		return c.die(1, err.Error())
	}
	code := tidy.Worktrees(d, yes)
	if yes {
		tidyStoreAside(c)
		tidyRequests(c)
		goCacheTrim(c)
	} else {
		tidy.OldLeads(d)
	}
	return code
}

// tidyCmdBoardForm is `tidy --board`: Board's report on stdout, the reads it went past on stderr, and
// its die, if any, last.
func tidyCmdBoardForm(c *call, args []string) int {
	if len(args) != 1 {
		return c.die(1, tidyCmdBoardDie)
	}
	rd := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	rep := tidy.Board(tidy.BoardDeps{Reader: rd, Repo: git.Repo{}})
	_, _ = c.stdout.Write([]byte(rep.Out))
	if rep.Warn != nil {
		_, _ = c.stderr.Write([]byte(rep.Warn.Error() + "\n"))
	}
	if rep.Die != "" {
		return c.die(1, rep.Die)
	}
	return 0
}

// tidyCmdDeps fills tidy.Deps from the frame, the adapters and closers. The store must give the disk
// usage (iface.DiskUsage), as internal/adapter/store's does, for the size --yes frees.
func tidyCmdDeps(c *call, closers tidy.Closers) (tidy.Deps, error) {
	state, err := c.frame.stateDir()
	if err != nil {
		return tidy.Deps{}, err
	}
	disk, ok := c.store.(iface.DiskUsage)
	if !ok {
		return tidy.Deps{}, errors.New("tidy: the store gives no disk usage, so the space freed could not be counted")
	}
	_, gitErr := c.store.Stat(c.frame.project + tidyCmdGitDir)
	run := herdr.Runner{Ctx: c.readCtx()}
	me := c.frame.env[tidyCmdPaneID]
	return tidy.Deps{
		Closers: closers, Repo: git.Repo{}, Store: c.store, Out: c.stdout, Err: c.stderr,
		Project: c.frame.project, IsGit: gitErr == nil, Board: c.frame.board, StateDir: state,
		Branches: c.frame.setting(tidyBasesKey), Me: me,
		Closable:      func() ([]tidy.Pane, error) { return tidyCmdClosable(c, run, state, me) },
		PaneList:      run.PaneList,
		PaneClose:     run.PaneClose,
		DiskKB:        disk.DiskKB,
		ProcessesWide: run.ProcessesWide,
	}, nil
}

// tidyCmdClosable is tidy_panes' reads: herdr's agent list and pane list, each a die when herdr gives
// none, then tidyPanes' pick over them for this project's panes (own_panes), the pane tidy runs
// in aside. A pick that fails says why on stderr, and dies with
// tidy_panes' line.
func tidyCmdClosable(c *call, run herdr.Runner, state, me string) ([]tidy.Pane, error) {
	agents, err := run.Agents(tidyCmdHerdrBound)
	if err != nil {
		return nil, errors.New("tidy: herdr gave no agent list")
	}
	panesOut, err := run.PaneList(tidyCmdHerdrBound)
	if err != nil {
		return nil, errors.New("tidy: herdr gave no pane list")
	}
	own := map[string]bool{}
	for _, p := range agentnames.OwnPanes(c.store, state) {
		own[p] = true
	}
	origin := &tidyOrigin{repo: git.Repo{}, store: c.store, project: c.frame.project, board: c.frame.board,
		bases: c.frame.setting(tidyBasesKey), sess: sessions.Sessions{Store: c.store, Projects: c.frame.claudeProjects},
		agentsLog: c.frame.agentsLog, runner: run}
	in := tidyInput{State: state, Agents: string(agents), Panes: string(panesOut), Me: me, Own: own, Origin: origin}
	picked, err := tidyPanes(c.store, in)
	if err != nil {
		_, _ = c.stderr.Write([]byte("swarm: _tidy-panes: " + err.Error() + "\n"))
		return nil, errors.New("tidy: could not read herdr's lists")
	}
	out := make([]tidy.Pane, len(picked))
	for i, p := range picked {
		out[i] = tidy.Pane(p)
	}
	return out, nil
}
