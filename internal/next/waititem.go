package next

// waititem.go is what waits on the user as data: an item for each of WaitingOnUser's rows, with the
// parts a caller needs to link it, date it and say what it holds up. The rules that pick the items and
// write their rows are waitRun's in waiting.go, which both WaitItems and WaitingOnUser run.

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// WaitKind is what sort of wait a WaitItem is.
type WaitKind string

// The kinds of wait, in the order WaitingOnUser lists them.
const (
	WaitReady        WaitKind = "ready story"   // a ready story of a kind no agent builds
	WaitBlocked      WaitKind = "blocked story" // a blocked story
	WaitLaterStory   WaitKind = "later story"   // a later story
	WaitKept         WaitKind = "kept PR"       // a story in review that a close kept, not reviewed
	WaitMerge        WaitKind = "merge"         // a story's or epic's PRs, the user's to merge
	WaitMergeUnread  WaitKind = "merge unread"  // an item in review whose merge rows could not be read
	WaitLaterEpic    WaitKind = "later epic"    // a later epic
	WaitStagedEpic   WaitKind = "staged epic"   // a draft epic that waits for the stage before it
	WaitDraftEpic    WaitKind = "draft epic"    // any other draft epic, the user's or the lead's (Decision)
	WaitStagePR      WaitKind = "stage PR"      // an open stage board PR
	WaitDraftHLD     WaitKind = "draft hld"     // a draft HLD
	WaitPlanPR       WaitKind = "plan PR"       // an HLD's open plan board PR
	WaitFinishPR     WaitKind = "finish PR"     // an HLD's open finish board PR
	WaitUnplannedHLD WaitKind = "unplanned hld" // an HLD that cannot be planned
)

// The head branches of the board PRs a row names no PR for, and how a merge row's tags are read.
const (
	waitBranchPlan   = "board/plan-"   // + the HLD
	waitBranchFinish = "board/finish-" // + the HLD
	waitBranchStage  = "board/stage-v" // + the stage, its dots as dashes
	waitTagsEnd      = ": "            // ends a merge row's tags; its item's name follows
	waitTagsBetween  = ") ("           // parts two tags of a merge row
)

// WaitItem is one thing only the user can move.
//
//   - Slug is the story's, epic's or HLD's, or "v<x.y.z>" for a stage PR.
//   - File is its board file, "" for a stage PR, which is of no one item.
//   - URLs are the PRs the row names, in its order.
//   - Branch is the head branch of a board PR whose row names no PR: plan, finish and stage.
//   - Why is the reason in the row, without the brackets around it: a merge row's tags joined by ", "
//     ("costs money, protected path"), a ready story's kind, or "" for a row that gives none.
//   - Row is WaitingOnUser's row for it.
//   - HoldsUp is the slugs of what waits on it (graph.HoldsUp).
//   - Decision says the user has to decide or do something the board cannot go on without: a ready
//     story no agent builds, a draft epic or HLD that is theirs, a later epic and an HLD that cannot be
//     planned. A PR is no decision, nor is what the lead or a finished dependency moves.
type WaitItem struct {
	Kind     WaitKind
	Slug     string
	File     string
	URLs     []string
	Branch   string
	Why      string
	Row      string
	HoldsUp  []string
	Decision bool
}

// WaitItems is WaitingOnUser's rows as items, one each, in their order, with what each holds up.
// holds and given are WaitingOnUser's. Its error joins the rules' read errors and HoldsUp's.
func (d WaitDeps) WaitItems(holds string, given bool) ([]WaitItem, error) {
	w := d.waitRun()
	w.items(holds, given)
	for i, it := range w.out {
		if i > 0 && it.File == w.out[i-1].File { // one item's merge rows, side by side
			w.out[i].HoldsUp = w.out[i-1].HoldsUp
			continue
		}
		up, err := d.Graph.HoldsUp(it.File)
		w.r.note(err)
		w.out[i].HoldsUp = up
	}
	return w.out, w.r.joined()
}

// waitMergeItem is the item for one of MergeRows' rows for file: its tags and its PRs read from the row.
func waitMergeItem(file, row string) WaitItem {
	tags, prs, _ := strings.Cut(strings.TrimPrefix(row, mergeRowsRow), waitTagsEnd)
	return WaitItem{Kind: WaitMerge, Slug: readySlug(file), File: file, URLs: waitURLs(prs), Row: row,
		Why: strings.ReplaceAll(strings.Trim(tags, " ()"), waitTagsBetween, ", ")}
}

// waitURLs is the PR URLs in v, a prs: value or a merge row's text.
func waitURLs(v string) []string {
	var out []string
	for _, u := range frontmatter.PRWords(v) {
		if strings.HasPrefix(u, mergeRowsURL) {
			out = append(out, u)
		}
	}
	return out
}
