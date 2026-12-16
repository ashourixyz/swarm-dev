package watch

import (
	"slices"
	"strconv"
	"strings"
)

// The watch-seen record kinds Head reads and adds, each followed by a space and what it is kept for:
// opened <repo>#<n>, conflict <sha>, done <sha>, queued <sha7> and stall <sha>.
const (
	headsOpenedKind   = "opened"
	headsConflictKind = "conflict"
	headsDoneKind     = "done"
	headsQueuedKind   = "queued"
	headsStallKind    = "stall"
)

// The mergeable states a read gives (watch_mergeable): Head says a conflict on headsConflicting, and
// judges a finished head for a queued line only on headsMergeable.
const (
	headsMergeable   = "MERGEABLE"
	headsConflicting = "CONFLICTING"
)

// headsShortSha is how many characters of a head's sha a queued record and a finished line keep.
const headsShortSha = 7

// headsFixMainPrefix starts a fix-main story's slug; headsReviewHead starts the findings file's line
// that names the head a review agent reviewed.
const (
	headsFixMainPrefix = "fix-main-"
	headsReviewHead    = "head: "
)

// HeadPR is one PR of a watch's poll, a row of its list, after watch_prs has kept only its heads.
type HeadPR struct {
	Repo   string // the repo's owner/name
	Number int
	Sha    string // the head's sha
	Branch string // the head branch, story/<slug>
	Age    int    // seconds since the PR last changed
}

// HeadRule is how Head judges a PR for one watch: the frame's settings, and the reads it makes, each
// only where a rule below uses it, as watch_prs makes them.
type HeadRule struct {
	// Scoped is a watch with --epic or --backlog (watch_prs' heads set): only it says opened lines.
	Scoped bool
	// AgentKinds is the frame's AGENT_KINDS, the kinds an agent builds, space-separated.
	AgentKinds string
	// StallSecs is WATCH_STALL_SECS: a head with no check run past it is said stalled.
	StallSecs int
	// Kind is the kind: of slug's story file as fm gives it, false when there is no such file.
	Kind func(slug string) (string, bool)
	// Reviews is the text of slug's findings file (.swarm/reviews/<slug>.md) and of its .head file,
	// each "" when the file is not there.
	Reviews func(slug string) (findings, head string)
	// BaseMerged is base_merged: sha is a head merge made by merging the base into slug's branch.
	BaseMerged func(slug, sha string) bool
	// Mergeable is watch_mergeable: the PR's MERGEABLE, CONFLICTING or UNKNOWN. Head reads it once.
	Mergeable func() string
	// Ladder is the ladder's red scan of the head (a story of the watch's own, in its own repo, on a
	// head no base merge made, through _ci-red-scan): true when it said a step-up and the watch
	// returns. Nil for a watch that runs no ladder.
	Ladder func() bool
	// Runs is the head's check runs, how many and how many not completed; false when the read
	// failed, which the caller says, and Head then judges the PR no further this poll.
	Runs func() (total, pending int, ok bool)
	// Queued is queued_line for the PR: its queued: or not checked: line, or "" for none.
	Queued func() string
}

// HeadResult is what Head found for one PR.
type HeadResult struct {
	Line   string   // the line to print, "" for none
	Add    []string // the records to append to watch-seen, in order
	Opened bool     // Line is the opened line, so the caller records the pr-opened event
	Return bool     // the watch returns: a line was said, or the ladder stepped up
}

// Head judges one PR of a watch's poll as watch_prs does, in its order, from seen (watch-seen's lines):
//
//   - opened, for a scoped watch, once per PR (opened <repo>#<n>): `<repo> #<n> <branch> opened`, when
//     headsOpenedDue holds;
//   - conflict, once per head (conflict <sha>), read unless the head is recorded conflicting, or done and
//     queued: `<repo> #<n> <branch> CONFLICTS with its base`;
//   - the ladder, when r.Ladder is set;
//   - a head recorded done: once (queued <sha7>), MERGEABLE, its queued line as r.Queued gives it, and
//     then nothing more;
//   - its check runs: all finished, it is recorded done, said `<repo> #<n> <branch> checks finished on
//     <sha7>`, or for a base-merged head recorded with no line;
//   - none at all past r.StallSecs, once per head (stall <sha>): `<repo> #<n> <branch> has had no checks
//     for <age>s`.
func Head(r HeadRule, pr HeadPR, seen []string) HeadResult {
	has := func(rec string) bool { return slices.Contains(seen, rec) }
	slug := strings.TrimPrefix(pr.Branch, mergedBranchPrefix)
	say := func(rec, what string) HeadResult {
		return HeadResult{Line: pr.Repo + " #" + strconv.Itoa(pr.Number) + " " + pr.Branch + " " + what, Add: []string{rec}, Return: true}
	}
	if opened := headsOpenedKind + " " + pr.Repo + "#" + strconv.Itoa(pr.Number); r.Scoped && !has(opened) && headsOpenedDue(r, slug, pr.Sha) {
		res := say(opened, "opened")
		res.Opened = true
		return res
	}
	short := pr.Sha[:min(len(pr.Sha), headsShortSha)]
	done, queued := has(headsDoneKind+" "+pr.Sha), has(headsQueuedKind+" "+short)
	mergeable := ""
	if !has(headsConflictKind+" "+pr.Sha) && !(done && queued) {
		if mergeable = r.Mergeable(); mergeable == headsConflicting {
			return say(headsConflictKind+" "+pr.Sha, "CONFLICTS with its base")
		}
	}
	if r.Ladder != nil && r.Ladder() {
		return HeadResult{Return: true}
	}
	if done {
		return headsQueued(r, queued, mergeable, short)
	}
	total, pending, ok := r.Runs()
	if !ok {
		return HeadResult{}
	}
	if total > 0 && pending == 0 {
		rec := headsDoneKind + " " + pr.Sha
		if r.BaseMerged(slug, pr.Sha) {
			return HeadResult{Add: []string{rec}}
		}
		return say(rec, "checks finished on "+short)
	}
	if stall := headsStallKind + " " + pr.Sha; total == 0 && pr.Age > r.StallSecs && !has(stall) {
		return say(stall, "has had no checks for "+strconv.Itoa(pr.Age)+"s")
	}
	return HeadResult{}
}

// headsQueued is Head on a head recorded done: its queued line, once per sha7, when the PR is
// MERGEABLE (read now unless the conflict check read it) and r.Queued gives one.
func headsQueued(r HeadRule, queued bool, mergeable, short string) HeadResult {
	if queued {
		return HeadResult{}
	}
	if mergeable == "" {
		mergeable = r.Mergeable()
	}
	if mergeable != headsMergeable {
		return HeadResult{}
	}
	q := r.Queued()
	if q == "" {
		return HeadResult{}
	}
	return HeadResult{Line: q, Add: []string{headsQueuedKind + " " + short}, Return: true}
}

// headsOpenedDue is opened_due: slug's story, if it has a file, is of a kind an agent builds; it is no
// fix-main story, which is in every conductor's scope; sha is no head merge made by merging the base in;
// and no review agent has reviewed or started on sha (the findings file's head: line, or the head the
// .head file holds).
func headsOpenedDue(r HeadRule, slug, sha string) bool {
	if kind, ok := r.Kind(slug); ok && kind != "" && !slices.Contains(strings.Fields(r.AgentKinds), kind) {
		return false
	}
	if strings.HasPrefix(slug, headsFixMainPrefix) || r.BaseMerged(slug, sha) {
		return false
	}
	findings, head := r.Reviews(slug)
	return !slices.Contains(strings.Split(findings, "\n"), headsReviewHead+sha) && strings.TrimRight(head, "\n") != sha
}
