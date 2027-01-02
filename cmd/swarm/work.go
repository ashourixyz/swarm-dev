package main

// work.go is swarm.sh work: what the user asked for (work_requests.go), then each story and epic on the board
// that is not done, with who owns it, what it waits on and when it last moved, the longest quiet first.
// internal/work holds the rules of those rows: the owner (owner.go), the movements that count (moved.go), what
// GitHub says of a PR (prs.go) and the rows (list.go). This file makes the reads.
//
// It runs on status's wire (status.go), as waits does: the board as the run began, one herdr agent list, a
// deadline over every read, the signal catch and the cleanup. A read that failed is a reason on each row it
// touches, and one the deadline cut is named in the last line too. It writes no file of the project.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/reconcile"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/work"
)

const (
	workEntry   = "work"
	workUsage   = "usage: swarm.sh work"
	workHeading = "Open stories and epics, the longest quiet first"
	workNone    = "no story or epic on the board is open"
	workHLDs    = "hld" // the board's folder of HLDs
	// workGitBound bounds each git read; the deadline comes first in most runs.
	workGitBound = 30 * time.Second
	// Why herdr's agents are not known.
	workOutside = "herdr's agents: not checked; run this inside a herdr pane"
	workNoList  = "herdr's agents: herdr gave no agent list"
)

// The names of the reads the deadline cuts, in the skipped line.
const (
	workBoardRead    = "git log of the board"
	workBranchesRead = "git reads of the story branches"
	workPRsRead      = "gh api graphql"
	workBuildersRead = "the builders' sessions, panes and worktrees"
)

func init() {
	register(workEntry, entry{needsFrame: true, run: workCmd})
}

// workCmd is the work entry. Any argument exits exitUsage with the usage, before any read. It exits 0, and 1
// when the board cannot be read or the deadline cannot start.
func workCmd(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, workUsage)
	}
	signalsIgnorePipe() // a reader that stops early leaves the run to its cleanup, as waits does
	s := &statusWire{c: c}
	ctx, stop := signalsReportCatch(context.Background(), s.remove, os.Exit)
	defer stop()
	c.ctx = ctx // before start: the wire takes its copy of the call then
	c.stdout, c.stderr = statusMuted{ctx: ctx, w: c.stdout}, statusMuted{ctx: ctx, w: c.stderr}
	window, err := s.start()
	if err != nil {
		return c.die(1, workEntry+": cannot start the deadline: "+err.Error())
	}
	defer s.end()
	rows, err := workRows(s)
	s.w.flush()
	if err != nil {
		return c.die(1, workEntry+": "+err.Error())
	}
	now := clock.Real()
	out := workRequests(c, rows, now) + workHeading + "\n"
	for _, r := range rows {
		out += "  " + r.Line(next.WaitAgeWords(r.Moved.At, now)) + "\n"
	}
	if len(rows) == 0 {
		out += "  " + workNone + "\n"
	}
	if cut, err := window.Skipped(s.w.base); err == nil && cut != "" {
		out += "\n" + cut + "\n"
	}
	if _, err := io.WriteString(c.stdout, out); err != nil {
		return c.die(1, workEntry+": cannot print: "+err.Error())
	}
	return 0
}

// workWire is one run: status's wire, the board, and what the rows take from each read.
type workWire struct {
	s      *statusWire
	c      *call // the wire's own, whose store is the board as the run began
	r      stallsRead
	end    context.Context // ends at the deadline, or at a signal
	b      stalls.Board
	facts  work.OwnerFacts
	tsv    string // agents.tsv, and why it could not be read
	tsvErr error
	panes  map[string]string // each listed agent's pane, by name
	trees  map[string]string // why it is not known whether a story has a worktree, by slug
	unread map[work.OwnerItem][]string
	owner  map[work.OwnerItem]string // why a read an item's owner turns on failed
	log    work.MovedSource          // events.tsv's movements
	board  work.MovedSource          // the board's commits
}

// workRows makes every read and gives the rows in their order. Its error is a board that cannot be read.
func workRows(s *statusWire) ([]work.ListRow, error) {
	left, _ := s.w.window.Left(clock.Real())
	end, cancel := context.WithTimeoutCause(s.c.readCtx(), left, errWaitsReadyCut)
	defer cancel()
	w := &workWire{s: s, c: s.w.c, end: end, trees: map[string]string{}, unread: map[work.OwnerItem][]string{}, owner: map[work.OwnerItem]string{}}
	lost := map[string][]string{} // why each file the owner turns on was not read, by item as MovedReads.Board keys it
	var epics []string            // why which stories and child epics each epic has is not known
	w.r = stallsRead{c: w.c, ready: true, unread: func(item, why string) {
		lost[item] = append(lost[item], why)
		switch {
		case strings.HasPrefix(why, stallsBoardFile):
			epics = append(epics, item+": "+why)
		case strings.HasPrefix(why, stallsWorktree):
			w.trees[strings.TrimPrefix(item, work.MovedStory)] = why
		}
	}}
	err := w.folders()
	if err != nil {
		return nil, err
	}
	if w.b, err = w.r.board(float64(clock.Real().UnixNano()) / float64(time.Second)); err != nil {
		return nil, err
	}
	w.b.Backlog = w.r.backlogName()
	for _, it := range work.ListItems(w.b) {
		why := slices.Concat(lost[work.MovedStory+it.Slug], lost[""])
		if it.Epic {
			why = slices.Concat(lost[work.MovedEpic+it.Slug], lost[""], epics)
		}
		if w.unread[it] = why; len(why) > 0 {
			w.owner[it] = why[0]
		}
	}
	w.agents()
	w.users()
	events, _ := w.c.store.ReadFile(w.c.frame.eventsLog) // board said why it could not be read
	w.facts.Holds = work.ListHolds(events)
	w.log = w.moved(workBoardRead).Events(w.c.frame.eventsLog)
	w.board = w.moved(workBoardRead).Board(w.c.frame.board)

	moved := w.stories()
	var rows []work.ListRow
	for _, it := range work.ListItems(w.b) {
		r := work.ListRow{Item: it, Moved: moved[it.Slug], Unread: w.unread[it]}
		if it.Epic {
			r.Moved = work.Last(w.epic(it.Slug, moved), work.Movement{Unread: epics}) // a story of its own may be one of them
		}
		r.Owner = work.ListOwner(w.b, it, w.facts, w.owner[it])
		rows = append(rows, r)
	}
	work.ListSort(rows)
	return rows, nil
}

// folders is why the board's stories or epics could not be listed, which board takes as none there. It tells
// unread the same of the HLDs.
func (w *workWire) folders() error {
	for _, name := range []string{nextStories, nextEpics, workHLDs} {
		_, err := w.s.w.base.ReadDir(filepath.Join(w.c.frame.board, name)) // not the run's copy, which Glob made
		switch {
		case err == nil, errors.Is(err, fs.ErrNotExist):
		case name == workHLDs:
			w.r.unread("", "the HLDs: "+err.Error())
		default:
			return err
		}
	}
	return nil
}

// moved is the git and log reads of the movements, a git run that the deadline cuts named read.
func (w *workWire) moved(read string) work.MovedReads {
	return work.MovedReads{Repo: workRepo{Repo: refsRepo(w.end), w: w, read: read}, Store: w.c.store, Bound: workGitBound, Now: clock.Real}
}

// epic is the last movement of epic slug: its own file's commits and its open stories' movements.
func (w *workWire) epic(slug string, moved map[string]work.Movement) work.Movement {
	ms := []work.Movement{w.board.Of(work.MovedEpic + slug)}
	for _, it := range work.ListItems(w.b) {
		if !it.Epic && w.b.Stories[it.Slug].FM["epic"] == slug {
			ms = append(ms, moved[it.Slug])
		}
	}
	return work.Last(ms...)
}

// cut is err, or that the time ran out when the deadline ended the read, which it then names.
func (w *workWire) cut(read string, err error) error {
	if err == nil || w.end.Err() == nil {
		return err
	}
	w.s.w.cut(read)
	return errWaitsReadyCut
}

// agents fills the facts and panes with herdr's agents in this project's panes, or says why they are not known.
func (w *workWire) agents() {
	tsv, err := w.c.store.ReadFile(w.c.frame.agentsLog)
	if w.tsv = string(tsv); err != nil && !errors.Is(err, fs.ErrNotExist) {
		w.tsvErr = err
	}
	if !w.s.w.herdrEnv {
		w.facts.AgentsErr = workOutside
		return
	}
	list, err := w.s.agentList()
	if err != nil {
		w.facts.AgentsErr = workNoList
		if w.end.Err() != nil {
			w.facts.AgentsErr = "herdr's agents: " + errWaitsReadyCut.Error()
		}
		return
	}
	var has struct {
		Result struct{ Agents *[]json.RawMessage }
	}
	if json.Unmarshal([]byte(list), &has) == nil && has.Result.Agents == nil {
		w.facts.AgentsErr = workNoList // Listed takes it as no agent
		return
	}
	if err := w.panesErr(); err != nil {
		w.facts.AgentsErr = "which of herdr's panes are this project's: " + err.Error()
		return
	}
	agents, err := stalls.Listed([]byte(list), w.s.w.ownPanes())
	if err != nil {
		w.facts.AgentsErr = err.Error()
		return
	}
	if w.tsvErr != nil {
		w.facts.AgentsErr = "which of herdr's agents review: " + w.tsvErr.Error()
		return
	}
	w.panes = map[string]string{}
	for _, a := range agents {
		w.facts.Agents = append(w.facts.Agents, work.OwnerAgent{Name: a.Name, Status: a.Status, Review: stalls.IsReviewAgent(w.tsv, a.Name)})
		w.panes[a.Name] = w.s.w.agentField(a.Name, agentnames.FieldPane, false)
	}
}

// panesErr is why a tab record could not be read, which ownPanes leaves out. One that went since is none.
func (w *workWire) panesErr() error {
	dir := w.c.frame.project + nextTabRecords
	files, err := w.s.w.base.ReadDir(dir)
	for _, f := range files {
		if err == nil && !f.IsDir() {
			_, err = w.s.w.base.ReadFile(filepath.Join(dir, f.Name()))
		}
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// users fills the facts with the items `waits` gives as the user's. It leaves out a story blocked by
// another, a staged epic and a draft the lead sets active, which nobody asks the user about.
func (w *workWire) users() {
	w.facts.Users = map[work.OwnerItem]string{}
	holds, held := w.s.waitsHolds()
	rows, _, read := w.s.waitsItems(holds)
	for _, r := range rows {
		it := work.OwnerItem{Slug: r.Item.Slug, Epic: filepath.Base(filepath.Dir(r.Item.File)) == nextEpics}
		if !it.Epic && filepath.Base(filepath.Dir(r.Item.File)) != nextStories {
			continue // an HLD, or a stage PR of no one item
		}
		switch kind := r.Item.Kind; {
		case kind == next.WaitBlocked, kind == next.WaitStagedEpic, kind == next.WaitDraftEpic && !r.Item.Decision:
		case kind == next.WaitMergeUnread:
			w.owner[it] = "who merges its PRs: " + r.Item.Why
		case w.facts.Users[it] == "":
			w.facts.Users[it] = string(kind)
		}
	}
	if held && read {
		return
	}
	why := "all that waits on the user: " + strings.Join(slices.Compact(slices.Clone(w.s.w.warnings)), "; ")
	for _, it := range work.ListItems(w.b) {
		w.unread[it] = append(w.unread[it], why)
		if w.facts.Users[it] == "" { // it may be the user's all the same
			w.owner[it] = cmp.Or(w.owner[it], why)
		}
	}
}

// workStory is what one story's row takes from its checkout.
type workStory struct {
	slug, src string
	branch    work.Movement
}

// stories is each open story's last movement. It fills the facts with the stories' PRs on the way, and says
// why the owner of one whose PR was not read is not known.
func (w *workWire) stories() map[string]work.Movement {
	branches := w.branches()
	prs, unread := w.prs(branches)
	keep, keepErr := stallReadsKeep(w.c, stallReadsIO{herdr: herdr.Runner{Group: true, Ctx: w.end}, host: gh.Host{Group: true},
		repo: workRepo{Repo: refsRepo(w.end), w: w, read: workBuildersRead}, now: clock.Real})
	w.facts.PRs = map[string]work.OwnerPR{}
	moved := map[string]work.Movement{}
	for _, st := range branches {
		it, pr := work.OwnerItem{Slug: st.slug}, prs[st.slug]
		if why := unread[st.slug]; why != "" {
			pr.Unread = why
			pr.Moved = work.Last(pr.Moved, work.MovedPR{Unread: why}.Movement(clock.Real()))
		}
		w.owner[it] = cmp.Or(w.owner[it], pr.Unread)
		if pr.PR.URL != "" {
			w.facts.PRs[st.slug] = pr.PR
		}
		moved[st.slug] = work.Last(st.branch, w.board.Of(work.MovedStory+st.slug), w.log.Of(st.slug), pr.Moved, w.builder(st.slug, keep, keepErr))
	}
	return moved
}

// branches is each open story with its checkout and its branch's newest commit, one git read a checkout.
func (w *workWire) branches() []workStory {
	var out []workStory
	stacked := map[string]map[string][]string{} // by checkout
	for _, it := range work.ListItems(w.b) {
		if it.Epic {
			continue
		}
		fm := w.b.Stories[it.Slug].FM
		st := workStory{slug: it.Slug, src: w.r.checkout(fm["repo"])}
		if stacked[st.src] == nil {
			stacked[st.src] = map[string][]string{}
		}
		if on := strings.Fields(graph.SlugList(fm["stacked_on"])); len(on) > 0 {
			stacked[st.src][it.Slug] = on
		}
		out = append(out, st)
	}
	got := map[string]work.MovedSource{}
	for src, on := range stacked {
		got[src] = w.moved(workBranchesRead).Branches(src, w.base(src), on)
	}
	for i, st := range out {
		out[i].branch = got[st.src].Of(st.slug)
	}
	return out
}

// base is the name after origin/ of the base branch of the clone at src: the first of base_branches it has,
// or with none set the first of origin's own default, which only a clone knows, main and master. With none of
// them there it is the first all the same, whose read then says it is not there.
func (w *workWire) base(src string) string {
	bases := strings.Fields(w.c.frame.setting(baseBranchesKey))
	if len(bases) == 0 {
		bases = []string{"HEAD", "main", "master"}
	}
	repo := w.moved(workBranchesRead).Repo
	for _, b := range bases {
		got, err := repo.Run(iface.GitCall{Dir: src, Bound: workGitBound, Args: []string{"rev-parse", "-q", "--verify", "refs/remotes/origin/" + b}})
		if err == nil && got.Code == 0 {
			return b
		}
	}
	return bases[0]
}

// prs is what GitHub says of each story's PRs, and why it was not asked or did not answer, each by story. It
// reads each GitHub repo a story that may have a PR builds in or names one of, unless GitHub's budgets are
// both spent, which it asks before each.
func (w *workWire) prs(stories []workStory) (map[string]work.ListPR, map[string]string) {
	unread := map[string]string{}
	repos := map[string]string{}      // the name each repo is read by, by its name in lower case
	asks := map[string][]string{}     // the stories of each repo
	named := map[string][]string{}    // the stories whose prs: list each PR, by its URL
	lists := map[string]bool{}        // workPRKey of each PR a prs: lists
	origins := map[string][2]string{} // each checkout's repo, and why it has none
	ask := func(slug, repo string) {
		key := strings.ToLower(repo)
		if repos[key] == "" {
			repos[key] = repo
		}
		asks[key] = append(asks[key], slug)
	}
	for _, st := range stories {
		branched := !st.branch.At.IsZero() || len(st.branch.Unread) > 0 // with its branch unread it may have one
		if !work.ListHasPR(w.b, st.slug, branched) {
			continue
		}
		if _, ok := origins[st.src]; !ok {
			repo, why := w.origin(st.src)
			origins[st.src] = [2]string{repo, why}
		}
		if got := origins[st.src]; got[0] != "" {
			ask(st.slug, got[0])
		} else {
			unread[st.slug] = "its PR: " + got[1]
		}
		for _, url := range frontmatter.PRWords(w.b.Stories[st.slug].FM["prs"]) {
			if repo, number, ok := reconcile.PRKey(url); ok {
				named[url] = append(named[url], st.slug)
				lists[workPRKey(repo, number, st.slug)] = true
				ask(st.slug, repo)
			}
		}
	}
	home := map[string]string{} // the repo each story builds in, by story
	for _, st := range stories {
		home[st.slug] = strings.ToLower(origins[st.src][0])
	}
	var facts []work.PRsFacts
	for _, key := range slices.Sorted(maps.Keys(repos)) {
		got, err := w.repoPRs(repos[key], named)
		if err != nil {
			for _, slug := range asks[key] {
				unread[slug] = "its PR: " + err.Error()
			}
		}
		for _, f := range got {
			// Another repo's story/<slug> branch is no branch of this story, unless its prs: lists that PR.
			_, number, _ := reconcile.PRKey(f.URL)
			f.Slugs = slices.DeleteFunc(f.Slugs, func(slug string) bool { return home[slug] != key && !lists[workPRKey(key, number, slug)] })
			facts = append(facts, f)
		}
	}
	return work.ListPRs(facts, clock.Real()), unread
}

// workPRKey names story slug's line for PR number of repo in its prs:.
func workPRKey(repo, number, slug string) string {
	return strings.ToLower(repo) + "#" + number + " " + slug
}

// repoPRs is one repo's read: work.PRsRead, or why it was not made.
func (w *workWire) repoPRs(repo string, named map[string][]string) ([]work.PRsFacts, error) {
	if why := w.r.spent(float64(clock.Real().Unix())); why != "" {
		return nil, fmt.Errorf("%s: %s", repo, why)
	}
	got, err := work.PRsRead(w.end, gh.Host{Group: true}, repo, named)
	if w.end.Err() != nil && (err != nil || slices.ContainsFunc(got, func(f work.PRsFacts) bool { return f.Err != nil })) {
		w.s.w.cut(workPRsRead)
	}
	return got, err
}

// origin is the GitHub repo of the clone at src, or why there is none.
func (w *workWire) origin(src string) (repo, why string) {
	got, err := w.moved(workBranchesRead).Repo.Run(iface.GitCall{Dir: src, Bound: workGitBound, Args: []string{"remote", "get-url", "origin"}})
	switch {
	case err != nil:
		return "", "the origin of " + src + ": " + err.Error()
	case got.TimedOut || got.Code != 0:
		return "", src + " has no origin git could read"
	}
	if repo, ok := stalls.RepoOf(got.Stdout); ok {
		return repo, ""
	}
	return "", "the origin of " + src + " is not on GitHub"
}

// builder is when the story's builder was last active, by the stall rule's reads over all its sessions, and
// nothing for a story whose build never started. Its pane and its background tasks are read only while herdr lists it, or may.
func (w *workWire) builder(slug string, keep stallReadsKept, keepErr error) work.Movement {
	name := report.AgentName(slug)
	pane, live := w.panes[name]
	live = live && slices.ContainsFunc(w.facts.Agents, func(a work.OwnerAgent) bool { return a.Name == name && !a.Review })
	tree := w.trees[slug]
	if !live && !w.b.Started(slug) && tree == "" {
		return work.Movement{}
	}
	// fail is why no read of it can be made, "" when each can.
	fail := func() error {
		if w.end.Err() != nil {
			return w.cut(workBuildersRead, w.end.Err())
		}
		if _, ok := review.NameSlug(name, "", slices.Collect(maps.Keys(w.b.Stories))); !ok {
			return errors.New("another story's builder has that name too")
		}
		if stalls.IsReviewAgent(w.tsv, name) {
			return errors.New("the last agent of that name was a review agent")
		}
		return keepErr
	}
	said := func(err error) error {
		if err = w.cut(workBuildersRead, err); err != nil {
			return fmt.Errorf("%s: %w", name, err) // an epic's row gives its stories' reasons
		}
		return nil
	}
	var bg bool
	var bgErr error
	return work.MovedBuilder{
		Edits: func() (time.Time, error) {
			err := fail()
			if err == nil && tree != "" {
				err = errors.New(tree)
			}
			if err != nil || !w.b.Stories[slug].Worktree {
				return time.Time{}, said(err)
			}
			at, err := keep.held.Edits(slug)
			return at, said(err)
		},
		Session: func() (time.Time, error) {
			if err := fail(); err != nil {
				return time.Time{}, said(err)
			}
			at, err := keep.session(name)
			return at, said(err)
		},
		Tests: func() (bool, error) {
			err := fail()
			if err != nil || !live && w.facts.AgentsErr == "" {
				bgErr = err
				return false, said(err)
			}
			var on bool
			if on, bg, err, bgErr = keep.running(name, pane); !live {
				err = errors.New(w.facts.AgentsErr)
			}
			return on, said(err)
		},
		Background: func() (bool, error) { return bg, said(bgErr) },
	}.Movement(clock.Real)
}

// workRepo is a git whose run the deadline cut, or that would start past it, says so and is named read.
type workRepo struct {
	iface.Repo
	w    *workWire
	read string
}

// Run is Repo.Run.
func (r workRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if err := r.w.cut(r.read, r.w.end.Err()); err != nil {
		return iface.GitResult{}, err
	}
	got, err := r.Repo.Run(call)
	if (err != nil || got.TimedOut) && r.w.end.Err() != nil {
		return iface.GitResult{}, r.w.cut(r.read, r.w.end.Err())
	}
	return got, err
}
