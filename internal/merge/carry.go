package merge

import (
	"fmt"
	"strings"
)

// The review carry: whether a review passed on one head of a PR still holds for a later head whose
// only new commits merged the base in. It does when the PR's own diff is the same on both heads: `git
// diff-tree -r -z --no-renames --ignore-submodules=none <merge base> <head>`, each head read from its
// own merge base with the base, lists the same paths with the same modes, blob SHAs and status
// letters. A resolved conflict that kept the PR's lines as they were then carries the review, while a
// merge that changed a line of the PR's own, dropped a base line from a file the PR changes or added
// an edit does not. This is the test the lead makes before a force-push to a story branch.

// The space-separated fields of a raw diff-tree entry's head, in git's order, and how many there are.
const (
	carrySrcMode = iota // the source mode
	carryDstMode        // the destination mode
	carrySrcBlob        // the source blob SHA
	carryDstBlob        // the destination blob SHA
	carryStatus         // the status letter
	carryFields         // how many fields a head has
)

// carryPairLen is how many NUL-ended parts one entry takes: its head, then its path.
const carryPairLen = 2

// carryHeadMark starts every raw diff-tree entry's head.
const carryHeadMark = ":"

// DiffEntry is one changed path of a raw diff-tree list.
type DiffEntry struct {
	SrcMode, DstMode string // the path's mode before and after, 000000 where it is absent
	SrcBlob, DstBlob string // its blob SHA before and after, all zeros where it is absent
	Status           string // the status letter: A, D, M or T
	Path             string // the path, as git wrote it
}

// ParseDiffTree reads the raw output of `git diff-tree -r -z --no-renames`: for each changed path a
// head `:<src mode> <dst mode> <src blob> <dst blob> <status>`, then the path, each ended by a NUL. An
// empty output is an empty list. A head that is not of that form, a path with no head before it, an
// empty path, and a rename or copy entry (a second path, which --no-renames rules out) are errors.
func ParseDiffTree(raw string) ([]DiffEntry, error) {
	if raw == "" {
		return nil, nil
	}
	if !strings.HasSuffix(raw, "\x00") {
		return nil, fmt.Errorf("diff-tree's list does not end in a NUL")
	}
	parts := strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00")
	if len(parts)%carryPairLen != 0 {
		return nil, fmt.Errorf("diff-tree's list has a head with no path: %q", parts[len(parts)-1])
	}
	entries := make([]DiffEntry, 0, len(parts)/carryPairLen)
	for i := 0; i < len(parts); i += carryPairLen {
		head, path := parts[i], parts[i+1]
		f := strings.Fields(strings.TrimPrefix(head, carryHeadMark))
		if !strings.HasPrefix(head, carryHeadMark) || len(f) != carryFields {
			return nil, fmt.Errorf("diff-tree's entry head %q is not :<mode> <mode> <blob> <blob> <status>", head)
		}
		status := f[carryStatus] // outcome-scan: ok git diff-tree's raw entry head on stdout, no file's columns
		if len(status) != 1 || strings.ContainsAny(status, "RC") {
			return nil, fmt.Errorf("diff-tree's entry for %q has status %q, not one of A, D, M or T", path, status)
		}
		if path == "" {
			return nil, fmt.Errorf("diff-tree's entry %q has an empty path", head)
		}
		entries = append(entries, DiffEntry{
			SrcMode: f[carrySrcMode], DstMode: f[carryDstMode],
			SrcBlob: f[carrySrcBlob], DstBlob: f[carryDstBlob],
			Status: status, Path: path,
		})
	}
	return entries, nil
}

// CarryReview says whether a review of the head whose own diff is reviewed carries to the head whose own
// diff is head, each a list ParseDiffTree gave. It does, with why empty, when both list the same
// entries in the same order. Otherwise why names the first path, in git's order, where they part: one
// the new head no longer changes, one it now changes, or one whose change is not the same (its modes,
// blob SHAs or status letter).
func CarryReview(reviewed, head []DiffEntry) (carried bool, why string) {
	i, j := 0, 0
	for i < len(reviewed) && j < len(head) {
		a, b := reviewed[i], head[j]
		switch {
		case a.Path < b.Path:
			return false, "it no longer changes " + a.Path
		case a.Path > b.Path:
			return false, "it now changes " + b.Path
		case a != b:
			return false, "its change to " + a.Path + " is not the same"
		}
		i++
		j++
	}
	if i < len(reviewed) {
		return false, "it no longer changes " + reviewed[i].Path
	}
	if j < len(head) {
		return false, "it now changes " + head[j].Path
	}
	return true, ""
}
