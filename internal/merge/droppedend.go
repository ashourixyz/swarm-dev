package merge

// droppedend.go is the rest of dropped_hold (bin/lib/merge.sh) once DroppedHold has decided, rule for
// rule: the refusal each outcome gives merge, and its hold kind. The bash read DroppedHold's answer
// back from the _dropped-hold entry, its line breaks made spaces; DroppedHoldEnd takes the outcome so.

import "time"

// DroppedHoldLines is the hold kind of a PR held for the base lines a merge of the base dropped.
const DroppedHoldLines = "dropped-lines"

// DroppedHoldEnd is the refusal dropped_hold gives merge for o, the hold's outcome on the story or PR
// target, and its hold kind: none for a pass, the refusal alone for a refuse, and a dropped-lines hold
// naming target for a held or unchecked PR. The item's record of the outcome is the caller's
// (ProtectedNote, when o.Note is set).
func DroppedHoldEnd(o DroppedHoldOutcome, target string) (refusal, hold string) {
	switch o.Kind {
	case DroppedHoldPass:
		return "", ""
	case DroppedHoldRefuse:
		return o.Text, ""
	case DroppedHoldHeld:
		return "held: " + target + " (" + o.Text + "); the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand", DroppedHoldLines
	}
	return "held: " + target + " (" + droppedHoldUncheck + o.Text + "); the user checks the merge by hand and merges it, or runs swarm.sh merge again", DroppedHoldLines
}

// ProtectedNote is protected_note [what]: the hold's record of its verdict on the item in review, keyed
// to the PR at the pinned head, what the path it changes, `unreadable: <why>` or dropped_hold's record;
// none drops the record. With no item (a --lead PR) it records nothing, and a write that fails warns.
func ProtectedNote(pr ProtectedHoldPR, io ProtectedHoldIO, what string) {
	protectedHoldNote(pr, io, what)
}

// MergedState is merged_state <pr> <repo>: the PR's state and merge commit, read up to MERGE_READS
// times, wait apart, until it reads MERGED with a full commit; unreadable when the last read failed.
func MergedState(d Deps, pr, repo string, wait time.Duration) (state, oid string) {
	return directState(d, DirectArgs{Repo: repo, PR: pr, ReadWait: wait})
}
