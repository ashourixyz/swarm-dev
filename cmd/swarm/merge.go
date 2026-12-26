package main

// merge.go is the binary's merge, which bash's merge_pr (bin/lib/merge.sh) was: internal/merge's Run,
// its steps filled from this epic's internal/merge Go and the wiring files merge_reads.go,
// merge_board_reads.go, merge_after_steps.go and protected_record.go, each a field assigned or one
// closure (merge_front.go, merge_checks.go, merge_branch.go and merge_tail.go). No rule is written
// here. TERM, HUP and INT are caught by signalsMergeCatch (signals.go), which frees the lock as merge's EXIT traps did.

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// mergeName is the entry's name, and the command each of its events.tsv lines names.
const mergeName = "merge"

// mergeAdminKey is the merge_admin setting: on merges with --admin, past ci_gate admin's check.
const mergeAdminKey = "merge_admin"

// The numbers bin/lib/merge.sh held for merge_pr, each beside the SWARM_ name a test sets in its place
// (an empty value is unset, as bash's ${name:-default} reads it). The poll and its most are scaled
// (clock.Scaled) unless set; the rest are taken as given.
const (
	mergeCISecondsVar  = "SWARM_MERGE_CI_SECONDS"   // MERGE_CI_SECONDS: the wait for CI on the merge commit
	mergePollVar       = "SWARM_MERGE_POLL"         // MERGE_POLL: between reads of that CI, and the lock's looks
	mergePoll          = 20                         // MERGE_POLL
	mergePollMaxVar    = "SWARM_MERGE_POLL_MAX"     // MERGE_POLL_MAX: the most seconds between ci_gate main's reads
	mergePollMax       = 120                        // MERGE_POLL_MAX
	mergeGraceVar      = "SWARM_MERGE_CI_GRACE"     // MERGE_CI_GRACE: how long checks get to appear
	mergeGrace         = "60"                       // MERGE_CI_GRACE
	mergeReadWaitVar   = "SWARM_MERGE_READ_WAIT"    // MERGE_READ_WAIT: between reads of the PR after a merge
	mergeReadWait      = "3"                        // MERGE_READ_WAIT
	mergeMovedWaitVar  = "SWARM_BASE_MOVED_WAIT"    // BASE_MOVED_WAIT: each compare and contents read
	mergeMovedWait     = "60"                       // BASE_MOVED_WAIT
	mergeLockWaitVar   = "SWARM_MERGE_LOCK_WAIT"    // MERGE_LOCK_WAIT: the wait on another merge's lock
	mergeLockPidless   = "SWARM_MERGE_LOCK_PIDLESS" // MERGE_LOCK_PIDLESS: a lock with no pid this old is stale
	mergePullWait      = 120 * time.Second          // PULL_FORWARD_WAIT: the fetch into a builder's worktree, and its tell
	mergeHerdrEnv      = "HERDR_ENV"                // inside herdr when 1
	mergeHerdrOn       = "1"                        // HERDR_ENV inside herdr
	mergeReleaseWait   = "SWARM_RELEASE_WAIT"       // the release's confirmation wait, as given
	mergeUpgradeWait   = "SWARM_UPGRADE_START_WAIT" // the upgrade's start wait, as given
	mergeGhCacheFresh2 = "GH_FRESH"                 // the fresh run release_reader also read
)

// What bin/swarm.sh's dispatch hands merge's release upgrade, as bash's release_upgrade read it: the
// plugin's install (plugin_id), upgrade_path's PATH, and 1 or empty for [[ -t 0 ]] and [[ -t 2 ]],
// which no Go file may ask.
const (
	mergeEnvPlugin   = "SWARMDEV_PLUGIN"
	mergeEnvMarket   = "SWARMDEV_MARKETPLACE"
	mergeEnvCached   = "SWARMDEV_PLUGIN_CACHED"
	mergeEnvPath     = "SWARMDEV_UPGRADE_PATH"
	mergeEnvStdinTTY = "SWARMDEV_STDIN_TTY"
	mergeEnvErrTTY   = "SWARMDEV_STDERR_TTY"
)

// mergeHost is the gh merge's own reads go through, as bash ran gh: from PATH, ended with its context.
var mergeHost = gh.Host{}

func init() {
	register(mergeName, entry{needsFrame: true, run: mergeCmd})
}

// mergeRun is one merge: the call, the steps' shared reads, and the PR's facts the steps share, which
// merge_pr held in its locals. The lock is the one this run holds, "" for none.
type mergeRun struct {
	c     *call
	catch *signalsMerge
	log   *events.Appender
	reads mergeReads
	after mergeAfterSteps
	board *mergeBoardReads
	wait  merge.Waiter
	pid   int // this process: the lock's
	ppid  int // the swarm.sh that runs this binary (bash's $$): the claim's, and the pid a retired agent's pane waits for

	a        merge.RouteArgs
	pr       merge.RoutePR
	since    string
	head     string // the head to merge: the pinned head, then the rounds' newest
	target   string
	asked    string // the field --asked-file's words go in on each merge line, "" for none
	item     string // the item in review's file (merge_pr's f), "" for none
	unlisted bool   // an --asked-file run merges a PR no story or epic lists, so there is no item
	epic     string // the story's epic for its note, - for none, "" for an epic or another route
	files    string // the files --board and --release read
	branch   string // the PR's branch on the story route
	guard    merge.GuardFiles
	lifted   merge.HoldLifted
	method   string
	queued   bool
	ready    string
	rel      release.CheckOut
	queue    merge.QueueEnqueueOut
	lockMu   sync.Mutex
	lockPath string

	ciSeconds, poll, pollMax, grace string
	readWait                        string
	movedWait                       string
}

// mergeCmd is `merge [--board|--lead|--release [--upgrade]|--asked-file <file>] [--head <sha>] <pr-url>`:
// merge.Run over the frame, its die line said through the frame's die file and its exit the run's. A
// TERM, HUP or INT frees the lock and exits 128 plus its number, but in the merge queue's wait, which
// stops the PR first and refuses as merge_fail did.
func mergeCmd(c *call) int {
	m := newMergeRun(c)
	ctx, catch, stop := signalsMergeCatch(context.Background(), m.freeLock, os.Exit)
	defer stop()
	m.catch, c.ctx = catch, ctx
	code, die := merge.Run(ctx, c.args, m.steps())
	m.freeLock()
	if die == "" || catch.Quiet() {
		return code
	}
	return c.die(code, die)
}

// newMergeRun is the run over c, its settings and numbers read once. merge's command line is
// SWARM_CALL_LINE for each step that names it, as bash handed CALL_LINE on; the gh cache release_reader
// exported is exported for the release reads run in process.
func newMergeRun(c *call) *mergeRun {
	line := strings.Join(append([]string{mergeName}, c.args...), " ")
	_ = os.Setenv(stateCallLineVar, line)
	_ = os.Setenv(nextGhCache, c.frame.ghCache)
	_ = os.Setenv(nextGhFresh, mergeOr(os.Getenv(nextGhFresh), os.Getenv(mergeGhCacheFresh2)))
	ci := os.Getenv(mergeCISecondsVar)
	if ci == "" {
		if n, err := c.frame.mergeCISeconds(); err == nil {
			ci = strconv.Itoa(n)
		}
	}
	return &mergeRun{
		c: c, log: events.New(c.store, c.frame.project, c.frame.home, c.stderr), reads: mergeReadsFor(c),
		after: mergeAfterSteps{c: c}, pid: os.Getpid(), ppid: os.Getppid(), since: mergeWaiterNoStart,
		wait: merge.Waiter{Store: c.store, Host: mergeHost, Now: clock.Real, Pause: clock.Sleep,
			Dir: c.frame.project + "/" + mergeWaiterDir, Limit: mergeWaiterLimit()},
		ciSeconds: ci, poll: mergeScaled(mergePollVar, mergePoll), pollMax: mergeScaled(mergePollMaxVar, mergePollMax),
		grace: mergeOr(os.Getenv(mergeGraceVar), mergeGrace), readWait: mergeOr(os.Getenv(mergeReadWaitVar), mergeReadWait),
		movedWait: mergeOr(os.Getenv(mergeMovedWaitVar), mergeMovedWait),
	}
}

// steps is merge.Run's steps over the run.
func (m *mergeRun) steps() merge.RunSteps {
	f := m.c.frame
	return merge.RunSteps{
		Merge: f.setting(mergeKey), MergeAdmin: f.setting(mergeAdminKey), Asked: func() bool { return m.a.Asked != "" },
		Record: m.record, ReleaseClaim: m.releaseClaim, FreeLock: m.freeLock,
		Parse: m.releaseFreeze, Start: m.start, MoneyHold: m.moneyHold, Item: m.itemStep,
		ReleaseCheck: func(context.Context) string { return m.releaseCheck(false, m.head) },
		CostsNote:    func(context.Context) { m.lifted.Note(m.target, m.holdOut()) },
		PullForward:  m.pullFirst, HeadCheck: m.headCheck, AskedPlugin: m.askedPlugin, StoryFiles: m.storyFiles, EpicGuard: m.epicGuard,
		DroppedHold: func(ctx context.Context) (string, string, string) {
			why, hold := m.droppedHold(ctx, m.head)
			return "", why, hold
		},
		Grant: m.grant, BoardCosts: m.boardCosts,
		Methods: func(ctx context.Context) (string, int) {
			out, code := m.gate(ctx, "methods", m.a.Repo)
			m.method = out
			return out, code
		},
		AdminCheck: func(ctx context.Context, method string) (string, int) {
			return m.gate(ctx, "admin", m.a.Repo, m.pr.Base, m.head, method)
		},
		QueueRead: func(ctx context.Context) (string, int) {
			out, code := m.gate(ctx, "queue", m.a.Repo, m.pr.Base, m.readWait)
			m.queued = code == 0 && out == mergeQueueYes
			return out, code
		},
		BoardReady:   m.boardReady,
		MinorNote:    m.minorNote,
		PortUnlisted: m.portUnlisted,
		Draft:        m.draft,
		Queue:        m.queueBranch,
		Direct:       m.direct,
		Landed:       m.landed,
		Wait:         m.waitBase,
		StoryTail:    m.storyTail,
		RouteTail:    m.routeTail,
	}
}

// mergeQueueYes is ci_gate queue's answer for a base with a merge queue.
const mergeQueueYes = "yes"

// record is record_event, nothing once a signal has made the run quiet: a log that cannot be written
// fails nothing. A merge line ends in the --asked-file field once the words were read, never its outcome.
func (m *mergeRun) record(command, target, outcome string, fields ...string) {
	if m.catch.Quiet() {
		return
	}
	if command == mergeName && m.asked != "" {
		fields = append(slices.Clip(fields), m.asked)
	}
	_ = m.log.Append(clock.Real(), command, target, outcome, fields...)
}

// recordFields is record_event given its fields in one list: command, target, outcome, then key=value.
func (m *mergeRun) recordFields(fields ...string) {
	fields = append(fields, "", "", "")
	m.record(fields[0], fields[1], fields[2], fields[3:len(fields)-3]...)
}

// say prints a line on stdout, as echo does; warn on stderr.
func (m *mergeRun) say(line string)  { _, _ = fmt.Fprintln(m.c.stdout, line) }
func (m *mergeRun) warn(line string) { _, _ = fmt.Fprintln(m.c.stderr, line) }

// holdOut is the holds' streams and recorder.
func (m *mergeRun) holdOut() merge.HoldOut {
	return merge.HoldOut{Say: m.say, Warn: m.warn, Record: m.recordFields}
}

// gate is $(ci_gate <args>) in process under ctx: its stdout, trailing newlines off, and its exit.
func (m *mergeRun) gate(ctx context.Context, args ...string) (string, int) {
	return merge.AfterGate(m.gateDeps(ctx))(args, false)
}

// gateDeps is ci_gate's Deps over ctx, which the catch ends with the signal's name as its cause.
func (m *mergeRun) gateDeps(ctx context.Context) merge.Deps {
	d := ciGateDeps(m.c)
	d.Context = ctx
	return d
}

// releaseClaim is merge_release: the claim let go of, as the merge ends; a release that fails leaves a
// claim whose pid no longer runs, which the next merge takes over.
func (m *mergeRun) releaseClaim() {
	n, err := strconv.Atoi(m.a.N)
	if err != nil {
		return
	}
	_ = m.wait.WaiterRelease(merge.WaiterPR{Repo: m.a.Repo, N: n, Pid: m.ppid})
}

// holdLock keeps path as the lock this run holds; freeLock frees it, as bash's EXIT trap did.
func (m *mergeRun) holdLock(path string) {
	m.lockMu.Lock()
	defer m.lockMu.Unlock()
	m.lockPath = path
}

func (m *mergeRun) freeLock() {
	m.lockMu.Lock()
	defer m.lockMu.Unlock()
	merge.FreeMergeLock(merge.Deps{Store: m.c.store}, m.lockPath)
	m.lockPath = ""
}

// free frees the lock a step names, as bash's rm -rf did.
func (m *mergeRun) free(path string) {
	m.lockMu.Lock()
	defer m.lockMu.Unlock()
	merge.FreeMergeLock(merge.Deps{Store: m.c.store}, path)
	if path == m.lockPath {
		m.lockPath = ""
	}
}

// mergeOr is v, or def when v is empty, as ${v:-def}.
func mergeOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// mergeScaled is the named setting as given, or secs scaled as bash's scaled prints it ("%.3f").
func mergeScaled(name string, secs int) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	d, err := clock.Scaled(float64(secs))
	if err != nil {
		return strconv.Itoa(secs)
	}
	return strconv.FormatFloat(d.Seconds(), 'f', 3, 64)
}

// mergeWhole is the named setting as whole seconds, or def when it is unset or no whole number.
func mergeWhole(name string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil && n >= 0 {
		return n
	}
	return def
}

// mergeSeconds is s whole seconds as a duration, at least one, as within floors them; 0 for s that is
// no number.
func mergeSeconds(s string) time.Duration {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0
	}
	return time.Duration(f * float64(time.Second))
}
