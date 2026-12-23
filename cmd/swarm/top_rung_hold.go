package main

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/ladder"
	"github.com/redscaresu/swarm-dev/internal/leadblock"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

const (
	// topRungHoldName is the entry's name, and the command the item lock's holder file names.
	topRungHoldName = "_top-rung-hold"
	// topRungHoldArgs is how many arguments it takes: <slug> <findings> <round>.
	topRungHoldArgs = 3
	// topRungHoldFailed is the exit when nothing was held or the hold died, as top_rung_hold's 1.
	topRungHoldFailed = 1
	// topRungHoldUsage starts the line a call with the wrong arguments prints.
	topRungHoldUsage = topRungHoldName + " takes <slug> <findings> <round>, none empty"
)

func init() {
	// tell's findings rounds call topRungHoldRun in-process (tellRules.TopRungHold); bin/swarm.sh's
	// dispatch runs the entry by hand (marker bin/ported/_top-rung-hold), and bin/readonly/_top-rung-hold
	// keeps it out of events.tsv, as the arm it replaced was.
	register(topRungHoldName, entry{needsFrame: true, run: topRungHoldCmd})
}

// topRungHoldCmd is the _top-rung-hold entry, `swarm.sh _top-rung-hold <slug> <findings> <round>`, which
// was bash's top_rung_hold: topRungHoldRun, exiting 0 when held and topRungHoldFailed when not, with
// the die's line when it died. Other than three arguments, or one empty, exits exitUsage with one line.
func topRungHoldCmd(c *call) int {
	if len(c.args) != topRungHoldArgs || c.args[0] == "" || c.args[1] == "" || c.args[2] == "" {
		return c.die(exitUsage, topRungHoldUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	held, err := topRungHoldRun(c, c.args[0], c.args[1], c.args[2])
	if err != nil {
		return c.die(topRungHoldFailed, err.Error())
	}
	if !held {
		return topRungHoldFailed
	}
	return 0
}

// topRungHoldRun is leadblock.Hold over the frame: its board and project, set_fm's Sets (SET_FM_KEYS
// checked, under the item's lock, whose holder file names `_top-rung-hold <slug> <findings> <round>`, as
// the bash arm's CALL_LINE did), this process's pid on the step lock, stepup.Story as _step-up-story runs
// it, the builder's model from the frame's agents.tsv (an agents.tsv that cannot be read holds none),
// review.Round over its events.tsv, and events.tsv's held and review-finished lines. Each write runs
// under topRungHoldGuard. A frame AGENT_NAME_MAX that is no whole number, or a store that cannot say
// whether two paths are one file, is an error before anything is taken.
func topRungHoldRun(c *call, slug, findings, round string) (bool, error) {
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return false, errors.New(topRungHoldName + ": the frame's AGENT_NAME_MAX is " + strconv.Quote(c.frame.agentNameMax) + ", not a whole number")
	}
	same, ok := c.store.(iface.SameStore)
	if !ok {
		return false, errors.New(topRungHoldName + ": the store cannot say whether two paths are one file (iface.SameStore)")
	}
	wait, waitErr := stateLockWait()
	fm := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	holder := strings.Join([]string{topRungHoldName, slug, findings, round}, " ")
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	return leadblock.Hold(leadblock.TopRungDeps{
		W:   frontmatter.Writer{Reader: fm, Lock: c.stateLockAs(waitErr, holder), Wait: wait, CheckKeys: true},
		Pid: os.Getpid(),
		Story: func(slug string) (stepup.StoryBuild, error) {
			return stepup.Story(stepup.StoryDeps{FM: fm, ReposDir: c.frame.setting(reposDirKey), Kinds: c.frame.agentKinds,
				EventsLog: c.frame.eventsLog, HoldExit: holdFailed, Repo: git.Repo{}, Host: gh.Host{Group: true}, Stderr: c.stderr}, slug)
		},
		Model: func(slug string) string {
			data, _ := c.store.ReadFile(c.frame.agentsLog)
			return ladder.BuilderModel(string(data), slug, limit)
		},
		Same: same.SameFile,
		Log: func(command, target, outcome string, fields ...string) {
			_ = log.Append(clock.Real(), command, target, outcome, fields...)
		},
		Round:  func(slug string) int { return review.Round(c.store, c.frame.eventsLog, slug) },
		Guard:  topRungHoldGuard,
		Stderr: c.stderr,
	}, slug, findings, round)
}

// topRungHoldGuard runs write with TERM, HUP and INT held (holdStops), as the _lead-block and
// _state-set entries held them through their writes in their own processes, so none leaves kind: lead
// without escalated_from: or the item's lock held. One that came then ends this process once the write
// is done, with 128+N and nothing more written, as bash's shell died once that write's process
// returned; the step lock is left naming this pid, which the next take finds gone and takes over.
func topRungHoldGuard(write func()) {
	sig := holdStops(write)
	for _, s := range stops {
		if s.sig == sig {
			os.Exit(signalsExitBase + int(s.sig))
		}
	}
}
