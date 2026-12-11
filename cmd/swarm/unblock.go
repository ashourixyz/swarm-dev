package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/unblock"
	"github.com/redscaresu/swarm-dev/internal/unblockscan"
)

const (
	// unblockName is the entry's name, the command swarm.sh runs it for.
	unblockName = "unblock"
	// unblockStartable is the flag of the startable form, `unblock --startable <epic>|--backlog`.
	unblockStartable = "--startable"
	// unblockFailed is the exit of a run that failed or stopped, as bash's die exits.
	unblockFailed = 1
	// unblockWaitVar sets the bound of each git and gh call in whole seconds (bash's UNBLOCK_WAIT).
	unblockWaitVar = "SWARM_UNBLOCK_WAIT"
	// unblockWaitDefault is that bound with unblockWaitVar unset or empty.
	unblockWaitDefault = 60 * time.Second
	// unblockSecondsVar sets the walk's deadline in whole seconds (bash's UNBLOCK_SECONDS), for tests.
	unblockSecondsVar = "SWARM_UNBLOCK_SECONDS"
	// unblockSecondsDefault is that deadline with unblockSecondsVar unset or empty. A board of
	// hundreds of stories takes seconds; a read that hangs (a gh call) stops here.
	unblockSecondsDefault = 180
	// unblockStackOnClashKey is the setting ClashParent reads, and unblockOn its value that turns it on.
	unblockStackOnClashKey = "stack_on_clash"
	unblockOn              = "on"
	// unblockWallTick is how often, at most, the deadline's watch reads the wall clock, as bash's alarm
	// did, so a machine that slept past the deadline stops the walk within this long of waking.
	unblockWallTick = 5 * time.Second
	// unblockWorktreeSuffix is worktree_for's folder beside a repo, <repo>-wt/<slug>.
	unblockWorktreeSuffix = "-wt"
)

// The board's folders, keys and values that board_ready reads.
const (
	unblockEpicsDir     = "/epics/"
	unblockItemSuffix   = ".md"
	unblockKeyStatus    = "status"
	unblockKeyKind      = "kind"
	unblockKeyEpic      = "epic"
	unblockKeyRepo      = "repo"
	unblockStatusReady  = "ready"
	unblockStatusActive = "active"
	unblockNoEpic       = "-" // board_ready's epic column for a story with no epic
)

// The events.tsv words last_event skips: a pane's close, and the lead's hold lines.
const (
	unblockPaneClosed = "pane-closed"
	unblockLeadOpen   = "lead ("
	unblockLeadClose  = ")"
)

// unblockEpicArg is the startable form's <epic>: a plain slug.
var unblockEpicArg = regexp.MustCompile(`^[a-z0-9-]+$`)

func init() {
	// bin/swarm.sh's dispatch runs it for `swarm.sh unblock` (marker bin/ported/unblock); conductors
	// run `swarm.sh unblock --startable <epic>|--backlog` after each wait.
	register(unblockName, entry{needsFrame: true, run: unblockCmd})
}

// unblockCmd is the unblock entry: `unblock` marks ready each blocked story whose deps are finished,
// or that can start stacked on its open ones (unblock.Board's Unblock), and `unblock --startable
// <epic>|--backlog` then prints a startable: line for each ready story of that group whose build has
// not started (Startable). The walk runs under a deadline of unblockSecondsVar's seconds, else
// unblockSecondsDefault: past it, each gh and git call is cut (unblockDeadlineRepo), no state write
// begins, and it exits unblockFailed with `unblock: stopped after <N>s at <what it was reading>`, once
// any state write it was in has ended, even when the walk ended with no error. A TERM, HUP or INT
// that comes during a state write is held until the write ends, and then stops it the same way,
// `unblock: stopped by <signal> at <what>`; one at any other time ends it as Go's default does.
// A bad argument, a bad unblockSecondsVar or unblockWaitVar, a read or a write that fails each exit
// unblockFailed with one line, as bash's die did.
func unblockCmd(c *call) int {
	want, msg := unblockArgs(c.args)
	if msg != "" {
		return c.die(unblockFailed, msg)
	}
	secs, err := unblockSeconds()
	if err != nil {
		return c.die(unblockFailed, "unblock: "+err.Error())
	}
	b, err := c.unblockBoard()
	if err != nil {
		return c.die(unblockFailed, "unblock: "+err.Error())
	}
	ctx, cancel := unblockDeadline(secs)
	defer cancel()
	at := ""
	b.Ctx, b.At = ctx, func(what string) { at = what }
	b.Repo = unblockDeadlineRepo{Repo: b.Repo, ctx: ctx}
	if want == "" {
		err = b.Unblock()
	} else {
		err = b.Startable(want)
	}
	var sig unblockSignalled
	if errors.As(err, &sig) {
		return c.die(unblockFailed, "unblock: stopped by "+sig.name+" at "+at)
	}
	// Past the deadline even a walk that ended with no error stops: a read the deadline cut, such as
	// the scan's history read, may have left out a story it should have readied.
	if errors.Is(err, unblock.ErrStopped) || ctx.Err() != nil {
		return c.die(unblockFailed, "unblock: stopped after "+strconv.Itoa(secs)+"s at "+at)
	}
	if err != nil {
		return c.die(unblockFailed, err.Error())
	}
	return 0
}

// unblockDeadline is the walk's context: done once secs have passed on the wall clock. Go's timers
// run on the monotonic clock, which on macOS stops while the machine sleeps, so a watch reads the
// wall clock every unblockWallTick, at most, and cancels it once the deadline is past, as bash's alarm
// read time() every 5 seconds. Its deadline carries no monotonic reading, so unblockDeadlineRepo's
// cut is by the wall clock too.
func unblockDeadline(secs int) (context.Context, context.CancelFunc) {
	at := clock.Real().Round(0).Add(time.Duration(secs) * time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), at)
	go func() {
		for ctx.Err() == nil {
			left := at.Sub(clock.Real().Round(0))
			if left <= 0 {
				cancel()
				return
			}
			clock.Sleep(min(left, unblockWallTick))
		}
	}()
	return ctx, cancel
}

// unblockSignalled is the walk's error when TERM, HUP or INT came during a state write (holdStops):
// the write ended, and the walk stops there, naming the signal.
type unblockSignalled struct{ name string }

func (e unblockSignalled) Error() string { return "unblock: stopped by " + e.name }

// unblockDeadlineRepo is the walk's Repo: each git run's bound is cut to what is left of ctx's
// deadline, so no git call of the walk (the scan's history read, the base read, open_pr's and
// build_exists') runs past it, as bash's alarm killed the walk's whole group. One begun at or past the
// deadline gets the least bound, so it ends at once and reads as failed.
type unblockDeadlineRepo struct {
	iface.Repo
	ctx context.Context
}

// Run is Repo.Run with the bound cut to the deadline.
func (r unblockDeadlineRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if d, ok := r.ctx.Deadline(); ok {
		left := d.Sub(clock.Real())
		if left < time.Nanosecond {
			left = time.Nanosecond
		}
		if left < call.Bound {
			call.Bound = left
		}
	}
	return r.Repo.Run(call)
}

// unblockArgs checks the arguments as bash's dispatch arm did: none, or a first one that is empty,
// is unblock; --startable takes one <epic> or --backlog. It gives the startable form's group, "" for
// a plain unblock, or the line a bad call dies with.
func unblockArgs(args []string) (want, msg string) {
	if len(args) == 0 {
		return "", ""
	}
	if args[0] == unblockStartable {
		if len(args) != 2 || (args[1] != unblock.Backlog && !unblockEpicArg.MatchString(args[1])) {
			return "", "unblock: " + unblockStartable + " takes <epic> or " + unblock.Backlog
		}
		return args[1], ""
	}
	if args[0] != "" {
		return "", "unblock: unknown argument '" + args[0] + "'"
	}
	return "", ""
}

// unblockSeconds is the walk's deadline in seconds: unblockSecondsVar's whole number, up to
// maxWaitSeconds, or unblockSecondsDefault when it is unset or empty.
func unblockSeconds() (int, error) {
	v := os.Getenv(unblockSecondsVar)
	if v == "" {
		return unblockSecondsDefault, nil
	}
	s, ok := wholeNumber(v, maxWaitSeconds)
	if !ok {
		return 0, fmt.Errorf("%s is a whole number of seconds up to %d, not '%s'", unblockSecondsVar, maxWaitSeconds, v)
	}
	return s, nil
}

// unblockWait is each git and gh call's bound: unblockWaitVar's whole seconds, up to maxWaitSeconds,
// or unblockWaitDefault when it is unset or empty.
func unblockWait() (time.Duration, error) {
	v := os.Getenv(unblockWaitVar)
	if v == "" {
		return unblockWaitDefault, nil
	}
	s, ok := wholeNumber(v, maxWaitSeconds)
	if !ok || s == 0 {
		return 0, fmt.Errorf("%s is a whole number of seconds from 1 up to %d, not '%s'", unblockWaitVar, maxWaitSeconds, v)
	}
	return time.Duration(s) * time.Second, nil
}

// unblockBoard is unblock.Board over the frame: its board, project and settings, git and gh from
// PATH bounded by unblockWait, the lines on stdout and the events in the project's events.tsv. Set
// writes through frontmatter.Writer under the item's lock, as _state-set does, with the stop signals
// held while it runs (holdStops); board_ready, last_event and worktree_for are this file's. It has no
// Ctx, so only the entry's walk has a deadline. Its error is a bad unblockWaitVar.
func (c *call) unblockBoard() (unblock.Board, error) {
	wait, err := unblockWait()
	if err != nil {
		return unblock.Board{}, err
	}
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	lockWait, lockErr := stateLockWait()
	// The item lock's holder file names the command, as state_set handed bash's CALL_LINE over.
	holder := strings.Join(append([]string{unblockName}, c.args...), " ")
	w := frontmatter.Writer{Reader: r, Lock: c.stateLockAs(lockErr, holder), Wait: lockWait}
	reposDir := c.frame.setting(reposDirKey)
	return unblock.Board{
		Reader:       r,
		Repo:         git.Repo{},
		Host:         gh.Host{},
		ReposDir:     reposDir,
		Branches:     c.frame.setting(baseBranchesKey),
		StackOnClash: c.frame.setting(unblockStackOnClashKey) == unblockOn,
		Wait:         wait,
		Out:          c.stdout,
		Events:       events.New(c.store, c.frame.project, c.frame.home, c.stderr),
		Now:          clock.Real,
		Set: func(story string, pairs ...string) error {
			var err error
			if sig := holdStops(func() { err = w.Set(story, statePairs(pairs)) }); sig != nil {
				return unblockSignalled{name: stopName(sig)}
			}
			if err != nil {
				c.stateCause(unblockName, err)
			}
			return err
		},
		WorktreeFor: unblockWorktreeFor,
		BoardReady:  func() ([]unblock.Ready, error) { return c.unblockReady(r, reposDir) },
		LastEvent:   c.unblockLastEvent(),
	}, nil
}

// unblockWorktreeFor is worktree_for <repo-dir> <slug>: `$(dirname <dir>)/$(basename <dir>)-wt/<slug>`.
func unblockWorktreeFor(dir, slug string) string {
	if d := strings.TrimRight(dir, "/"); d != "" {
		dir = d
	}
	return filepath.Dir(dir) + "/" + filepath.Base(dir) + unblockWorktreeSuffix + "/" + slug
}

// unblockReady is board_ready: in board order, each story next would build (buildable_story: ready,
// of a kind an agent builds, with no epic or an active one) whose build has not started
// (one_off_started: its repo is found and its worktree is there). A read that fails is its error.
func (c *call) unblockReady(r frontmatter.Reader, reposDir string) ([]unblock.Ready, error) {
	o, err := unblockscan.NewOpener(unblockscan.Board{Reader: r})
	if err != nil {
		return nil, err
	}
	var ready []unblock.Ready
	for _, f := range o.Stories() {
		ok, epic, err := c.unblockBuildable(o, r, f)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		slug := strings.TrimSuffix(filepath.Base(f), unblockItemSuffix)
		repo, err := o.FM(f, unblockKeyRepo)
		if err != nil {
			return nil, err
		}
		if src, err := base.RepoDir(c.store, r.ProjectDir, reposDir, repo); err == nil {
			if info, err := c.store.Stat(unblockWorktreeFor(src, slug)); err == nil && info.IsDir() {
				continue
			}
		}
		if epic == "" {
			epic = unblockNoEpic
		}
		ready = append(ready, unblock.Ready{Slug: slug, Epic: epic})
	}
	return ready, nil
}

// unblockBuildable is buildable_story <story>, with the story's epic: true when it is ready, of a
// kind an agent builds, and has no epic or one whose file is there and active.
func (c *call) unblockBuildable(o *unblockscan.Opener, r frontmatter.Reader, f string) (bool, string, error) {
	status, err := o.FM(f, unblockKeyStatus)
	if err != nil || status != unblockStatusReady {
		return false, "", err
	}
	kind, err := o.FM(f, unblockKeyKind)
	if err != nil || !slices.Contains(stalls.AgentKinds, kind) {
		return false, "", err
	}
	epic, err := o.FM(f, unblockKeyEpic)
	if err != nil || epic == "" {
		return err == nil, "", err
	}
	ef := r.Board + unblockEpicsDir + epic + unblockItemSuffix
	if !c.store.IsFile(ef) {
		return false, "", nil
	}
	es, err := o.FM(ef, unblockKeyStatus)
	return err == nil && es == unblockStatusActive, epic, err
}

// unblockLastEvent is last_event <slug> over the project's events.tsv, read once at the first call:
// the command and outcome, tab-separated and the outcome without its tail, of the slug's last line
// that is not a pane-closed one or the lead's hold (lead (<why>) or released). An events.tsv that
// cannot be read has no last event, as awk's 2>/dev/null || true gives none.
func (c *call) unblockLastEvent() func(slug string) (string, error) {
	var data []byte
	read := false
	return func(slug string) (string, error) {
		if !read {
			read = true
			data, _ = c.store.ReadFile(c.frame.project + "/" + events.LogFile)
		}
		return unblockLast(data, slug), nil
	}
}

// unblockLast is last_event's awk over events.tsv's bytes for one slug.
func unblockLast(data []byte, slug string) string {
	last := ""
	for _, l := range strings.Split(string(data), "\n") {
		row := strings.Split(l, "\t")
		if len(row) < 3 || row[2] != slug || row[1] == unblockPaneClosed {
			continue
		}
		out := eventsoutcome.Outcome(row)
		if row[1] == hold.Command && (out == hold.Released || unblockLeadHold(out)) {
			continue
		}
		last = row[1] + "\t" + out
	}
	return last
}

// unblockLeadHold reports whether an outcome is the lead's hold, lead (<why>), as awk's /^lead \(.*\)$/.
func unblockLeadHold(out string) bool {
	return len(out) >= len(unblockLeadOpen)+len(unblockLeadClose) &&
		strings.HasPrefix(out, unblockLeadOpen) && strings.HasSuffix(out, unblockLeadClose)
}
