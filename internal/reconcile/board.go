package reconcile

// This file is reconcile_board's own loop and what follows it, rule for rule from bin/lib/board.sh: what
// becomes of each item in review, held or ready once its PRs merged or closed, the restack of the stories
// stacked on a merged one, the pull of the main checkout, and the end of each merged item.
// cmd/swarm/reconcile.go runs it.
//
// Where it differs from the bash: a read GitHub's rate limit refused ends it with a *RateLimitError, where
// bash took it for an unread PR, and a PR BranchMerged found is merged with no read of its state.

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

const (
	boardStories = "stories"
	boardEpics   = "epics"

	boardStatus = "status"
	boardPRs    = "prs"
	boardHeldBy = "held_by"

	boardReview  = "review"
	boardBlocked = "blocked"
	boardReady   = "ready"
	boardActive  = "active"
	boardDone    = "done"

	boardMerged = "MERGED"
	boardClosed = "CLOSED"
)

// BoardDeps is what Board reads and acts through. FM reads the board's items, and BoardInRepo is bash's
// BOARD_IN_REPO. Batch is pr_batch over reconcile_reads, whose answer PRState and BranchMerged take until
// ClearBatch forgets it; they read what it does not hold on their own. An error of Batch, PRState,
// BranchMerged, KeptBuild or Combined that is a *RateLimitError ends Board; any other of PRState's,
// BranchMerged's or KeptBuild's is an unread PR or branch.
//
// Combined is the package's Combined over gh's reads of the closed PR, with a PR said to be combined into
// itself as None, and a *RateLimitError its only error. BuilderState is builder_state, one of agentnames'
// words. MergedBuild is merged_build, kept its CLOSE_PANE_KEPT. Set is state_set, Drop state_drop, and
// DeleteItem delete_item with the line it prints. Event is record_event reconcile <slug> <outcome>. Tracked
// is whether git tracks the item's file in the main checkout. Restack (internal/restack's Children) and
// GreenMains (green_mains) give their exit code, and the error of Pull (pull_board_repo) is PULL_WHY. An
// error of Batch, ClearBuild, MergedBuild, Set, Drop, DeleteItem or DropGone is a die, which ends Board.
// Out and Err are bash's stdout and stderr.
type BoardDeps struct {
	FM          frontmatter.Reader
	BoardInRepo bool

	Batch        func() error
	ClearBatch   func()
	PRState      func(url string) (string, error)
	BranchMerged func(item string) (string, error)
	KeptBuild    func(item string) (string, error)
	Combined     func(url string) (Result, error)
	BuilderState func(slug string) string

	ClearBuild  func(slug, why, prs string) error
	MergedBuild func(slug string) (kept bool, err error)
	Set         func(item string, pairs []frontmatter.Pair) error
	Drop        func(item string) error
	DeleteItem  func(item string) (line string, err error)
	Event       func(slug, outcome string)

	Restack        func(slug string, urls []string) int
	HasUpstream    func() bool
	BehindUpstream func() bool
	Pull           func() error
	Tracked        func(item string) bool
	GreenMains     func() int
	DropGone       func() error

	Out, Err io.Writer
}

// boardItem is one item of the loop: its file, whether it is a story, its status and its PRs.
type boardItem struct {
	file, slug, status string
	story              bool
	urls               []string
}

// boardRun is one Board call: merged is each item whose PRs all merged, unread each PR or branch that
// could not be read and kept each story whose build holds unmerged work. The last two hold the pull.
type boardRun struct {
	BoardDeps
	merged       []boardItem
	unread, kept []string
}

// Board is reconcile_board: for each item in review, and each story held or ready whose PRs merged, it
// finishes one whose PRs all merged, and sends one in review back to ready (an epic, to active) when a PR closed unmerged, or
// on to the PR it was combined into. Then it restacks the stories stacked on each merged one, pulls the
// main checkout when that is due, ends each merged item, clears the red mains and drops the state of the
// items a pull took off the board. Its error is the die that ended it, or the *RateLimitError of a read;
// the items it had not ended yet stay in review for the next reconcile.
func Board(d BoardDeps) error {
	r := &boardRun{BoardDeps: d}
	if err := r.Batch(); err != nil {
		return err
	}
	for _, dir := range []string{boardStories, boardEpics} {
		files, err := graph.BoardFiles(r.FM.Store, r.FM.Board, dir)
		if err != nil {
			r.warn(buildDie + err.Error())
		}
		for _, f := range files {
			if err := r.visit(f, dir == boardStories); err != nil {
				return err
			}
		}
	}
	r.restack()
	pulled, err := r.pull()
	if err != nil {
		return err
	}
	for _, it := range r.merged {
		if err := r.end(it, pulled); err != nil {
			return err
		}
	}
	if code := r.GreenMains(); code != 0 {
		r.say(fmt.Sprintf("clearing a red main failed (exit %d); reconcile goes on", code))
	}
	// A PR may have merged since the batch read it: the stories the pull took off are read afresh.
	r.ClearBatch()
	if !r.BoardInRepo {
		return nil
	}
	return r.DropGone()
}

// visit is the loop's body for one item file. Only a story is gone by when it is held or ready.
func (r *boardRun) visit(file string, story bool) error {
	status, _, err := r.FM.FM(file, boardStatus)
	if err != nil {
		return err
	}
	it := boardItem{file: file, slug: buildSlug(file), status: strings.TrimRight(string(status), "\n"), story: story}
	if it.status != boardReview && (!story || it.status != boardBlocked && it.status != boardReady) {
		return nil
	}
	it.urls = strings.Fields(r.value(file, boardPRs))
	if len(it.urls) == 0 {
		url, err := r.branch(it)
		if err != nil || url == "" {
			return err
		}
		it.urls = []string{url}
		return r.finish(it) // a read of its state would spend GraphQL, which may have refused the batch
	}
	closed, waiting, err := r.states(it)
	switch {
	case err != nil:
		return err
	case len(closed) > 0 && it.status == boardReview:
		return r.closed(it, closed)
	case len(closed) > 0 || waiting: // a held review's closed PR is the lead's
		return nil
	}
	return r.finish(it)
}

// branch is the merged PR of an item with no prs: line, from its branch, or "" when the item waits. A
// story held with no prs: line is held for its parents, so it is unblock's, and an epic has no branch.
func (r *boardRun) branch(it boardItem) (string, error) {
	if it.status == boardBlocked {
		return "", nil
	}
	url := ""
	if it.story {
		var err error
		if url, err = r.BranchMerged(it.file); err != nil {
			return "", r.unreadBranch(it, err)
		}
	}
	if url == "" && it.status == boardReview {
		r.say("in review with no prs: line: " + it.slug)
	}
	return url, nil
}

// unreadBranch is a branch that could not be read: its PR may delete the story, so it holds the pull. The
// error is err when GitHub's rate limit refused the read.
func (r *boardRun) unreadBranch(it boardItem, err error) error {
	if boardLimited(err) {
		return err
	}
	r.say("cannot read the PRs on " + buildBranch + it.slug + "; " + it.slug + " stays " + it.status)
	r.unread = append(r.unread, buildBranch+it.slug+" ("+it.slug+")")
	return nil
}

// states reads the state of each of the item's PRs: those that closed unmerged, and whether any is still
// open or could not be read.
func (r *boardRun) states(it boardItem) (closed []string, waiting bool, err error) {
	for _, url := range it.urls {
		state, err := r.PRState(url)
		switch {
		case boardLimited(err):
			return nil, false, err
		case err != nil:
			r.say("cannot read " + url + "; " + it.slug + " stays in review")
			r.unread = append(r.unread, url+" ("+it.slug+")")
			waiting = true
		case state == boardClosed:
			closed = append(closed, url)
		case state != boardMerged:
			waiting = true
		}
	}
	return closed, waiting, nil
}

// boardLimited reports whether err is a read GitHub's rate limit refused.
func boardLimited(err error) bool {
	var limit *RateLimitError
	return errors.As(err, &limit)
}

// boardPair is a closed PR and the one it was combined into.
type boardPair struct{ from, into string }

// closed is what becomes of an item in review with PRs that closed unmerged: it goes on to the PRs they
// were combined into when each was, and back to ready (an epic, active) when one was not. A failed read of that leaves it as
// it is and holds the pull, as a PR it was combined into may have merged and deleted the story.
func (r *boardRun) closed(it boardItem, closed []string) error {
	list := strings.Join(closed, " ")
	pairs, outcome, err := r.combined(closed)
	if err != nil {
		return err
	}
	switch outcome {
	case Into:
		return r.repoint(it, list, pairs)
	case None:
		return r.reopen(it, list)
	}
	r.Event(it.slug, "skipped (combined read failed)")
	r.say("cannot read whether " + list + " was combined into another PR; " + it.slug + " stays in review, and the next reconcile reads again")
	r.unread = append(r.unread, "whether "+list+" was combined ("+it.slug+")")
	return nil
}

// combined reads where each closed PR went. One failed read outweighs a PR that went nowhere (None), which
// outweighs the combined ones. A URL that is no GitHub PR's has no marker gh can read, so it is None. The
// error is Combined's.
func (r *boardRun) combined(closed []string) (pairs []boardPair, outcome Outcome, err error) {
	var seen []Outcome
	for _, url := range closed {
		got := Result{Outcome: None}
		if prURL.MatchString(url) {
			if got, err = r.Combined(url); err != nil {
				return nil, Unread, err
			}
		}
		if got.Outcome == Into {
			pairs = append(pairs, boardPair{url, url[:strings.LastIndexByte(url, '/')+1] + strconv.Itoa(got.Into)})
		}
		seen = append(seen, got.Outcome)
	}
	for _, worst := range []Outcome{Unread, None} {
		if slices.Contains(seen, worst) {
			return pairs, worst, nil
		}
	}
	return pairs, Into, nil
}

// repoint puts each PR a closed one was combined into on the item's prs: line in its place, once each, and
// keeps the item in review, so their merge finishes it as its own PR's would.
func (r *boardRun) repoint(it boardItem, closed string, pairs []boardPair) error {
	var prs, into []string
	for _, url := range it.urls {
		for _, p := range pairs {
			if p.from == url {
				url = p.into
				into = append(into, "#"+url[strings.LastIndexByte(url, '/')+1:])
			}
		}
		if !slices.Contains(prs, url) {
			prs = append(prs, url)
		}
	}
	line, nums := strings.Join(prs, " "), strings.Join(into, " ")
	if err := r.Set(it.file, []frontmatter.Pair{{Key: boardPRs, Value: line}}); err != nil {
		return err
	}
	r.Event(it.slug, "ok (combined into "+nums+")")
	r.say("combined: " + it.slug + "'s PR " + closed + " closed, combined into " + nums + "; " + it.slug + " stays in review with prs: " + line)
	return nil
}

// reopen sends a story back to ready and an epic back to active, as ready is no status of an epic. A
// story's build is cleared first, so it can be built again, but only when no builder is open: one may be
// fixing it, and so may one herdr cannot list.
func (r *boardRun) reopen(it boardItem, closed string) error {
	back := boardActive
	if it.story {
		back = boardReady
		switch r.BuilderState(it.slug) {
		case agentnames.BuilderNone:
			if err := r.ClearBuild(it.slug, "the PR of "+it.slug+" closed unmerged", buildNoPRs); err != nil {
				return err
			}
		case agentnames.BuilderOpen:
			r.say("build kept: " + it.slug + "'s builder is still open, so its worktree and " + buildBranch + it.slug + " stay")
		default:
			r.say("build kept: " + it.slug + "'s builder may be open (herdr cannot list its agents), so its worktree and " + buildBranch + it.slug + " stay")
		}
	}
	if err := r.setStatus(it.file, back); err != nil {
		return err
	}
	r.Event(it.slug, "ok (reopened)")
	r.say("back to " + back + ": " + it.slug + " (closed without merging: " + closed + ")")
	return nil
}

// finish takes an item whose PRs all merged as merged, its build cleared while its file still names its
// repo. One that was ready, held or in review with no prs: line goes in review with its PRs first.
func (r *boardRun) finish(it boardItem) error {
	if it.status != boardReview || r.value(it.file, boardPRs) == "" {
		if found, err := r.found(it); err != nil || !found {
			return err
		}
	}
	if it.story {
		kept, err := r.MergedBuild(it.slug)
		if err != nil {
			return err
		}
		if kept {
			r.say("build kept: " + it.slug + "'s builder pane is still open, so its worktree and " + buildBranch + it.slug + " stay; clear them once it is closed")
		}
	}
	r.merged = append(r.merged, it)
	return nil
}

// found puts the item in review with its merged PRs, so the close counts nothing and a reconcile that
// holds the pull still finds them. It is false, with the pull held, when the build holds work its merged
// PR does not or that cannot be read: the PR may delete the story, and with it the way to finish it.
func (r *boardRun) found(it boardItem) (bool, error) {
	why, err := r.KeptBuild(it.file)
	if err != nil {
		return false, r.unreadBranch(it, err)
	}
	urls := strings.Join(it.urls, " ")
	if why != "" {
		r.say("kept: " + it.slug + "'s PR " + urls + " merged, but " + why + ", so " + it.slug +
			" stays as it is; move that work to a new branch or drop it, then run reconcile again")
		r.kept = append(r.kept, it.slug)
		return false, nil
	}
	was := it.status
	switch was {
	case boardBlocked:
		was = "blocked, its review held"
	case boardReview:
		was = "in review with no prs: line"
	}
	if err := r.Set(it.file, []frontmatter.Pair{{Key: boardStatus, Value: boardReview}, {Key: boardPRs, Value: urls}, {Key: boardHeldBy}}); err != nil {
		return false, err
	}
	r.say("found: " + it.slug + "'s PR " + urls + " merged while " + it.slug + " was " + was + "; it is in review with that PR now, to finish")
	return true, nil
}

// restack tells each story stacked on a merged one to restack, once per merge and before the pull, which a
// failure would stop: the merge has landed either way. One that fails is said, and the rest go on.
func (r *boardRun) restack() {
	for _, it := range r.merged {
		if !it.story {
			continue
		}
		if code := r.Restack(it.slug, it.urls); code != 0 {
			r.say(fmt.Sprintf("restacking the stories stacked on %s failed (exit %d); their Stacked lines in swarm.sh status still say what to do", it.slug, code))
		}
	}
}

// pull pulls the main checkout when that is due, and reports whether it did. After an item merged it is
// due when there is an upstream, else when the checkout is behind it (a PR merged with no item in review).
// An unread PR or a kept build holds it: the pull would take the item's file before its build is cleared.
func (r *boardRun) pull() (bool, error) {
	due := r.BehindUpstream
	if len(r.merged) > 0 {
		due = r.HasUpstream
	}
	dir := r.FM.ProjectDir
	switch {
	case !due():
		return false, nil
	case len(r.unread) > 0:
		r.warn("reconcile: not pulling " + dir + ": gh cannot read " + strings.Join(r.unread, ", ") + "; fix that, then run reconcile again")
		return false, nil
	case len(r.kept) > 0:
		r.warn("reconcile: not pulling " + dir + ": the merged builds of " + strings.Join(r.kept, ", ") +
			" hold work their merged PR does not; move it to a new branch or drop it, then run reconcile again")
		return false, nil
	}
	if err := r.Pull(); err != nil {
		return false, fmt.Errorf("reconcile: cannot pull %s: %w, then run reconcile again", dir, err)
	}
	return true, nil
}

// end ends one merged item. While its tracked file is still on a board in the repo it is marked done in
// its state, so the main checkout stays clean, or left in review when a pull was held: its PR may have
// deleted the file on the base. A file git does not track is deleted. One its PR took off the board, or
// marked done, loses its state too, or a later item with the slug would read it.
func (r *boardRun) end(it boardItem, pulled bool) error {
	info, err := r.FM.Store.Stat(it.file)
	there := err == nil && info.Mode().IsRegular() && r.value(it.file, boardStatus) != boardDone
	switch {
	case !there:
		if err := r.Drop(it.file); err != nil {
			return err
		}
		r.Event(it.slug, "ok (finished by its PR)")
		r.say("merged: " + it.slug)
	case !r.BoardInRepo || !r.Tracked(it.file):
		line, err := r.DeleteItem(it.file)
		if line != "" {
			r.say(line)
		}
		if err != nil {
			return err
		}
		r.Event(it.slug, "ok (finished)")
	case !pulled && r.HasUpstream():
		r.say("merged: " + it.slug + ", not pulled yet; it stays in review until reconcile pulls " + r.FM.ProjectDir)
	default:
		if err := r.setStatus(it.file, boardDone); err != nil {
			return err
		}
		r.Event(it.slug, "ok (finished)")
		r.say("merged: " + it.slug + ", marked done; its file stays on the board until swarm.sh finish " + it.slug + " takes it off")
	}
	return nil
}

// setStatus is set_status <item> <status>: the status, and no prs.
func (r *boardRun) setStatus(item, status string) error {
	return r.Set(item, []frontmatter.Pair{{Key: boardStatus, Value: status}, {Key: boardPRs}})
}

// value is $(fm <item> <key>) where bash let a failed read by: it is said on Err and reads as none.
func (r *boardRun) value(item, key string) string {
	v, _, err := r.FM.FM(item, key)
	if err != nil {
		r.warn(buildDie + err.Error())
	}
	return strings.TrimRight(string(v), "\n")
}

// say and warn write one line to Out and Err. A write that fails is dropped: no line fails a merge.
func (r *boardRun) say(line string)  { _, _ = fmt.Fprintln(r.Out, line) }
func (r *boardRun) warn(line string) { _, _ = fmt.Fprintln(r.Err, line) }
