package main

// pull_board.go is the _pull-board-repo entry, reconcile's fast-forward pull of the main checkout:
// bash's pull_board_repo (bin/lib/lifecycle.sh) runs it, so internal/boardpull's Pull and its key rules
// are the one copy of them. The Go of reconcile calls the same wiring in-process (reconcileArmsPull).

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/boardpull"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

const (
	// pullBoardName is the entry's name, and pullBoardFailed its exit for a pull that failed or stopped.
	pullBoardName   = "_pull-board-repo"
	pullBoardFailed = 1
	// pullBoardNetVar and pullBoardLocalVar set the bound, in seconds, of each git call of the pull: the
	// first is the fetch's, the one call that reaches origin, and the second every local call's.
	pullBoardNetVar   = "SWARM_PULL_WAIT"
	pullBoardLocalVar = "SWARM_PULL_LOCAL_WAIT"
	// The bounds with neither set. The local one is longer, since a kill mid-write can leave index.lock
	// and a half-updated main checkout.
	pullBoardNetBound   = 60 * time.Second
	pullBoardLocalBound = 600 * time.Second
	// pullBoardBlob is the git command the pull reads a file's old bytes with, to put the file back.
	pullBoardBlob = "cat-file"
	// pullBoardStopped is the why of a pull a signal ended after its last git call.
	pullBoardStopped = "a signal stopped it"
)

// pullBoardWhole is the form of a bound's setting: a whole number above 0.
var pullBoardWhole = regexp.MustCompile(`^[1-9][0-9]*$`)

func init() {
	register(pullBoardName, entry{needsFrame: true, run: pullBoardEntry})
}

// pullBoardEntry is `_pull-board-repo`: the pull, its reconcile: lines on stdout. One that fails or
// stops says why as its last stderr line, bare, for pull_board_repo to keep in PULL_WHY, and exits
// pullBoardFailed, or 128 plus the number of the TERM, HUP or INT that stopped it.
func pullBoardEntry(c *call) int {
	code, why := pullBoard(c)
	if code != 0 {
		_, _ = fmt.Fprintln(c.stderr, why)
	}
	return code
}

// pullBoard is boardpull.Pull over the frame's project and board: its exit code, and on any but 0 why,
// which it prints nowhere. A TERM, HUP or INT kills the git call under way and every later one fails, so
// the pull ends as a failed one does, each file it changed put back (pullBoardRepo). SIGPIPE is ignored
// from here on: a signal to the caller's group ends the bash that reads this stderr, and a write to it
// must not end the pull before every file is back.
func pullBoard(c *call) (code int, why string) {
	signalsIgnorePipe()
	code = refsStopped(func(stop context.Context) int {
		in, err := pullBoardIn(c, pullBoardRepo{git.Repo{Group: true, Stop: stop}})
		if err == nil {
			err = boardpull.Pull(in)
		}
		if err != nil {
			why = err.Error()
			return pullBoardFailed
		}
		return 0
	})
	if code != 0 && why == "" {
		why = pullBoardStopped
	}
	return code, why
}

// pullBoardIn wires Pull to repo and the call's frame, store and streams.
func pullBoardIn(c *call, repo iface.Repo) (boardpull.PullIn, error) {
	paths, err := c.frame.boardPaths()
	if err != nil {
		return boardpull.PullIn{}, err
	}
	local := pullBoardBound(pullBoardLocalVar, pullBoardLocalBound)
	keys := boardpull.Keys{Repo: repo, Store: c.store, Bound: local, Project: c.frame.project, Board: c.frame.board, Stderr: c.stderr}
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	return boardpull.PullIn{
		Repo: repo, Store: c.store, Stdout: c.stdout, Stderr: c.stderr,
		NetBound: pullBoardBound(pullBoardNetVar, pullBoardNetBound), LocalBound: local,
		Project: c.frame.project, BoardRel: c.frame.boardRel, BoardPaths: paths,
		KeysOnly: keys.KeysOnly,
		KeyMoves: func(path string, given bool) ([]boardpull.PullMove, error) {
			moves, err := keys.KeyMoves(path, given)
			out := make([]boardpull.PullMove, 0, len(moves))
			for _, m := range moves {
				out = append(out, boardpull.PullMove(m))
			}
			return out, err
		},
		KeysMeetBase: keys.KeysMeetBase, BoardStory: keys.BoardStory, OnBoard: merge.OnBoard,
		StateSet: c.pullBoardSet,
		Record: func(command, target, outcome string, fields ...string) {
			// A line that cannot be written fails no pull, as record_event's fails no command.
			_ = log.Append(clock.Real(), command, target, outcome, fields...)
		},
	}, nil
}

// pullBoardSet is state_set <item> <pairs>: the pairs in the item's state file, under the item's lock as
// _state-set takes it. A write that fails says why on stderr, as state_set's die does. refsStopped
// holds TERM, HUP and INT while it runs, so none cuts the write or leaves the lock held.
func (c *call) pullBoardSet(item string, pairs []frontmatter.Pair) error {
	wait, waitErr := stateLockWait()
	w := frontmatter.Writer{
		Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock:   c.stateLock(waitErr),
		Wait:   wait,
	}
	err := w.Set(item, pairs)
	if err != nil {
		c.stateCause(stateSetName, err)
		_, _ = fmt.Fprintln(c.stderr, "swarm: "+err.Error())
	}
	return err
}

// pullBoardBound is the bound name sets, read by boundEnv, or def when its value is no whole number
// above 0: a typo must not cut a local call short (pullBoardLocalBound says what that can leave).
func pullBoardBound(name string, def time.Duration) time.Duration {
	if !pullBoardWhole.MatchString(os.Getenv(name)) {
		return def
	}
	return boundEnv(name, def)
}

// pullBoardRepo is the pull's git: each call in a process group of its own, killed whole at its bound,
// and at stop's end too. A cat-file runs to its bound past stop: Pull puts each file back from one, and
// writes what it printed, so one cut short would leave the user's file empty.
type pullBoardRepo struct{ git.Repo }

// Run is the adapter's Run, with no Stop for a cat-file.
func (r pullBoardRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if len(call.Args) > 0 && call.Args[0] == pullBoardBlob {
		r.Stop = nil
	}
	return r.Repo.Run(call)
}
