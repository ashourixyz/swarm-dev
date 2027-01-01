package next

// waiting.go is what only the user can move on the board: bin/lib/board.sh's waiting_on_user, which
// next's gate step and status print and the lead's queue reads. The rules build a WaitItem for each
// row (waititem.go), and WaitingOnUser gives the rows alone.
//
// Front matter is read through the Graph's frontmatter.Reader and the board's folders through its
// store, as ready.go reads them. A blocked story's reason is the Graph's BlockedWhy, a draft's lead
// ticket is epicguard's Draft.LeadWhy, an HLD's due is hld.PlanBoard.Due, an agreed: value is
// graph.SlugList's and today is clock.Today, the local date. The reads bash takes from across bin/lib
// (merge_rows with protected_holds and costs_tags, which mergerows.go ports, staged_draft, stage_worktrees, hld_blocked,
// hld_pr_open, epic_has_stories and is_escalated) come in as WaitDeps' funcs, so this file waits on no
// port of them.
//
// A read that fails is what bash prints an error for and reads as no value: the rule goes on with
// that, and returns every such error, joined, beside its rows.

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hld"
)

// The board's folder, the front matter and the values the waiting rules read.
const (
	waitHLDs          = "hld"
	waitKeyKept       = "kept"
	waitKeyPRs        = "prs"
	waitKeyAgreed     = "agreed"
	waitDraft         = "draft"
	waitBlocked       = "blocked"
	waitDeclined      = "declined"
	waitPlanKind      = "plan"
	waitFinishKind    = "finish"
	waitEpicName      = "epic "      // merge_rows' <name> for an epic: "epic <slug>"
	waitTodayLayout   = "2006-01-02" // date +%F
	waitReadSpaces    = " \t\n"      // the whitespace read splits on and trims
	waitBlockedUnread = "why it waits could not be read"
	waitMergeUnread   = "its merge rows could not be read"
	waitNotReviewed   = "not reviewed"
)

// WaitDeps is what WaitingOnUser reads. Graph reads the board's front matter, its folders (through
// Graph.Reader.Store) and each blocked story's reason. InRepo is bash's BOARD_IN_REPO = 1: a board
// inside the project's repo. AgentKinds is the frame's AGENT_KINDS, the kinds an agent builds,
// space-separated. Draft is the epic guard's read of a draft epic's lead ticket (draft_lead_why).
//
// The funcs are the board-state reads bash calls across bin/lib:
//   - MergeRows is merge_rows for every item in review at once, in their order: for each, its
//     "awaiting your merge" rows joined by newlines, with its costs_tags tag, "" for an item whose PRs
//     the swarm merges (MergeRows in mergerows.go). It reads protected_holds
//     once for them all, or, with given, takes holds as the caller read them;
//   - StagedDraft is staged_draft <epic file>...: a "<slug> <stage> <prev>" line for each staged draft;
//   - StageWorktrees is stage_worktrees: the x.y.z of each open stage board PR's worktree;
//   - HLDBlocked is hld_blocked <hld file>: why /plan-hld cannot plan the HLD, or "";
//   - HLDPROpen is hld_pr_open <hld name> <plan|finish>: the HLD's plan or finish board PR is open;
//   - EpicHasStories is epic_has_stories <epic>: a story counts in it;
//   - IsEscalated is is_escalated <story file>: a lead story lead_block handed on, the lead's to decide.
type WaitDeps struct {
	Graph      graph.Graph
	InRepo     bool
	AgentKinds string
	Draft      epicguard.Draft

	MergeRows      func(files []string, holds string, given bool) ([]string, error)
	StagedDraft    func(drafts []string) ([]string, error)
	StageWorktrees func() ([]string, error)
	HLDBlocked     func(file string) (string, error)
	HLDPROpen      func(name, kind string) bool
	EpicHasStories func(epic string) (bool, error)
	IsEscalated    func(file string) (bool, error)
}

// WaitingOnUser is `waiting_on_user [holds]`: one row for each board item only the user can move, in
// this order. First the stories, in board order: a ready story of a kind no agent builds, as
// "<kind>: <slug>" (an escalated one, IsEscalated, and one whose every **You:** step has a decision
// are the lead's and left out); a blocked one with its
// reason (Graph.BlockedWhy), or "why it waits could not be read" when it has none; a later one; a
// review one a close kept (kept:), with its PRs, as not reviewed; and any other review one through
// MergeRows. Then the epics, in board order: a later one with how it starts, an unasked plan
// (unasked_plan:) declined or made, and on a board in the repo an agreed: of today, which is no
// ticket, so it goes in a board PR first; a draft, as staged (StagedDraft), as the lead's to set active
// (Draft.LeadWhy) or as /epic's; and a review one through MergeRows. Then each open stage board PR
// (StageWorktrees), and the HLDs, in board order: a draft one, an open plan or finish board PR for an
// HLD due one (hld.PlanBoard.Due), or an HLD due a plan that HLDBlocked says cannot be planned.
//
// holds and given are bash's [holds]: with given, holds is protected_holds' output as the caller read
// it, so its rows and the caller's own lines agree. Every review item goes to one MergeRows call, so
// the holds are read once for them all. An item MergeRows gives "" for has no row: the swarm merges
// its PRs. An item it gives no entry for, a read that failed, is "review: <name> (its merge rows could
// not be read)", never left out, and never a merge row a reader of them could merge.
//
// It reads nothing of what an item holds up, nor the review agents' stop notes, which WaitItems adds, so
// neither the cost nor an error of those reads reaches next or the lead's queue.
func (d WaitDeps) WaitingOnUser(holds string, given bool) ([]string, error) {
	w := d.waitRun()
	w.items(holds, given)
	var rows []string
	for _, it := range w.out {
		rows = append(rows, it.Row)
	}
	return rows, w.r.joined()
}

// waitRun is one WaitingOnUser or WaitItems call: the ready rules' reads and their errors, and the
// items so far. notes says to give a refused merge its item (refused).
type waitRun struct {
	d     WaitDeps
	r     *readyRun
	out   []WaitItem
	dues  map[string]string
	notes bool
}

func (d WaitDeps) waitRun() *waitRun {
	return &waitRun{d: d, r: ReadyDeps{Graph: d.Graph, AgentKinds: d.AgentKinds}.readyRun()}
}

// items adds every item, in the order WaitingOnUser gives, all but what each holds up.
func (w *waitRun) items(holds string, given bool) {
	stories := w.r.board(readyStories)
	epics := w.r.board(readyEpics)
	sts := make([]string, len(stories))
	kepts := make([]string, len(stories))
	var blocked, rev, drafts []string
	for i, f := range stories {
		sts[i] = w.r.fm(f, readyKeyStatus)
		switch sts[i] {
		case waitBlocked:
			blocked = append(blocked, f)
		case readyReview:
			// A story a close kept (its PR not reviewed) is not one to merge yet.
			kepts[i] = w.getFM(f, waitKeyKept)
			if kepts[i] == "" {
				rev = append(rev, f)
			}
		}
	}
	ests := make([]string, len(epics))
	for i, f := range epics {
		ests[i] = w.r.fm(f, readyKeyStatus)
		switch ests[i] {
		case waitDraft:
			drafts = append(drafts, f)
		case readyReview:
			rev = append(rev, f)
		}
	}
	staged := w.staged(drafts)
	whys := w.whys(blocked)
	rows := w.mergeRows(rev, holds, given)
	nb, r := 0, 0
	for i, f := range stories {
		slug := readySlug(f)
		switch sts[i] {
		case readyReady:
			kind := w.r.fm(f, readyKeyKind)
			if !w.r.agentKind(kind) && !w.escalated(f) && !w.decided(f) {
				w.add(WaitItem{Kind: WaitReady, Slug: slug, File: f, Why: kind, Decision: true, Row: "  " + kind + ": " + slug})
			}
		case waitBlocked:
			w.add(WaitItem{Kind: WaitBlocked, Slug: slug, File: f, Why: whys[nb], Row: "  blocked: " + slug + " (" + whys[nb] + ")"})
			nb++
		case readyLater:
			w.add(WaitItem{Kind: WaitLaterStory, Slug: slug, File: f, Row: "  later story: " + slug})
		case readyReview:
			if w.notes {
				if it, ok := w.refused(f, slug); ok {
					w.add(it)
					if kepts[i] == "" {
						r++ // past its merge rows, which this item stands in for
					}
					continue
				}
			}
			if kepts[i] != "" {
				prs := w.r.fm(f, waitKeyPRs)
				w.add(WaitItem{Kind: WaitKept, Slug: slug, File: f, URLs: waitURLs(prs), Why: waitNotReviewed,
					Row: "  kept: " + slug + " " + prs + " (" + waitNotReviewed + ")"})
				continue
			}
			w.addMerge(f, rows, r)
			r++
		}
	}
	for i, f := range epics {
		slug := readySlug(f)
		switch ests[i] {
		case readyLater:
			when := w.laterWhen(f, slug)
			w.add(WaitItem{Kind: WaitLaterEpic, Slug: slug, File: f, Why: when, Decision: true, Row: "  later epic: " + slug + " (" + when + ")"})
		case waitDraft:
			w.add(w.draft(f, slug, staged))
		case readyReview:
			w.addMerge(f, rows, r)
			r++
		}
	}
	// Every stage PR's worktree, its epics drafts or not: once the PR merges they are active, and the
	// row is what leads the lead to board-pr done.
	stages, err := w.d.StageWorktrees()
	w.r.note(err)
	for _, s := range stages {
		if s != "" {
			w.add(WaitItem{Kind: WaitStagePR, Slug: "v" + s, Row: "  stage PR awaiting merge: v" + s,
				Branch: waitBranchStage + strings.ReplaceAll(s, stageVersionSep, stageWorktreeSep)})
		}
	}
	w.hlds()
}

func (w *waitRun) add(it WaitItem) { w.out = append(w.out, it) }

// addMerge adds the r-th review item's merge rows, an item each: none when MergeRows gave "" for it,
// and one that says so when it gave no entry.
func (w *waitRun) addMerge(file string, rows []string, r int) {
	if r >= len(rows) {
		name := readySlug(file)
		if strings.HasPrefix(file, w.d.Graph.Reader.Board+"/"+readyEpics+"/") {
			name = waitEpicName + name
		}
		w.add(WaitItem{Kind: WaitMergeUnread, Slug: readySlug(file), File: file, Why: waitMergeUnread,
			Row: "  review: " + name + " (" + waitMergeUnread + ")"})
		return
	}
	if rows[r] == "" {
		return
	}
	for _, row := range strings.Split(rows[r], "\n") {
		w.add(waitMergeItem(file, row))
	}
}

// getFM is `$(get_fm <file> <key>)`: frontmatter's GetFM with its trailing newlines dropped.
func (w *waitRun) getFM(file, key string) string {
	out, _, err := w.d.Graph.Reader.GetFM(file, key)
	w.r.note(err)
	return strings.TrimRight(string(out), "\n")
}

func (w *waitRun) escalated(file string) bool {
	yes, err := w.d.IsEscalated(file)
	w.r.note(err)
	return yes
}

// decided is true for a story whose every **You:** step has a decision (frontmatter.Reader.Decided):
// the lead's to run, which next's lead line names with its decisions. A read that fails is undecided.
func (w *waitRun) decided(file string) bool {
	d, err := w.d.Graph.Reader.Decided(file)
	w.r.note(err)
	return d != ""
}

// staged is StagedDraft over the drafts, none when there are none.
func (w *waitRun) staged(drafts []string) []string {
	if len(drafts) == 0 {
		return nil
	}
	lines, err := w.d.StagedDraft(drafts)
	w.r.note(err)
	return lines
}

// whys is each blocked story's reason, in their order: BlockedWhy's, or waitBlockedUnread for none.
func (w *waitRun) whys(blocked []string) []string {
	out := make([]string, len(blocked))
	for i, f := range blocked {
		why, err := w.d.Graph.BlockedWhy(f)
		w.r.note(err)
		if why == "" {
			why = waitBlockedUnread
		}
		out[i] = why
	}
	return out
}

// mergeRows is MergeRows over every review item at once.
func (w *waitRun) mergeRows(rev []string, holds string, given bool) []string {
	if len(rev) == 0 {
		return nil
	}
	rows, err := w.d.MergeRows(rev, holds, given)
	w.r.note(err)
	return rows
}

// laterWhen is a later epic's reason, which its row gives in brackets. Going active needs a ticket
// (epic_unticketed): on the user's go the lead writes agreed: <today> in the edit that sets it active,
// as /epic does. On a board in the repo, one agreed and parked today has that date at the base already,
// which is no ticket, so its agreed: line goes in a board PR first. A board outside the repo has no
// board PR and no guard.
func (w *waitRun) laterWhen(file, slug string) string {
	when := w.r.fm(file, readyKeyUnasked)
	start := "set it active with agreed: <today> to start it"
	if agreed := w.getFM(file, waitKeyAgreed); w.d.InRepo && agreed != "" && w.agreedToday(agreed) {
		start = "it was agreed today, so drop its agreed: line in one board PR, then set it active with agreed: <today> in the next"
	}
	switch {
	case when == "":
		return start
	case strings.HasPrefix(when, waitDeclined):
		return "its unasked plan was " + when
	}
	has, err := w.d.EpicHasStories(slug)
	w.r.note(err)
	if has {
		return "planned unasked on " + when + "; " + start
	}
	return "planned unasked on " + when + ", no stories yet; run /plan-epic " + slug + " again if that plan stopped"
}

// agreedToday is `[[ "$(slug_list <agreed>)" == "$(date +%F)" ]]`: the value's slugs are today's
// local date. A clock that cannot be read is no day.
func (w *waitRun) agreedToday(agreed string) bool {
	today, err := clock.Today()
	if err != nil {
		w.r.note(err)
		return false
	}
	return graph.SlugList(agreed) == today.Format(waitTodayLayout)
}

// draft is a draft epic's item. A staged draft is the lead's to set active once the stage before it
// is tagged (next's stage step), and one the epic guard would let go active unagreed
// (Draft.LeadWhy) is the lead's too; any other goes through /epic, and is the user's decision.
func (w *waitRun) draft(file, slug string, staged []string) WaitItem {
	for _, l := range staged {
		s, stage, prev := waitRead3(l)
		if s == slug && stage != "" {
			why := "stage v" + stage + ", after v" + prev
			return WaitItem{Kind: WaitStagedEpic, Slug: slug, File: file, Why: why, Row: "  staged epic: " + slug + ", " + why}
		}
	}
	if why := w.d.Draft.LeadWhy(file); why != "" {
		return WaitItem{Kind: WaitDraftEpic, Slug: slug, File: file, Why: why, Row: "  draft epic: " + slug + ", the lead sets it active (" + why + ")"}
	}
	return WaitItem{Kind: WaitDraftEpic, Slug: slug, File: file, Decision: true, Row: "  draft epic: " + slug + ", run /epic " + slug}
}

// waitRead3 is `read -r a b rest <<< <line>`: the line's first two words and the rest, the whitespace
// around each trimmed.
func waitRead3(line string) (a, b, rest string) {
	line = strings.Trim(line, waitReadSpaces)
	a, line, _ = strings.Cut(line, " ")
	line = strings.TrimLeft(line, waitReadSpaces)
	b, rest, _ = strings.Cut(line, " ")
	return a, b, strings.TrimLeft(rest, waitReadSpaces)
}

// hlds adds the HLD items. The dues are read only once an HLD that is no draft needs them, and then for
// every HLD on the board, as hlds_due reads them.
func (w *waitRun) hlds() {
	files := w.r.board(waitHLDs)
	for _, f := range files {
		slug := readySlug(f)
		if w.r.fm(f, readyKeyStatus) == waitDraft {
			w.add(WaitItem{Kind: WaitDraftHLD, Slug: slug, File: f, Decision: true, Row: "  draft hld: " + slug + ", run /hld " + slug})
			continue
		}
		due := w.due(files, f)
		switch {
		case due == hld.DuePlan && w.d.HLDPROpen(slug, waitPlanKind):
			w.add(WaitItem{Kind: WaitPlanPR, Slug: slug, File: f, Branch: waitBranchPlan + slug, Row: "  plan PR awaiting merge: " + slug})
		case due == hld.DueFinish && w.d.HLDPROpen(slug, waitFinishKind):
			w.add(WaitItem{Kind: WaitFinishPR, Slug: slug, File: f, Branch: waitBranchFinish + slug, Row: "  finish PR awaiting merge: " + slug})
		case due == hld.DuePlan:
			why, err := w.d.HLDBlocked(f)
			w.r.note(err)
			if why != "" {
				w.add(WaitItem{Kind: WaitUnplannedHLD, Slug: slug, File: f, Why: why, Decision: true, Row: "  hld cannot be planned: " + slug + ", " + why})
			}
		}
	}
}

// due is hld.PlanBoard.Due's answer for <file>, read for every file at the first call.
func (w *waitRun) due(files []string, file string) string {
	if w.dues == nil {
		w.dues = make(map[string]string, len(files))
		b := hld.PlanBoard{Reader: w.d.Graph.Reader, InRepo: w.d.InRepo}
		for _, f := range files {
			d, err := b.Due(f)
			w.r.note(err)
			w.dues[f] = d
		}
	}
	return w.dues[file]
}
