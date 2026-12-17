// Package watch holds the rules of swarm.sh watch, ported from bin/lib/merge.sh's watch_prs: the binary's
// watch entry (cmd/swarm/watch.go) runs them.
package watch

import (
	"strconv"
	"strings"
)

// The watch-seen record kinds Merged reads and adds: a PR a scoped watch listed open, and the two ways
// it can leave the open list.
const (
	mergedOpenKind   = "open"
	mergedMergedKind = "merged"
	mergedClosedKind = "closed"
)

// The states a read of a PR gives that Merged acts on: the answers of the read's filter
// (cmd/swarm/watch_merged.go). Any other answer, such as open, changes nothing.
const (
	MergedStateMerged = "merged"
	MergedStateClosed = "closed"
)

// mergedOpenFields is how many fields an open record has: open <repo>#<n> <slug> <scope>.
const mergedOpenFields = 4

// mergedEndFields is how many fields a merged or closed record has: <kind> <repo>#<n>.
const mergedEndFields = 2

// A story PR's head branch starts with mergedBranchPrefix; a fix-main story's with mergedFixMainPrefix.
const (
	mergedBranchPrefix  = "story/"
	mergedFixMainPrefix = "story/fix-main-"
)

// mergedPullPrefix starts a PR's URL, before its <owner/repo>.
const mergedPullPrefix = "https://github.com/"

// MergeWatch is one scoped watch (--epic or --backlog) as Merged judges one repo's poll for it.
type MergeWatch struct {
	Repo  string   // the repo's owner/name
	Scope string   // the epic's slug, or - for the backlog
	Heads []string // the head branches the watch is for (story/<slug>), as watch_prs holds them
}

// MergeRow is one open PR of a poll's list: its number and its head branch.
type MergeRow struct {
	Number int
	Branch string
}

// MergeRows reads a poll's rows as watch_prs holds them, one PR a line, its number, head sha and head
// branch first. A line whose first field is no PR number, or with under three fields, is left out.
func MergeRows(text string) []MergeRow {
	var rows []MergeRow
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		if n, ok := mergedNumber(f[0]); ok {
			rows = append(rows, MergeRow{Number: n, Branch: f[2]})
		}
	}
	return rows
}

// mergedNumber is s as a PR number, true only for a whole number above 0 with nothing else in it.
func mergedNumber(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 || strconv.Itoa(n) != s {
		return 0, false
	}
	return n, true
}

// mergedPR is a PR of the repo an open record names for the watch's scope, by its number and slug.
type mergedPR struct {
	number int
	slug   string
}

// Merged judges one repo's poll for a scoped watch. rows is the repo's open-PR list and seen the lines
// of watch-seen. It gives the lines to print, `merged: <slug> <PR URL>` for each story PR of the watch
// that merged since a watch of its scope saw it open, and the records to add to watch-seen.
//
// Each listed PR whose branch is in the watch's heads, other than a fix-main story's (which is in every
// conductor's heads, so no one watch's to say), is recorded once as `open <repo>#<n> <slug> <scope>`.
// The record keeps the scope, so a later watch of that scope still finds the PR once the merge has
// deleted its story file and its branch has left the heads.
// Each PR recorded open for this scope that the list no longer shows, and that no merged or closed
// record ends, is read with state, in the order of its first record: merged, it is said and recorded
// `merged <repo>#<n>`; closed unmerged, it is recorded `closed <repo>#<n>`, never to be read again,
// even if it reopens later; a failed read (state's false) or any other state changes nothing, so the
// next poll reads it again. So each merge is said once, by whichever watch of the scope reads it first.
func Merged(w MergeWatch, rows []MergeRow, seen []string, state func(n int) (string, bool)) (lines, add []string) {
	prefix := w.Repo + "#"
	recorded := map[string]bool{}
	ended := map[int]bool{}
	var pending []mergedPR
	for _, l := range seen {
		f := strings.Fields(l)
		if len(f) < mergedEndFields || !strings.HasPrefix(f[1], prefix) {
			continue
		}
		n, ok := mergedNumber(strings.TrimPrefix(f[1], prefix))
		if !ok {
			continue
		}
		switch {
		case len(f) == mergedEndFields && (f[0] == mergedMergedKind || f[0] == mergedClosedKind):
			ended[n] = true
		case len(f) == mergedOpenFields && f[0] == mergedOpenKind && f[3] == w.Scope:
			recorded[strings.Join(f, " ")] = true
			pending = append(pending, mergedPR{number: n, slug: f[2]})
		}
	}
	heads := map[string]bool{}
	for _, h := range w.Heads {
		heads[h] = true
	}
	listed := map[int]bool{}
	for _, r := range rows {
		if !heads[r.Branch] || !strings.HasPrefix(r.Branch, mergedBranchPrefix) || strings.HasPrefix(r.Branch, mergedFixMainPrefix) {
			continue
		}
		listed[r.Number] = true
		rec := strings.Join([]string{mergedOpenKind, prefix + strconv.Itoa(r.Number), strings.TrimPrefix(r.Branch, mergedBranchPrefix), w.Scope}, " ")
		if !recorded[rec] {
			recorded[rec] = true
			add = append(add, rec)
		}
	}
	read := map[int]bool{}
	for _, p := range pending {
		if listed[p.number] || ended[p.number] || read[p.number] {
			continue
		}
		read[p.number] = true
		got, ok := state(p.number)
		if !ok {
			continue
		}
		pr := prefix + strconv.Itoa(p.number)
		switch got {
		case MergedStateMerged:
			add = append(add, mergedMergedKind+" "+pr)
			lines = append(lines, "merged: "+p.slug+" "+mergedPullPrefix+w.Repo+"/pull/"+strconv.Itoa(p.number))
		case MergedStateClosed:
			add = append(add, mergedClosedKind+" "+pr)
		}
	}
	return lines, add
}
