package main

// lead_lines.go holds three entries from bash's lead queue (bin/lib/lifecycle.sh): _pr-lines is
// pr_lines, the conflict: and unmerged: lines of the open story PRs; _story-pr-rows is story_pr_rows,
// the rows the stuck: lines read; and _main-red-lines is main_red_lines, one main-red: line per red
// base. The lead queue's _lead-queue (lead_queue.go) runs _pr-lines and _main-red-lines in-process.
// Their rules are internal/prqueue's (prs.go and mainred.go). This file hands each its reads:
//   - the board's stories through next's wiring (next.go), each one's status, kind, kept and repo as
//     get_fm reads them (leadLinesStories);
//   - the lead's files under .swarm/lead/: LEAD_PRS, LEAD_SEEN, LEAD_BASES and LEAD_FIXES;
//   - AGENT_KINDS and queue_minutes from the frame, and the time from the clock;
//   - ps through the herdr adapter's ProcessesWide;
//   - the review items in-process: prqueue.ReviewItems over next's waiting_on_user;
//   - review_pass (leadReadsReviewPass) and ci_data (fixmain.CIData) in-process too;
//   - whether a PR's base is closed to merges (leadLinesClosed), from LEAD_BASES, events.tsv and the board.

import (
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/leadstart"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
)

// The entries.
const (
	leadLinesPRsEntry     = "_pr-lines"
	leadLinesRowsEntry    = "_story-pr-rows"
	leadLinesMainRedEntry = "_main-red-lines"
)

// The lead's folder under the project (bash's LEAD_DIR), and its files the entries read.
const (
	leadLinesDir       = "/.swarm/lead/"
	leadLinesPRsFile   = "prs"   // LEAD_PRS: the open story PRs the last heads pass read
	leadLinesSeenFile  = "seen"  // LEAD_SEEN: the queue at the last good poll
	leadLinesBasesFile = "bases" // LEAD_BASES: each base's head and CI as the last heads pass read them
	leadLinesFixesFile = "fixes" // LEAD_FIXES: the fix-main runs started for each red base head
)

// The story keys story_pr_rows reads, as `stories_fm status kind kept repo` read them.
const (
	leadLinesStatusKey = "status"
	leadLinesKindKey   = "kind"
	leadLinesKeptKey   = "kept"
	leadLinesRepoKey   = "repo"
)

// leadLinesCR is the carriage return stories_fm cut from the end of each value.
const leadLinesCR = "\r"

func init() {
	register(leadLinesPRsEntry, entry{needsFrame: true, run: leadLinesPRs})
	register(leadLinesRowsEntry, entry{needsFrame: true, run: leadLinesRows})
	register(leadLinesMainRedEntry, entry{needsFrame: true, run: leadLinesMainRed})
}

// leadLinesPRs is the _pr-lines entry: `_pr-lines [<PR URL>...]`, the URLs the stuck: lines named this poll
// (bash's STUCK_PRS). It prints prqueue.PRLines' lines and exits 0, or exits 1 with one line when the
// setup fails or queue_minutes is not a whole number. Run alone it names no
// unsettled conflict, so each CONFLICTING PR gets its conflict: line.
func leadLinesPRs(c *call) int { return leadLinesPRsFor(c, nil) }

// leadLinesPRsFor is the _pr-lines entry with unsettled as PRLines' Unsettled: the CONFLICTING PRs whose
// conflict no earlier heads pass read, which keep LEAD_SEEN's conflict: line and get no new one. The
// lead queue runs it in-process with the set the stuck wiring gave.
func leadLinesPRsFor(c *call, unsettled []string) int {
	minutes, err := strconv.Atoi(c.frame.setting(queueMinutesKey))
	if err != nil {
		return c.die(1, leadLinesPRsEntry+": queue_minutes is not a whole number: "+strconv.Quote(c.frame.setting(queueMinutesKey)))
	}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return c.die(1, leadLinesPRsEntry+": "+err.Error())
	}
	defer w.close(false)
	dir := c.frame.project + leadLinesDir
	stories := leadLinesStories(w)
	// A LEAD_BASES that cannot be read closes no base, as main-red: reads it.
	bases, _ := c.store.ReadFile(dir + leadLinesBasesFile)
	review := prqueue.ReviewDeps{Merge: c.frame.setting(mergeKey), Waiting: func(holds string, given bool) ([]string, error) {
		// As bash's waiting_on_user, a read that fails is a warning on stderr beside the rows it gave.
		rows, err := w.wait().WaitingOnUser(holds, given)
		w.warn(err)
		return rows, nil
	}}
	lines := prqueue.PRLines(prqueue.PRLinesInput{
		Store: c.store, Runner: herdr.Runner{}, Project: c.frame.project,
		PRs: dir + leadLinesPRsFile, Seen: dir + leadLinesSeenFile,
		Stories: stories, Kinds: c.frame.agentKinds, Stuck: c.args, Unsettled: unsettled,
		QueueMinutes: minutes, Now: clock.Real().Unix(),
		ReviewPass: func(slug, head string) bool { return leadReadsReviewPass(c, slug, head) },
		Threads:    c.frame.project + leadHeadsPRThreadsFile,
		Closed: func(slug, nwo, base string) bool {
			return leadLinesClosed(c, string(bases), slug, fixmain.MainKey(nwo, base))
		},
		ReviewItems: func() string {
			items, err := prqueue.ReviewItems(review, "", false)
			w.warn(err)
			return strings.Join(items, "\n")
		},
	})
	w.flush()
	return leadLinesPrint(c, lines)
}

// leadLinesClosed is whether swarm.sh merge would refuse slug's PR into key's base (MainKey's `<owner/repo>
// <base>`) because a fix-main story for it is open, or because a check it requires was red when the last
// heads pass read it (bases, LEAD_BASES' text). A fix-main story's own PR goes on. It asks merge's own rule
// (RedBaseFix) and makes no gh call. An events.tsv that cannot be read names no fix-main story here.
func leadLinesClosed(c *call, bases, slug, key string) bool {
	in := merge.RedBaseIn{Target: slug, Item: c.frame.board + "/" + nextStories + "/" + slug + nextItemExt, Board: c.frame.board, Key: key}
	own, open, _ := merge.RedBaseFix(in, fixReadsLog(c).KeyReds, c.store.IsFile)
	return !own && (open != "" || prqueue.BaseClosed(bases, key))
}

// leadLinesRows is the _story-pr-rows entry: prqueue.StoryPRRows over LEAD_PRS and the board, one row
// a line, and exit 0. A LEAD_PRS that cannot be read reads as empty, as PRLines reads it.
func leadLinesRows(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, leadLinesRowsEntry+" takes no argument, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return c.die(1, leadLinesRowsEntry+": "+err.Error())
	}
	defer w.close(false)
	prs, _ := c.store.ReadFile(c.frame.project + leadLinesDir + leadLinesPRsFile)
	rows := prqueue.StoryPRRows(leadLinesStories(w), string(prs), c.frame.agentKinds)
	w.flush()
	return leadLinesPrint(c, rows)
}

// leadLinesMainRed is the _main-red-lines entry. Its stdin is main_red's line, then red_mains' rows, as
// `<<< "$(main_red)"$'\n'"$(red_mains)"` gives them. It prints MainRedLines' lines, with each line's
// checks made fit to quote (ci_data), and exits 0. A stdin with no line, or an argument, exits exitUsage;
// a stdin that cannot be read exits 1, with one line.
func leadLinesMainRed(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, leadLinesMainRedEntry+" takes no argument, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	in, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, leadLinesMainRedEntry+": reading main_red's line and red_mains' rows: "+err.Error())
	}
	pick, reds, ok := strings.Cut(string(in), "\n")
	if !ok {
		return c.die(exitUsage, leadLinesMainRedEntry+" reads main_red's line, then red_mains' rows, on stdin, and was given no line")
	}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return c.die(1, leadLinesMainRedEntry+": "+err.Error())
	}
	defer w.close(false)
	// "$(red_mains)": the trailing newlines dropped.
	reds = strings.TrimRight(reds, "\n")
	dir := c.frame.project + leadLinesDir
	r := prqueue.MainRedReads{Ready: w.ready(), BasesFile: dir + leadLinesBasesFile, FixesFile: dir + leadLinesFixesFile,
		Now: clock.Real, FixBound: leadstart.FixSeconds * time.Second, CIData: fixmain.CIData}
	lines, err := r.MainRedLines(reds, pick)
	w.warn(err)
	w.flush()
	return leadLinesPrint(c, lines)
}

// leadLinesStories is `stories_fm status kind kept repo` as story_pr_rows read it: for each story on
// the board (board stories, in board order), its slug and the four values, each as get_fm reads it,
// with a trailing carriage return cut, as stories_fm cut it. A story whose file or board-state file
// cannot be read is left out, with the error on stderr, as stories_fm left it out with "cannot read".
//
// Three inputs it reads differently from stories_fm, none of which swarm.sh writes: a repo: line in a
// story's board-state file, which get_fm does not read for a key outside SET_FM_KEYS; a board-state
// <key>@base: line held against a front-matter value that ends in a carriage return, which get_fm
// compares with it; and a story whose file cannot be read, whose error says why in Go's words.
func leadLinesStories(w *nextWire) []prqueue.PRStory {
	var out []prqueue.PRStory
	for _, f := range w.files(nextStories) {
		var v [4]string
		ok := true
		for i, k := range []string{leadLinesStatusKey, leadLinesKindKey, leadLinesKeptKey, leadLinesRepoKey} {
			got, err := w.getFM(f, k)
			if err != nil {
				w.warn(err)
				ok = false
				break
			}
			v[i] = strings.TrimSuffix(got, leadLinesCR)
		}
		if ok {
			out = append(out, prqueue.PRStory{Slug: strings.TrimSuffix(path.Base(f), nextItemExt), Status: v[0], Kind: v[1], Kept: v[2], Repo: v[3]})
		}
	}
	return out
}

// leadLinesPrint prints each line and a newline, and exits 0. A stdout that fails to take a line ends
// the printing.
func leadLinesPrint(c *call, lines []string) int {
	for _, l := range lines {
		if _, err := fmt.Fprintln(c.stdout, l); err != nil {
			break
		}
	}
	return 0
}
