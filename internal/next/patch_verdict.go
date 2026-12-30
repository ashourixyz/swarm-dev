package next

// patch_verdict.go is the rule that says when next names a patch, once every change since the tag is a
// fix. PatchHold (patch_hold.go) asks it at the release arm's two patch places.
//
// It is pure: the changes, the open port groups, the batch size and the tag come in, and the answer
// and its release-held: lines go out. Reading each change's kind and each epic's group is the
// caller's.

import (
	"slices"
	"strconv"
	"strings"
)

// PatchKind is what a change since the tag is, for the patch rule.
type PatchKind int

const (
	// PatchOtherFix is a fix: true story with no loop: true, or a bot's bump of a dependency that ships.
	PatchOtherFix PatchKind = iota
	// PatchLoopFix is a fix: true story with loop: true, a fix to the swarm's own loop.
	PatchLoopFix
	// PatchPort is a port: true story whose epic carries a group.
	PatchPort
	// PatchCarried is a change a patch may hold but that never names one alone: a fix-main build, a
	// tests-only change, a bot's bump of what does not ship, or a port whose epic carries no group.
	PatchCarried
)

// PatchChange is one change since the tag. Group is the port group of a PatchPort change, and is
// not read for the other kinds.
type PatchChange struct {
	Kind  PatchKind
	Group int
}

// PatchGroup is one port group that epics on the board carry, with the slugs of those epics in the
// order the caller read them. A group with no slugs, or one not in the list at all, is finished.
type PatchGroup struct {
	Group int
	Epics []string
}

// PatchInput is the patch rule's input. Batch is how many other fixes and carried changes name a
// patch on their own; a value below 1 is read as 1, the setting's default. Tag is the last release tag, as v<x.y.z>.
type PatchInput struct {
	Changes []PatchChange
	Open    []PatchGroup
	Batch   int
	Tag     string
}

// PatchVerdict is the patch rule's answer. Named says next names a patch. Held is the release-held:
// lines of a patch that waits, one for each reason, and none when Named is true.
type PatchVerdict struct {
	Named bool
	Held  []string
}

// The release-held: lines of a patch that waits. None starts "release ", so lead-stop lets the turn
// end on them.
const (
	patchHeldPrefix    = "release-held: "
	patchHeldGroup     = "port group "
	patchHeldGroupOpen = " has open epics: "
	patchHeldGroupTail = ", so its patch waits"
	patchHeldBatchOf   = " of "
	patchHeldBatchTag  = " fixes since "
	patchHeldBatchTail = ", none loop: true: the patch waits (patch_batch)"
	patchHeldNoFix     = "no patch is named, as no change since "
	patchHeldNoFixTail = " is from a fix: true story or bumps a dependency that ships"
	patchEpicSep       = ", "
)

// PatchDecide is the patch rule, in order:
//   - with no loop fix and no other fix, no patch is named, whatever ports and carried changes merged:
//     it would restart every agent and change nothing for them;
//   - else any loop fix names the patch;
//   - else a group with a merged port and no epic left on the board names it;
//   - else at least Batch other fixes and carried changes name it;
//   - else no patch.
//
// With no fix, the one line says so. Any other patch that waits gives a line for each group with a
// merged port and open epics, in group order, and a line for the other fixes and carried changes, from 1
// to Batch-1 of them. A named patch carries every port merged so far, so it gives no line. With Batch 1,
// every fix names the patch at once.
func PatchDecide(in PatchInput) PatchVerdict {
	if !slices.ContainsFunc(in.Changes, patchIsFix) {
		return PatchVerdict{Held: []string{patchHeldPrefix + patchHeldNoFix + in.Tag + patchHeldNoFixTail}}
	}
	batch := max(in.Batch, 1)
	merged := []int{}
	others := 0
	for _, c := range in.Changes {
		switch c.Kind {
		case PatchLoopFix:
			return PatchVerdict{Named: true}
		case PatchPort:
			if !slices.Contains(merged, c.Group) {
				merged = append(merged, c.Group)
			}
		default:
			others++
		}
	}
	slices.Sort(merged)
	var held []string
	for _, g := range merged {
		epics := patchOpenEpics(in.Open, g)
		if len(epics) == 0 {
			return PatchVerdict{Named: true}
		}
		held = append(held, patchHeldPrefix+patchHeldGroup+strconv.Itoa(g)+patchHeldGroupOpen+strings.Join(epics, patchEpicSep)+patchHeldGroupTail)
	}
	if others >= batch {
		return PatchVerdict{Named: true}
	}
	if others > 0 {
		held = append(held, patchHeldPrefix+strconv.Itoa(others)+patchHeldBatchOf+strconv.Itoa(batch)+patchHeldBatchTag+in.Tag+patchHeldBatchTail)
	}
	return PatchVerdict{Held: held}
}

// patchIsFix is whether c changes something for the projects that take the patch.
func patchIsFix(c PatchChange) bool {
	return c.Kind == PatchLoopFix || c.Kind == PatchOtherFix
}

// patchOpenEpics is the slugs of the epics on the board that carry group g, all of them across
// entries that repeat g, or none when no entry names it.
func patchOpenEpics(open []PatchGroup, g int) []string {
	var epics []string
	for _, o := range open {
		if o.Group == g {
			epics = append(epics, o.Epics...)
		}
	}
	return epics
}
