package main

// fix_main.go runs internal/fixmain over the project: the fix-main story a red main gets, its clear once
// CI shows it fixed, and wait --lead's _fix-main run. newFixMain is the one place its deps are built, and
// every taker of a base's fix-main lock goes through it, so they all take the lock by one protocol
// (stateLockAs). bash's fix_main, clear_red_main, green_mains and fix_unstarted (bin/lib/merge.sh) are
// one binary_run line each over the entries here.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

const (
	fixMainRunName       = "_fix-main"
	fixMainGreenName     = "_green-mains"
	fixMainStoryName     = "_fix-main-story"
	fixMainClearName     = "_clear-red-main"
	fixMainUnstartedName = "_fix-unstarted"

	// fixMainTargetFlag, first, names the story or PR merge merged (MERGE_TARGET).
	fixMainTargetFlag = "--target"
	// fixMainOwnRepo is the board's name for the project's own repo.
	fixMainOwnRepo = "."

	// fixMainPollVar is the seconds between two reads of a failed run's status, for tests, and
	// fixMainLogWaitVar the whole seconds the log reads of one red main share.
	fixMainPollVar    = "SWARM_MERGE_POLL"
	fixMainLogWaitVar = "SWARM_FIX_MAIN_LOG_SECONDS"

	// The waits bin/lib/merge.sh's constants of the same names give its own readers: keep them in step.
	fixMainLogWait  = 600 * time.Second // FIX_MAIN_LOG_SECONDS
	fixMainHeadWait = 30 * time.Second  // BASE_HEAD_WAIT
	fixMainCIWait   = 60 * time.Second  // BASE_CI_WAIT

	fixMainFailed = 1 // a run that failed, as bash's die exits
	fixMainNo     = 1 // _fix-unstarted's no
)

// How many arguments each entry takes; _fix-main-story's are counted after its flag.
const (
	fixMainRunArgs       = 3
	fixMainStoryMinArgs  = 4
	fixMainStoryMaxArgs  = 5
	fixMainClearArgs     = 3
	fixMainUnstartedArgs = 1
)

// fixMainSHA is a whole commit sha: its start names the story's file.
var fixMainSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

func init() {
	register(fixMainRunName, entry{needsFrame: true, run: fixMainRun})
	register(fixMainGreenName, entry{needsFrame: true, run: fixMainGreen})
	register(fixMainStoryName, entry{needsFrame: true, run: fixMainStory})
	register(fixMainClearName, entry{needsFrame: true, run: fixMainClear})
	register(fixMainUnstartedName, entry{needsFrame: true, run: fixMainUnstarted})
}

// fixMain is internal/fixmain's rules over one project.
type fixMain struct {
	// Clear clears a red main and runs _fix-main; its Write names no merge.
	fixmain.Clear
	reds  fixmain.Reds
	write func(fixmain.WriteRed) error
}

// newFixMain is the fix-main rules over c's frame, store and streams. The end of stop kills each gh and
// git read in flight, its process group with it, and from then on the lock is refused, so a red whose
// reads a signal cut is never written or cleared; a run that holds the lock already goes on to the end,
// so it leaves no half-written story. command is what the lock's holder file names when no
// stateCallLineVar does.
func newFixMain(c *call, stop context.Context, command string) (fixMain, error) {
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return fixMain{}, err
	}
	paths, err := c.frame.boardPaths()
	if err != nil {
		return fixMain{}, err
	}
	repo, host := refsRepo(stop), watchHost{host: gh.Host{Group: true}, ctx: stop}
	// The git of the info/exclude read and of a story's move off the board: both are local and bounded, and one
	// that stop cut would say git had failed, or leave a fix half retired under the lock.
	local := refsRepo(context.Background())
	if line := os.Getenv(stateCallLineVar); line != "" {
		command = line
	}
	lockWait, waitErr := stateLockWait()
	lock := fixMainLock(stop, c.stateLockAs(waitErr, command))
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	// As record_event: a line that cannot be written fails nothing.
	record := func(command, target, outcome string) { _ = log.Append(clock.Real(), command, target, outcome) }
	move := c.stateDropMove(local)

	reds := fixmain.Reds{
		Items: frontmatter.Writer{Reader: w.reader}, Move: move, Events: c.frame.eventsLog,
		Repo: repo, Host: host, RefWait: refsWait(),
		Buildable: w.ready().BuildableStory, Started: w.ready().OneOffStarted,
		Fetch: func(branch string) {
			base.Refs{Repo: repo, Dir: c.frame.project}.FetchBranch(branch, refsReads(c, stop))
		},
		Record: record,
	}
	logs := fixmain.Logs{Host: host, Now: clock.Real, Sleep: fixMainSleep(stop), Poll: os.Getenv(fixMainPollVar)}
	_, gitErr := c.store.Stat(c.frame.project + tidyCmdGitDir)
	write := func(red fixmain.WriteRed) error {
		logWait, err := fixMainLogSeconds()
		if err != nil {
			return err
		}
		return fixmain.Write(fixmain.WriteDeps{
			Items: w.reader, ProjectIsGit: gitErr == nil, BoardInRepo: c.frame.boardInRepo, Events: c.frame.eventsLog,
			Repo: local, RefWait: refsWait(), Now: clock.Real, LogWait: logWait, Lock: lock, LockWait: lockWait,
			Stdout: c.stdout, Record: record,
			RunFailLines: logs.RunFailLines, KeyReds: reds.KeyReds, FixAncestry: reds.FixAncestry,
			FixOpen: reds.FixOpen, FixMovable: reds.FixMovable, RetireFixes: reds.RetireFixes,
			Delete: func(file string) error { _, err := reds.Items.DeleteItem(file, move); return err },
			Origin: func() (string, bool) { return fixMainOrigin(c, stop) },
		}, red)
	}
	return fixMain{reds: reds, write: write, Clear: fixmain.Clear{
		Host: host, Gate: ciGateDeps(c), Store: c.store, Project: c.frame.project, BoardPaths: strings.Join(paths, "\n"),
		HeadWait: fixMainHeadWait, CIWait: fixMainCIWait, LockWait: lockWait, Lock: lock,
		RedMains: reds.RedMains, Retire: reds.RetireFixes, Record: record, Stdout: c.stdout,
		Nwo: func(name string) (string, int) { return fixMainNwo(c, host, repo, name) },
		Write: func(nwo, sha, base, checks, name string) error {
			return write(fixmain.WriteRed{Repo: nwo, SHA: sha, Base: base, Checks: checks, FixRepo: name})
		},
	}}, nil
}

// fixMainLock is take, refused once stop has ended, before it or while it waited.
func fixMainLock(stop context.Context, take frontmatter.Lock) frontmatter.Lock {
	return func(path string, wait time.Duration) (func() error, error) {
		if stop.Err() != nil {
			return nil, context.Cause(stop)
		}
		unlock, err := take(path, wait)
		if err != nil || stop.Err() == nil {
			return unlock, err
		}
		return nil, errors.Join(context.Cause(stop), unlock())
	}
}

// fixMainSleep is a sleep that stop's end cuts short.
func fixMainSleep(stop context.Context) func(time.Duration) {
	return func(d time.Duration) {
		ctx, cancel := context.WithTimeout(stop, d)
		defer cancel()
		<-ctx.Done()
	}
}

// fixMainLogSeconds is how long one red main's log reads may take in all: fixMainLogWaitVar's whole
// seconds, or fixMainLogWait when it is unset or empty.
func fixMainLogSeconds() (time.Duration, error) {
	v := os.Getenv(fixMainLogWaitVar)
	if v == "" {
		return fixMainLogWait, nil
	}
	s, ok := wholeNumber(v, maxWaitSeconds)
	if !ok {
		return 0, fmt.Errorf("fix-main: %s is a whole number of seconds up to %d, not '%s'; no fix-main story written", fixMainLogWaitVar, maxWaitSeconds, v)
	}
	return time.Duration(s) * time.Second, nil
}

// fixMainOrigin is origin_repo within its own wait, as fix_repo_name asked it; false when gh cannot name
// the project's origin.
func fixMainOrigin(c *call, stop context.Context) (string, bool) {
	wait, ok := reportwindow.Bound(droppedCmdEnv(droppedCmdMovedEnv, droppedCmdMovedDefault), clock.Real())
	if !ok {
		wait = 0 // the deadline has passed: no gh starts
	}
	name, cause := merge.OriginRepo(merge.OriginReads{
		Repo: originRepo(stop), Host: originHost, Stop: stop,
		Kept: func(origin string) string { return redScanKept(c, origin) },
		Keep: func(origin, own string) { redScanKeep(c, origin, own) },
	}, c.frame.project, wait)
	return name, cause == nil
}

// fixMainNwo is lead_nwo for a run whose memory of names starts empty. A wait it cannot read is said, and
// reads as a gh that failed.
func fixMainNwo(c *call, host watchHost, repo iface.Repo, name string) (string, int) {
	r, err := leadBasesRepoReads(c, host, repo, droppedCmdEnv(closeLeadWaitVar, closeLeadWaitSecs), "0")
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: "+fixMainRunName+": "+closeLeadWaitVar+": "+err.Error())
		return "", prqueue.NwoUnread
	}
	return r.Nwo(&prqueue.Memory{}, name)
}

// fixMainDo runs act over newFixMain for the entry name, with TERM, HUP and INT caught (refsStopped).
// It exits 0, or fixMainFailed with the error's line, as bash died; with no line for one Write has
// printed, or for a run a signal stopped, which exits 128 plus the signal's number.
func fixMainDo(c *call, name string, act func(fixMain) error) int {
	return refsStopped(func(stop context.Context) int {
		f, err := newFixMain(c, stop, strings.Join(append([]string{name}, c.args...), " "))
		if err != nil {
			return c.die(fixMainFailed, name+": "+err.Error())
		}
		switch err := act(f); {
		case err == nil:
			return 0
		case stop.Err() != nil || errors.Is(err, fixmain.ErrWriteSaid):
			return fixMainFailed
		default:
			return c.die(fixMainFailed, err.Error())
		}
	})
}

// fixMainUsage ends an entry given the wrong arguments.
func fixMainUsage(c *call, takes string) int {
	return c.die(exitUsage, takes+", and was given "+strconv.Itoa(len(c.args))+": "+strconv.Quote(strings.Join(c.args, " ")))
}

// fixMainRun is the _fix-main entry, `<repo> <base> <sha>`, which wait --lead starts detached
// (main_red_fix in bin/lib/lifecycle.sh): fixmain.Clear's Run. CI on <base> of <repo> (the board's name
// for it, . for the project's own) was red at <sha>: it reads both again and writes the fix-main story,
// or prints one line that says why it writes none, which main_red_fix reads as the log's last.
func fixMainRun(c *call) int {
	if len(c.args) != fixMainRunArgs {
		return fixMainUsage(c, fixMainRunName+" takes <repo> <base> <sha>")
	}
	return fixMainDo(c, fixMainRunName, func(f fixMain) error { return f.Run(c.args[0], c.args[1], c.args[2]) })
}

// fixMainGreen is the _green-mains entry, which green_mains and reconcile's bridge arm run: fixmain.Clear's
// GreenMains.
func fixMainGreen(c *call) int {
	if len(c.args) != 0 {
		return fixMainUsage(c, fixMainGreenName+" takes no argument")
	}
	return fixMainDo(c, fixMainGreenName, fixMain.GreenMains)
}

// fixMainStory is the _fix-main-story entry, `[--target <t>] <owner/repo> <sha> <base> <checks> [note]`,
// which fix_main runs for merge_pr: fixmain.Write for a red merge found, <t> the story or PR it merged.
func fixMainStory(c *call) int {
	args, target := c.args, ""
	if len(args) > 1 && args[0] == fixMainTargetFlag {
		target, args = args[1], args[2:]
	}
	if len(args) < fixMainStoryMinArgs || len(args) > fixMainStoryMaxArgs || !fixMainSHA.MatchString(args[1]) {
		return fixMainUsage(c, fixMainStoryName+" takes ["+fixMainTargetFlag+" <target>] <owner/repo> <whole sha> <base> <checks> [note]")
	}
	red := fixmain.WriteRed{Repo: args[0], SHA: args[1], Base: args[2], Checks: args[3], Target: target, FixRepo: fixMainOwnRepo}
	if len(args) == fixMainStoryMaxArgs {
		red.Note = args[fixMainStoryMaxArgs-1] // outcome-scan: ok the fifth argument, the note, not events.tsv's column
	}
	return fixMainDo(c, fixMainStoryName, func(f fixMain) error { return f.write(red) })
}

// fixMainClear is the _clear-red-main entry, `<key> <sha> <why>`, which clear_red_main runs: fixmain.Clear's
// ClearRed. An empty <why> is refused, as RetireFixes reads one as a red's retire, not a green main's.
func fixMainClear(c *call) int {
	if len(c.args) != fixMainClearArgs || c.args[fixMainClearArgs-1] == "" {
		return fixMainUsage(c, fixMainClearName+" takes <owner/repo and base> <sha> <why>, the why not empty")
	}
	return fixMainDo(c, fixMainClearName, func(f fixMain) error { return f.ClearRed(c.args[0], c.args[1], c.args[2]) })
}

// fixMainUnstarted is the _fix-unstarted entry, `<short sha>`, which fix_unstarted runs for drop_story:
// it exits 0 when no build of fix-main-<short sha> has begun (fixmain.Reds' FixUnstarted), and fixMainNo
// when one has, the story is not there, or a read fails, whose error it says.
func fixMainUnstarted(c *call) int {
	if len(c.args) != fixMainUnstartedArgs || c.args[0] == "" {
		return fixMainUsage(c, fixMainUnstartedName+" takes <short sha>")
	}
	f, err := newFixMain(c, context.Background(), fixMainUnstartedName)
	if err != nil {
		return c.die(fixMainNo, fixMainUnstartedName+": "+err.Error())
	}
	unstarted, err := f.reds.FixUnstarted(c.args[0])
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: "+fixMainUnstartedName+": "+err.Error())
	}
	if !unstarted {
		return fixMainNo
	}
	return 0
}
