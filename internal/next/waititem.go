package next

// waititem.go is what waits on the user as data: an item for each of WaitingOnUser's rows, with the
// parts a caller needs to link it, date it and say what it holds up. The rules that pick the items and
// write their rows are waitRun's in waiting.go, which both WaitItems and WaitingOnUser run. WaitItems
// alone gives a refused merge (refused), since next's gate and the lead's queue read a story's merge
// rows, which its item stands in for.

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"time"
	"unicode"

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
	WaitRefused      WaitKind = "refused merge" // a story's PRs, whose merge Claude Code refused the swarm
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

// WaitRefusedLine starts the line a review agent's stop note has when Claude Code refused its merge. The
// reason Claude Code gave follows. The review brief tells the agent to write it (internal/brief), and refused
// reads it.
const WaitRefusedLine = "needs-user: merge refused by Claude Code:"

// What a refused merge is read from and how its row words it.
const (
	waitReviews      = "/.swarm/reviews/" // the review agents' files, under the project
	waitStopNote     = ".stop.md"         // ends a stop note's name, after the story's slug
	waitRefusedText  = ", Claude Code refused the swarm's merge, so it waits for your yes"
	waitRefusedNoWhy = "it gave no reason"
)

// WaitItem is one thing only the user can move.
//
//   - Slug is the story's, epic's or HLD's, or "v<x.y.z>" for a stage PR.
//   - File is its board file, "" for a stage PR, which is of no one item.
//   - URLs are the PRs the row names, in its order.
//   - Branch is the head branch of a board PR whose row names no PR: plan, finish and stage.
//   - Why is the reason in the row, without the brackets around it: a merge row's tags joined by ", "
//     ("costs money, protected path"), a ready story's kind, the reason Claude Code gave for a refused
//     merge, or "" for a row that gives none.
//   - Since is when a refused merge's note was written, zero when that cannot be read. It is zero for every
//     other kind, which WaitAges dates.
//   - Row is WaitingOnUser's row for it, and for a refused merge its own, which WaitingOnUser does not give.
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
	Since    time.Time
	Row      string
	HoldsUp  []string
	Decision bool
}

// WaitItems is WaitingOnUser's rows as items, one each, in their order, with what each holds up. A story
// whose merge Claude Code refused has one item for that, in place of its merge rows or its kept one, and no
// merge row of its epic names its PRs either.
// holds and given are WaitingOnUser's. Its error joins the rules' read errors and HoldsUp's.
func (d WaitDeps) WaitItems(holds string, given bool) ([]WaitItem, error) {
	w := d.waitRun()
	w.notes = true
	w.items(holds, given)
	w.out = waitRefusedOnce(w.out)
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

// refused is the item for the story in review at file, when its review agent's stop note says that Claude
// Code refused the merge, and false when it says no such thing. It counts at any head the PR has, and lists
// every PR of the story, as the note names none. A new review agent's start clears the note.
func (w *waitRun) refused(file, slug string) (WaitItem, bool) {
	st, note := w.d.Graph.Reader.Store, w.d.Graph.Reader.ProjectDir+waitReviews+slug+waitStopNote
	text, err := st.ReadFile(note)
	if errors.Is(err, fs.ErrNotExist) {
		return WaitItem{}, false
	}
	w.r.note(err)
	why, ok := waitRefusedWhy(string(text))
	if !ok {
		return WaitItem{}, false
	}
	urls := waitURLs(w.r.fm(file, waitKeyPRs))
	if len(urls) == 0 {
		return WaitItem{}, false
	}
	it := WaitItem{Kind: WaitRefused, Slug: slug, File: file, URLs: urls, Why: why,
		Row: "  refused merge: " + slug + " " + strings.Join(urls, " ") + waitRefusedText + " (" + why + ")"}
	info, err := st.Stat(note)
	w.r.note(err)
	if err == nil {
		it.Since = info.ModTime()
	}
	return it, true
}

// waitRefusedOnce is items with each refused merge's PRs taken out of every merge item, and a merge item left
// with none gone: a story's epic in review can list them too.
func waitRefusedOnce(items []WaitItem) []WaitItem {
	refused := map[string]bool{}
	for _, it := range items {
		if it.Kind == WaitRefused {
			for _, u := range it.URLs {
				refused[u] = true
			}
		}
	}
	var out []WaitItem
	for _, it := range items {
		gone := func(u string) bool { return refused[u] }
		if it.Kind == WaitMerge && slices.ContainsFunc(it.URLs, gone) {
			it.URLs = slices.DeleteFunc(it.URLs, gone)
			if len(it.URLs) == 0 {
				continue
			}
			// The row may hold prs: as the board has it, a list with commas, brackets and quotes.
			name, _, _ := strings.Cut(it.Row, mergeRowsURL)
			it.Row = strings.TrimRight(name, ` ["'`) + " " + strings.Join(it.URLs, " ")
		}
		out = append(out, it)
	}
	return out
}

// waitRefusedWhy is the reason on note's WaitRefusedLine, without the control characters an agent's text
// could put on the screen, and false for a note with no such line.
func waitRefusedWhy(note string) (string, bool) {
	for l := range strings.SplitSeq(note, "\n") {
		why, ok := strings.CutPrefix(strings.TrimSpace(l), WaitRefusedLine)
		if !ok {
			continue
		}
		why = strings.TrimSpace(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, why))
		if why == "" {
			why = waitRefusedNoWhy
		}
		return why, true
	}
	return "", false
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
