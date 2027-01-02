package main

// This file is the binary's reconcile: internal/reconcile's Board over the frame and the adapters, one at
// a time per project, under .swarm/reconcile.lock. The closes and the clear of the red mains are in
// process, and so are the restack, the pull and the start of the waiter that closes a finished pane
// (reconcile_arms.go).

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/boardlock"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/closepanes"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reconcile"
	"github.com/redscaresu/swarm-dev/internal/restack"
)

const (
	reconcileName = "reconcile"
	// reconcilePidFlag, first, gives the pid of the swarm.sh that runs reconcile inside its own command.
	reconcilePidFlag = "--pid"
	reconcileDied    = 1 // die()'s exit
	// reconcileState is the lock without its .lock, as the die of a lock still held names it.
	reconcileState = "/.swarm/reconcile"
	// reconcileWaitVar sets how many seconds a reconcile waits for another to finish.
	reconcileWaitVar     = "SWARM_RECONCILE_WAIT"
	reconcileWaitSecs    = 300
	reconcileReadWaitVar = "SWARM_RECONCILE_READ_WAIT"
	// reconcileReadSecs is how long each gh read of a repo, PR or branch may take. One past it is killed,
	// with all it started, and counts as unread.
	reconcileReadSecs = 60
	// reconcileUntracked is git ls-files --error-unmatch's exit for a file git does not track.
	reconcileUntracked = 1
)

func init() {
	// `swarm.sh reconcile`, which merge also does in its own process (merge_after_steps.go) for a story's
	// merge, and _ready-tell (ready_tell.go) in its own process for a board PR's.
	register(reconcileName, entry{needsFrame: true, run: reconcileCmd})
	// A test hook now: _ready-tell asks reconcileUpstream in its own process.
}

// errReconcileStopped is a run that a TERM, HUP or INT stopped.
var errReconcileStopped = errors.New("stopped by a signal")

// reconcileSaid is a close or a clear that died with this exit code, its line already on stderr and
// kept as the call's.
type reconcileSaid struct{ code int }

func (e *reconcileSaid) Error() string { return fmt.Sprintf("a close failed (exit %d)", e.code) }

// reconcileRun is one reconcile. ctx ends on a TERM, HUP or INT, and the programs its reads start die
// with it. closes is the call its closes run on: under ctx, with no stdin. states is what Batch read, until
// ClearBatch. inside is that --pid was given, so another command runs this one. batchPR is a PR's state from
// what Batch read, also after ClearBatch, else from gh; board sets it.
type reconcileRun struct {
	*call
	ctx      context.Context
	closes   *call
	wait     time.Duration
	readWait time.Duration
	pid      int
	inside   bool
	states   reconcile.PRStates
	batchPR  func(url string) (string, error)
}

// reconcileCmd is `reconcile [--pid <pid>]`: it finishes each item in review whose PRs merged, sends back
// to ready one whose PR closed unmerged, and pulls the main checkout (reconcile.Board). It exits 0, or
// reconcileDied with one line for a lock it could not take, a step that failed, and a read GitHub's rate
// limit refused, whose line names the reset. <pid> is the command a retired agent's pane waits for before
// it closes, such as the merge that runs this; without it, that is this process. Without it, and in the
// lead's session, it then also ends each of the user's requests whose work has ended (requestEnds). A TERM, HUP
// or INT kills the read in flight, lets a write, a tell, a close waiter's start or the clear of a build end, frees the lock
// and exits 128 plus the signal's number. Any other argument is ignored.
func reconcileCmd(c *call) int {
	signalsKeepBackground() // before a signal is caught: it reads whether INT is ignored
	r := &reconcileRun{call: c, pid: os.Getpid()}
	if len(c.args) > 1 && c.args[0] == reconcilePidFlag {
		pid, ok := wholeNumber(c.args[1], math.MaxInt32)
		if !ok || pid == 0 {
			return c.die(exitUsage, "reconcile: "+reconcilePidFlag+" takes a process id, not '"+c.args[1]+"'")
		}
		r.pid, r.inside = pid, true
	}
	var err error
	if r.wait, err = reconcileSeconds(reconcileWaitVar, reconcileWaitSecs, 0); err != nil {
		return c.die(reconcileDied, "reconcile: "+err.Error())
	}
	if r.readWait, err = reconcileSeconds(reconcileReadWaitVar, reconcileReadSecs, 1); err != nil {
		return c.die(reconcileDied, "reconcile: "+err.Error())
	}
	if os.Getenv(stateCallLineVar) == "" {
		_ = os.Setenv(stateCallLineVar, reconcileName) // the holder of each item lock a close or a write takes
	}
	ctx, release := signalsKeptStopContext(context.Background())
	defer release()
	r.ctx = ctx
	closes := *c
	closes.ctx, closes.stdin = ctx, nil
	r.closes = &closes
	return r.end(r.run())
}

// reconcileSeconds is the variable name as whole seconds from least, or def when it is unset or empty.
func reconcileSeconds(name string, def, least int) (time.Duration, error) {
	v := os.Getenv(name)
	if v == "" {
		return time.Duration(def) * time.Second, nil
	}
	s, ok := wholeNumber(v, maxWaitSeconds)
	if !ok || s < least {
		return 0, fmt.Errorf("%s is a whole number of seconds from %d up to %d, not '%s'", name, least, maxWaitSeconds, v)
	}
	return time.Duration(s) * time.Second, nil
}

// end is the run's exit for err. A stopped run says no die line, as its line is logged as interrupted.
func (r *reconcileRun) end(err error) int {
	var said *reconcileSaid
	var limit *reconcile.RateLimitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &said):
		return said.code
	case errors.As(err, &limit):
		return r.die(reconcileDied, "reconcile: "+limit.Error())
	case !errors.Is(err, errReconcileStopped):
		return r.die(reconcileDied, err.Error())
	}
	for _, s := range stops {
		if context.Cause(r.ctx).Error() == s.name {
			_, _ = fmt.Fprintln(r.stderr, "swarm: reconcile: stopped by "+s.name)
			return signalsExitBase + int(s.sig)
		}
	}
	return reconcileDied
}

// run is locked, then requestEnds unless another command runs this one: a merge writes nothing to the store.
// Its error is errReconcileStopped when a signal ended it in here.
func (r *reconcileRun) run() (err error) {
	defer func() {
		p := recover()
		if p != nil && p != any(errReconcileStopped) {
			panic(p)
		}
		if p != nil {
			err = errReconcileStopped
		}
	}()
	if err := r.locked(); err != nil || r.inside {
		return err
	}
	r.step(func() int { r.requestEnds(recordStore(r.call)); return 0 })
	return nil
}

// here ends the run once a signal has come, with a panic that run recovers: the rules' funcs mostly have
// no error to stop on, and the defers on the way free the lock. Every read calls it after, so no rule acts
// on an answer the signal cut, and every step that changes something calls it before.
func (r *reconcileRun) here() {
	if r.ctx.Err() != nil {
		panic(errReconcileStopped)
	}
}

// locked is reconcile.Board under the project's reconcile lock, which bash's _board-lock shares: merges
// through a merge queue run side by side, and two pulls of one checkout at once would collide.
func (r *reconcileRun) locked() error {
	lock := r.frame.project + reconcileState + ".lock"
	if err := r.store.MkdirAll(r.frame.project + "/.swarm"); err != nil {
		return errors.New("reconcile: cannot create " + r.frame.project + "/.swarm")
	}
	d := boardlock.Deps{Store: r.store, Now: clock.Real, Pid: os.Getpid(), Command: stateHolderCommand(), Self: os.Getpid(), Broke: r.boardLockBroke,
		// Between two tries nothing is held, so a signal may end the wait here.
		Sleep: func(d time.Duration) { clock.Sleep(d); r.here() }}
	err := boardlock.Take(d, lock, r.wait)
	if errors.Is(err, boardlock.ErrHeld) {
		r.boardLockHeldNote(d, lock)
		return fmt.Errorf("board state: %s is locked (%s is still there after %ds); if no swarm.sh is writing it, remove %s and run this again",
			r.frame.project+reconcileState, lock, int(r.wait/time.Second), lock)
	}
	if err != nil {
		r.boardLockFail("cannot take " + lock + ": " + err.Error())
		return errors.New("board state: cannot take " + lock)
	}
	// A failed release must not fail a finished reconcile.
	defer func() { _ = boardlock.Release(r.store, lock, os.Getpid()) }()
	r.here()
	board, err := r.board()
	if err != nil {
		return errors.New("reconcile: " + err.Error())
	}
	return reconcile.Board(board)
}

// board fills Board's deps. The error is a frame field a close needs that binary_run did not set.
func (r *reconcileRun) board() (reconcile.BoardDeps, error) {
	names, err := freeNameDeps(r.closes)
	if err != nil {
		return reconcile.BoardDeps{}, err
	}
	fm := frontmatter.Reader{Store: r.store, Board: r.frame.board, ProjectDir: r.frame.project}
	repo, host := reconcileRepo{git.Repo{Group: true, Stop: r.ctx}, r}, reconcileHost{r}
	reads := reconcile.ReadsDeps{FM: fm, ReposDir: r.frame.setting(reposDirKey), Repo: repo, Host: host,
		ReadWait: r.readWait, WorktreeFor: boardstate.WorktreeFor, Err: r.stderr}
	state := func(url string) (string, error) { return reads.PRState(r.states, url) }
	var batch reconcile.PRStates
	r.batchPR = func(url string) (string, error) { return reads.PRState(batch, url) }
	build := r.build(fm, repo, host, names)
	log := events.New(r.store, r.frame.project, r.frame.home, r.stderr)
	event := func(slug, outcome string) { _ = log.Append(clock.Real(), reconcileName, slug, outcome) } // a lost line fails nothing
	gone := reconcile.GoneDeps{FM: fm, BoardInRepo: r.frame.boardInRepo, Repo: repo, PRState: state,
		MergedBuild: build.MergedBuild, Event: event, Out: r.stdout, Err: r.stderr}
	wait, waitErr := stateLockWait()
	items := frontmatter.Writer{Reader: fm, Lock: r.stateLock(waitErr), Wait: wait}
	builderState := func(slug string) string {
		return agentnames.BuilderState(r.store, agentnames.Builder{InHerdr: build.InHerdr,
			List: func() ([]byte, error) { return build.Herdr(builderStateBound) }, State: names.State, Name: agentnames.Cut(slug, names.Max)})
	}
	stacked := reconcileArmsRestack(r, restack.Deps{FM: fm, ReposDir: reads.ReposDir, Repo: repo, Host: host,
		ReadWait: r.readWait, BuilderState: builderState})
	return reconcile.BoardDeps{
		FM: fm, BoardInRepo: r.frame.boardInRepo,
		Batch: func() (err error) {
			r.states, err = reads.ReadAll()
			batch = r.states
			return err
		},
		ClearBatch: func() { r.states = reconcile.PRStates{} },
		PRState:    state, BranchMerged: build.BranchMerged, KeptBuild: build.KeptBuild,
		Combined:     func(url string) (reconcile.Result, error) { return combinedInto(r.stderr, host, url) },
		BuilderState: builderState, ClearBuild: build.ClearBuild, MergedBuild: build.MergedBuild,
		Set: func(item string, pairs []frontmatter.Pair) error {
			r.here()
			err := items.Set(item, pairs)
			r.stateCause(stateSetName, err)
			return err
		},
		Drop: func(item string) error {
			r.here()
			return reconcileDrop(items.Drop(item))
		},
		DeleteItem: func(item string) (string, error) {
			r.here()
			line, err := items.DeleteItem(item, r.stateDropMove(git.Repo{}))
			return line, reconcileDrop(err)
		},
		Event: event,
		Restack: func(slug string, urls []string) int {
			return r.step(func() int { restack.Children(stacked, slug, urls); return 0 })
		},
		HasUpstream: build.HasUpstream, BehindUpstream: build.BehindUpstream,
		Pull: func() error {
			why := ""
			if code := r.step(func() (code int) { code, why = reconcileArmsPull(r.call); return code }); code != 0 {
				return errors.New(why)
			}
			return nil
		},
		Tracked: func(item string) bool {
			res, err := repo.Run(iface.GitCall{Dir: r.frame.project, Bound: closeGitBound, Args: []string{"ls-files", "--error-unmatch", "--", item}})
			return err != nil || res.TimedOut || res.Code != reconcileUntracked // a git that gave no answer deletes nothing
		},
		GreenMains: func() int { return r.step(func() int { return reconcileGreenMains(r.call) }) },
		DropGone:   gone.DropGone,
		Out:        r.stdout, Err: r.stderr,
	}, nil
}

// reconcileGreenMains is the clear of each red main whose base's head is green: fix_main.go's
// newFixMain and GreenMains in this process, as the _green-mains entry ran them under the bridge arm that
// went. Its die and its event fields are its own, never reconcile's, as that bash's swarm.sh's were.
func reconcileGreenMains(c *call) int {
	g := *c
	g.args, g.stdin, g.kept = nil, nil, nil
	return fixMainDo(&g, fixMainGreenName, fixMain.GreenMains)
}

// step runs a close, the clear of a build, an archive, a close waiter's start, the restack, the pull or the clear of
// the red mains between two looks for a signal. The last four make their changes on the command's own call, not one
// under ctx, so it cuts none of them. A signal to swarm.sh still reaches them, as swarm.sh ends its process tree. The
// restack ends at its first read after the signal, a tell already on its way let end. The pull and the
// clear catch the signal too: the pull puts back what it changed, and the clear stops its reads.
func (r *reconcileRun) step(run func() int) int {
	r.here()
	code := run()
	r.here()
	return code
}

// reconcileDrop names the entry a failed drop went through as bash's state_drop did, nil for none.
func reconcileDrop(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", stateDropName, err)
}

// build fills the deps of the rules that end a merged build: herdr's reads, and the closes, which are
// the _close-agent, _shut-agent and _archive forms and runClearBuild in process.
func (r *reconcileRun) build(fm frontmatter.Reader, repo iface.Repo, host iface.CodeHost, names agentnames.Deps) reconcile.BuildDeps {
	sessions := names.Sessions
	names.Sessions = func() (string, bool) {
		list, ok := sessions()
		r.here()
		return list, ok
	}
	return reconcile.BuildDeps{
		FM: fm, ReposDir: r.frame.setting(reposDirKey), BoardInRepo: r.frame.boardInRepo, Repo: repo, Host: host, ReadWait: r.readWait,
		Branch:  func(slug string) (url, head, nwo string) { return r.states.Branch(slug) },
		InHerdr: r.frame.env[agentHerdrEnv] == "1", PaneID: r.frame.env[closePanesPaneVar],
		Herdr: func(bound time.Duration) ([]byte, error) {
			list, err := herdr.Runner{Ctx: r.ctx}.Agents(bound)
			r.here()
			return list, err
		},
		Names: names,
		CloseBuilder: func(slug string) (bool, error) {
			c := r.form(slug)
			switch code := r.step(func() int { return runCloseAgent(c, closeEntriesPanes(c), newCloseBuilds(c)) }); code {
			case closepanes.ExitClosed:
				return false, nil
			case closepanes.ExitKept, closepanes.ExitRefused:
				return true, nil
			default:
				return true, &reconcileSaid{code}
			}
		},
		ClearBuild: func(slug, why, prs string) error {
			if code := r.step(func() int { return runClearBuild(r.form(slug, why, prs)) }); code != 0 {
				return &reconcileSaid{code}
			}
			return nil
		},
		Shut:    r.shut,
		Archive: func(name string) { r.step(func() int { return runArchive(r.form(name)) }) },
		CloseWhenIdle: func(name, pane string) int {
			return r.step(func() int { return reconcileArmsCloseIdleStart(r.call, name, pane, r.pid) })
		},
		Out: r.stdout, Err: r.stderr,
	}
}

// form is a close's call with args: under ctx, with no stdin, and a copy, so no form sees another's args.
func (r *reconcileRun) form(args ...string) *call {
	c := *r.closes
	c.args = args
	return &c
}

// shut is shut_agent <name>, with no --all.
func (r *reconcileRun) shut(name string) (closeagent.ShutResult, error) {
	r.here()
	panes, err := newClosePanes(r.closes, false)
	if err != nil {
		return closeagent.ShutKept, err
	}
	got, err := panes.Shut(name)
	r.here()
	return got, err
}

// reconcileRepo is git, each run in a process group of its own that its bound, or a signal, kills whole, so
// no ssh of a fetch runs on once the lock is freed. No answer a signal cut is returned.
type reconcileRepo struct {
	iface.Repo
	r *reconcileRun
}

// Run is Repo.Run, then here.
func (g reconcileRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	res, err := g.Repo.Run(call)
	g.r.here()
	return res, err
}

// reconcileHost is gh, each run in a process group of its own that its caller's bound, or a signal, kills
// whole, as within did. No answer a signal cut is returned.
type reconcileHost struct{ r *reconcileRun }

// Run is gh.Host's Run under ctx and the run's own, then here.
func (h reconcileHost) Run(ctx context.Context, args ...string) iface.GhResult {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(h.r.ctx, cancel)()
	res := gh.Host{Group: true}.Run(ctx, args...)
	h.r.here()
	return res
}

// reconcileUpstream is has_upstream, which _ready-tell asks: the board is in the project's repo and its
// main checkout has an upstream to pull it from.
func reconcileUpstream(c *call) bool {
	build := reconcile.BuildDeps{FM: frontmatter.Reader{ProjectDir: c.frame.project}, BoardInRepo: c.frame.boardInRepo, Repo: git.Repo{}, Err: c.stderr}
	return build.HasUpstream()
}
