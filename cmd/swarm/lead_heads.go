package main

// lead_heads.go is the wiring of the heads pass and the lead queue's review lines, whose rules are
// internal/prqueue's. bin/lib/lifecycle.sh keeps a one-line wrapper under each old name with a bash
// caller left, which runs one of these entries, and lead_queue runs _review-lines:
//
//	_lead-merged                      lead_merged: of the slugs on stdin, the ones that merged
//	_heads-green [--fresh] --wait <s> <PR URL>...  heads_green: whether every head is green (keep_build)
//	_lead-heads --wait <s>            lead_heads: the heads pass, the held PRs' URLs on stdin
//	_review-lines                     lead_queue's review loop, the queue's holds on stdin
//
// wait --lead calls two more in-process, which have no entry: leadHeadsEvents, which folds events.tsv's new
// lines into the merges file, and leadHeadsPRThreads, which reads the open story PRs' review-bot threads
// once LEAD_PRS is written.
//
// The lead's files are under the frame's project, at the paths bash gave them. protected_holds is read in
// this process (leadReadsHolds), and waiting_on_user's merge rows come through next's wire (next_board.go).

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
	"github.com/redscaresu/swarm-dev/internal/review"
)

func init() {
	register(leadHeadsMergedName, entry{needsFrame: true, run: leadHeadsMerged})
	register(leadHeadsGreenName, entry{needsFrame: true, run: leadHeadsGreen})
	register(leadHeadsPassName, entry{needsFrame: true, run: leadHeadsPass})
	register(leadHeadsLinesName, entry{needsFrame: true, run: leadHeadsLines})
}

// The entries' names, and the names leadHeadsEvents and leadHeadsPRThreads print in their errors.
const (
	leadHeadsEventsName    = "_lead-events"
	leadHeadsMergedName    = "_lead-merged"
	leadHeadsGreenName     = "_heads-green"
	leadHeadsPassName      = "_lead-heads"
	leadHeadsLinesName     = "_review-lines"
	leadHeadsPRThreadsName = "_lead-pr-threads"
)

// The lead's files, each the project's path then one of these, as bash's LEAD_DIR names them.
const (
	// leadHeadsGreenFile is "<PR URL> <sha>" per head ci_gate passed, so it runs once per head.
	leadHeadsGreenFile = "/.swarm/lead/green"
	// leadHeadsVerdictsFile is each review item's verdict from the last heads pass.
	leadHeadsVerdictsFile = "/.swarm/lead/heads"
	// leadHeadsHeldFile is "<PR URL> <sha> <epoch>" per PR a protected hold names, which bash's
	// protected_holds weighs a hold against.
	leadHeadsHeldFile = "/.swarm/lead/held"
	// leadHeadsSeenFile is the lead's queue at wait --lead's last read.
	leadHeadsSeenFile = "/.swarm/lead/seen"
	// leadHeadsAtFile is "<byte offset> <inode>" of events.tsv that the events fold has read.
	leadHeadsAtFile = "/.swarm/lead/events-at"
	// leadHeadsMergesFile is the build starts and merges folded from events.tsv and the heads pass.
	leadHeadsMergesFile = "/.swarm/lead/merges"
	// leadHeadsThreadsFile is each review item PR's open review-bot threads as the last heads pass read
	// them, and leadHeadsPRThreadsFile each open story PR's that an unmerged: line may name.
	leadHeadsThreadsFile   = "/.swarm/lead/threads"
	leadHeadsPRThreadsFile = "/.swarm/lead/pr-threads"
	// leadHeadsSaidFile is the GraphQL reset the last not checked: line named, in epoch seconds.
	leadHeadsSaidFile = "/.swarm/lead/threads-said"
)

const (
	// leadHeadsFresh makes _heads-green read every head's CI, a cached one too: bash's LEAD_FRESH.
	leadHeadsFresh = "--fresh"
	// leadHeadsWaitFlag comes before the seconds one gh read, or one ci_gate head with all its reads,
	// may take: bash's LEAD_PRS_WAIT.
	leadHeadsWaitFlag = "--wait"
	// leadHeadsMergeKey is the merge setting's key in the frame.
	leadHeadsMergeKey = "merge"
	// leadHeadsFailed is an entry's exit when a read or a write it needs fails.
	leadHeadsFailed = 1
	// leadHeadsMinWait is the least a threads read may take, as within's floor of a second.
	leadHeadsMinWait = time.Second
)

// leadHeadsPath is the lead's file named by suffix, under the frame's project.
func leadHeadsPath(c *call, suffix string) string {
	return c.frame.project + suffix
}

// leadHeadsWarn writes err on stderr after "swarm: " and the entry's name, one line for each of its
// lines.
func leadHeadsWarn(c *call, name string, err error) {
	for _, l := range strings.Split(err.Error(), "\n") {
		if l != "" {
			_, _ = fmt.Fprintln(c.stderr, "swarm: "+name+": "+l) // a stderr that fails cannot change the answer
		}
	}
}

// leadHeadsInput is the entry's stdin, read whole: an entry reads it before any bash it starts, so no
// arm it runs takes a line of it.
func leadHeadsInput(c *call) (string, error) {
	if c.stdin == nil {
		return "", nil
	}
	b, err := io.ReadAll(c.stdin)
	return string(b), err
}

// leadHeadsLinesOf is text's lines as a bash `while IFS= read -r` loop with no `|| [[ -n ... ]]` takes
// them: each line a newline ends, and a last line with none left out.
func leadHeadsLinesOf(text string) []string {
	lines := strings.Split(text, "\n")
	return lines[:len(lines)-1]
}

// leadHeadsWaitFor is how long one read may take for the seconds s, as bash's within reads them: a
// number, with under a second, and anything that is no finite number, taken as a second.
// prqueue's own floor of a second does that last step.
func leadHeadsWaitFor(s string) time.Duration {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return 0
	}
	return time.Duration(f * float64(time.Second))
}

// errLeadHeadsNoTemp is the error for a store that cannot make the temp files the lead's files are
// written through.
var errLeadHeadsNoTemp = errors.New("the store cannot make a temp file")

// leadHeadsStore is c's store as one that makes temp files, which each write of the lead's files goes
// through, so two runs at once never share one.
func leadHeadsStore(c *call) (iface.StampStore, error) {
	st, ok := c.store.(iface.StampStore)
	if !ok {
		return nil, errLeadHeadsNoTemp
	}
	return st, nil
}

// leadHeadsHeads is the heads pass's reads (prqueue's HeadsDeps) for c: gh from PATH, each call in a
// process group of its own that the end of its wait kills, as within kills one; the store
// (leadHeadsStore); the real clock; the lead's files; and the rest of ci_gate's deps as the _ci-gate
// entry fills them.
func leadHeadsHeads(c *call, wait time.Duration, fresh bool) (prqueue.HeadsDeps, error) {
	st, err := leadHeadsStore(c)
	if err != nil {
		return prqueue.HeadsDeps{}, err
	}
	return prqueue.HeadsDeps{Host: gh.Host{Group: true}, Store: st, Now: clock.Real, Wait: wait,
		Merges: leadHeadsPath(c, leadHeadsMergesFile), Green: leadHeadsPath(c, leadHeadsGreenFile),
		Held: leadHeadsPath(c, leadHeadsHeldFile), Fresh: fresh, Gate: ciGateDeps(c)}, nil
}

// leadHeadsReview is the review items' deps for c: the heads pass's reads, the merge setting,
// waiting_on_user through next's wire, the holds (leadReadsHolds), the dropped-lines check
// (next.DroppedLinesWhat), and the seen and verdicts files. waiting_on_user's read errors go on stderr and its rows stand, as bash's _next-form
// waiting-on-user prints them and exits 0. The wire's bash reads get no stdin. close ends the wire.
func leadHeadsReview(c *call, heads prqueue.HeadsDeps) (prqueue.ReviewDeps, func(), error) {
	bc := *c
	bc.stdin = nil
	w, err := newNextWire(&bc, nextMode{})
	if err != nil {
		return prqueue.ReviewDeps{}, nil, err
	}
	d := prqueue.ReviewDeps{
		Heads: heads, Merge: c.frame.setting(leadHeadsMergeKey),
		Waiting: func(holds string, given bool) ([]string, error) {
			rows, err := w.wait().WaitingOnUser(holds, given)
			w.warn(err)
			w.flush()
			return rows, nil
		},
		DroppedWhat: func(what string) (bool, error) { return next.DroppedLinesWhat(what), nil },
		Holds:       func() (string, error) { return leadReadsHolds(&bc) },
		Seen:        leadHeadsPath(c, leadHeadsSeenFile), Verdicts: leadHeadsPath(c, leadHeadsVerdictsFile),
		Threads:     leadHeadsThreadsRead(c, heads.Host, heads.Wait),
		ThreadsFile: leadHeadsPath(c, leadHeadsThreadsFile), Say: leadHeadsSay(c, heads.Store),
	}
	return d, func() { w.close(false) }, nil
}

// leadHeadsThreadsRead is the read of a PR's open review-bot threads through host, each gh read bounded by
// wait. One refused for a spent GraphQL budget marks it spent and finds its reset, as _review-threads does
// (waitGithubNote), and its error names that reset.
func leadHeadsThreadsRead(c *call, host iface.CodeHost, wait time.Duration) prqueue.ThreadsRead {
	note := &waitGithubNote{mark: waitGithubMark(c)}
	return review.ThreadsReader{Host: waitGithubNoted{host: host, note: note}, Bound: max(wait, leadHeadsMinWait),
		Bots: review.ParseBots(c.frame.setting(reviewThreadsBotsKey)), Reset: note.reset}.Open
}

// leadHeadsSay is where the threads a spent GraphQL budget hid are said: c's stderr, once for each reset.
func leadHeadsSay(c *call, st iface.StampStore) prqueue.ThreadsSay {
	return prqueue.ThreadsSay{Store: st, File: leadHeadsPath(c, leadHeadsSaidFile), Now: clock.Real, Stderr: c.stderr}
}

// leadHeadsEvents is lead_events: it folds the lines events.tsv gained since
// the last call into the merges file, and exits 0 when one is a merge line, 1 when none is (or there is
// no log), and 2 when the merges file or the offset file could not be written. It says nothing of a
// write that failed, as lead_events' perl said nothing: the poll goes on, and the next call folds those
// lines again.
func leadHeadsEvents(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, leadHeadsEventsName+" takes no argument, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	code, _ := prqueue.Events(prqueue.EventsDeps{Store: c.store, Log: c.frame.eventsLog,
		At: leadHeadsPath(c, leadHeadsAtFile), Merges: leadHeadsPath(c, leadHeadsMergesFile)})
	return code
}

// leadHeadsMerged is the _lead-merged entry, lead_merged: of the slugs on stdin, one a line, each whose
// story counts as merged by the merges file, one a line, and exit 0. A story's prs: it could not read
// counts as none, as bash's read gives it, and is named on stderr.
func leadHeadsMerged(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, leadHeadsMergedName+" takes no argument, and reads the slugs on stdin")
	}
	in, err := leadHeadsInput(c)
	if err != nil {
		return c.die(leadHeadsFailed, leadHeadsMergedName+": reading the slugs: "+err.Error())
	}
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	merged, err := prqueue.Merged(r, leadHeadsPath(c, leadHeadsMergesFile), leadHeadsLinesOf(in))
	if err != nil {
		leadHeadsWarn(c, leadHeadsMergedName, err)
	}
	return leadHeadsPrint(c, merged)
}

// leadHeadsWaitArgs reads `[--fresh] --wait <s>` off the front of args: whether --fresh was there, the
// wait, the rest of args, and false when --wait or its seconds are missing.
func leadHeadsWaitArgs(args []string, fresh bool) (bool, time.Duration, []string, bool) {
	isFresh := false
	if fresh && len(args) > 0 && args[0] == leadHeadsFresh {
		isFresh, args = true, args[1:]
	}
	if len(args) < 2 || args[0] != leadHeadsWaitFlag {
		return false, 0, nil, false
	}
	return isFresh, leadHeadsWaitFor(args[1]), args[2:], true
}

// leadHeadsGreen is the _heads-green entry, heads_green as keep_build reads it: exit 0 when there is at
// least one PR and every one's head is green, 1 when one is not or a URL is not a PR, 2 when none is
// red but gh or ci_gate could not read one. Each green head goes to the green file's .new, which the
// heads pass does not read: it keeps its own.
func leadHeadsGreen(c *call) int {
	fresh, wait, urls, ok := leadHeadsWaitArgs(c.args, true)
	if !ok {
		return c.die(exitUsage, leadHeadsGreenName+" takes [--fresh] --wait <seconds> <PR URL>..., and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	d, err := leadHeadsHeads(c, wait, fresh)
	if err != nil {
		return c.die(leadHeadsFailed, leadHeadsGreenName+": "+err.Error())
	}
	return prqueue.HeadsGreen(d, urls, nil).Code
}

// leadHeadsPass is the _lead-heads entry, lead_heads: the heads pass over the URLs on stdin (the PRs a
// protected hold names, one a line), which writes the held, verdicts and green files. A pass whose
// holds, review items or a write could not be had says why and exits 1, the verdicts and green files
// as the last good pass left them.
func leadHeadsPass(c *call) int {
	_, wait, rest, ok := leadHeadsWaitArgs(c.args, false)
	if !ok || len(rest) != 0 {
		return c.die(exitUsage, leadHeadsPassName+" takes --wait <seconds>, and reads the held PRs' URLs on stdin, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	in, err := leadHeadsInput(c)
	if err != nil {
		return c.die(leadHeadsFailed, leadHeadsPassName+": reading the held PRs' URLs: "+err.Error())
	}
	heads, err := leadHeadsHeads(c, wait, false)
	if err != nil {
		return c.die(leadHeadsFailed, leadHeadsPassName+": "+err.Error())
	}
	d, done, err := leadHeadsReview(c, heads)
	if err != nil {
		return c.die(leadHeadsFailed, leadHeadsPassName+": "+err.Error())
	}
	defer done()
	if err := prqueue.Heads(d, leadHeadsLinesOf(in)); err != nil {
		return c.die(leadHeadsFailed, leadHeadsPassName+": the heads pass wrote no verdict: "+err.Error())
	}
	return 0
}

// leadHeadsLines is the _review-lines entry, lead_queue's review loop: one line for each review item
// waiting on the lead, the queue's holds (protected_holds, as lead_queue read them) on stdin, which
// bash's here-string ends with one newline. A verdicts file it could not write again is named on stderr, and its lines stand with exit 0, as bash printed them
// whether or not its write landed. waiting_on_user gives no error here (leadHeadsReview). A green
// merge: line about to print has its PRs' review threads read again through gh, each read bounded by
// review.ThreadsBound. One refused for a spent GraphQL budget prints no new line for its item, and is said
// on stderr once for each reset.
func leadHeadsLines(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, leadHeadsLinesName+" takes no argument, and reads the holds on stdin")
	}
	in, err := leadHeadsInput(c)
	if err != nil {
		return c.die(leadHeadsFailed, leadHeadsLinesName+": reading the holds: "+err.Error())
	}
	holds := strings.TrimSuffix(in, "\n")
	st, err := leadHeadsStore(c)
	if err != nil {
		return c.die(leadHeadsFailed, leadHeadsLinesName+": "+err.Error())
	}
	// gh for the threads read again of each green merge: line about to print, each read bounded.
	d, done, err := leadHeadsReview(c, prqueue.HeadsDeps{Host: gh.Host{Group: true}, Store: st, Wait: review.ThreadsBound})
	if err != nil {
		return c.die(leadHeadsFailed, leadHeadsLinesName+": "+err.Error())
	}
	defer done()
	lines, err := prqueue.ReviewLines(d, holds)
	if err != nil {
		leadHeadsWarn(c, leadHeadsLinesName, err)
	}
	return leadHeadsPrint(c, lines)
}

// leadHeadsPRThreads takes `--wait <seconds>`: prqueue.PRThreads over the open
// story PRs an unmerged: line may name, as LEAD_PRS (just written by the heads pass) and the board give
// them, each read bounded by the wait, written to .swarm/lead/pr-threads for the PR lines (lead_lines.go). It says on
// stderr, once for each reset, how many PRs' threads the heads pass could not read for a spent GraphQL budget. A write
// that fails says why and exits 1, the file as the last pass left it.
func leadHeadsPRThreads(c *call) int {
	_, wait, rest, ok := leadHeadsWaitArgs(c.args, false)
	if !ok || len(rest) != 0 {
		return c.die(exitUsage, leadHeadsPRThreadsName+" takes --wait <seconds>, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	st, err := leadHeadsStore(c)
	if err != nil {
		return c.die(leadHeadsFailed, leadHeadsPRThreadsName+": "+err.Error())
	}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return c.die(leadHeadsFailed, leadHeadsPRThreadsName+": "+err.Error())
	}
	defer w.close(false)
	prs, _ := c.store.ReadFile(c.frame.project + leadLinesDir + leadLinesPRsFile)
	candidates := prqueue.ThreadCandidates(c.store, c.frame.project, leadLinesStories(w), string(prs), c.frame.agentKinds)
	w.flush()
	d := prqueue.PRThreadsDeps{Store: st, Read: leadHeadsThreadsRead(c, gh.Host{Group: true}, wait), Candidates: candidates,
		File: leadHeadsPath(c, leadHeadsPRThreadsFile), ItemsFile: leadHeadsPath(c, leadHeadsThreadsFile), Say: leadHeadsSay(c, st)}
	if err := prqueue.PRThreads(d); err != nil {
		return c.die(leadHeadsFailed, leadHeadsPRThreadsName+": the open PRs' threads were not written: "+err.Error())
	}
	return 0
}

// leadHeadsPrint prints each line and a newline, and exits 0. A stdout that fails to take a line ends
// the printing.
func leadHeadsPrint(c *call, lines []string) int {
	for _, l := range lines {
		if _, err := fmt.Fprintln(c.stdout, l); err != nil {
			break
		}
	}
	return 0
}
