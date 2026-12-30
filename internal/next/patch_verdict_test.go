package next

import (
	"slices"
	"strings"
	"testing"
)

// The tag and epics the patch rule's cases read.
const (
	patchTestTag   = "v1.2.3"
	patchTestEpicA = "port-reports"
	patchTestEpicB = "port-merge"
)

// The kinds of change the cases are built from.
var (
	patchTestLoop  = PatchChange{Kind: PatchLoopFix}
	patchTestOther = PatchChange{Kind: PatchOtherFix}
	patchTestCarry = PatchChange{Kind: PatchCarried}
	patchTestPort1 = PatchChange{Kind: PatchPort, Group: 1}
	patchTestPort2 = PatchChange{Kind: PatchPort, Group: 2}
)

// The held lines the cases expect, written out whole.
const (
	patchTestHeldGroup1   = "release-held: port group 1 has open epics: port-reports, so its patch waits"
	patchTestHeldGroup1AB = "release-held: port group 1 has open epics: port-reports, port-merge, so its patch waits"
	patchTestHeldGroup2   = "release-held: port group 2 has open epics: port-merge, so its patch waits"
	patchTestHeld2of3     = "release-held: 2 of 3 fixes since v1.2.3, none loop: true: the patch waits (patch_batch)"
	patchTestHeldNoFix    = "release-held: no patch is named, as no change since v1.2.3 is from a fix: true story or bumps a dependency that ships"
	patchTestHeld1of3     = "release-held: 1 of 3 fixes since v1.2.3, none loop: true: the patch waits (patch_batch)"
)

// patchTestStep is the start lead-stop reads as a release step that keeps the turn going.
const patchTestStep = "release "

// TestPatchDecide runs the patch rule over each case. If someone names a patch for ports and carried
// changes alone, or stops counting carried changes towards the batch beside a fix, the no-fix and carried
// cases go red; if someone drops the loop fix's rule, the loop
// cases go red; if a finished group no longer names the patch, or an open one does, the group cases
// go red; if the batch count is off by one or ignored, the batch cases go red. Every case also fails
// when a held line starts "release ", which would keep the lead's turn going on a patch that waits.
func TestPatchDecide(t *testing.T) {
	group1Open := []PatchGroup{{Group: 1, Epics: []string{patchTestEpicA}}}
	cases := []struct {
		name      string
		in        PatchInput
		wantNamed bool
		wantHeld  []string
	}{
		{"batch-3-loop-fix", PatchInput{Changes: []PatchChange{patchTestLoop}, Batch: 3, Tag: patchTestTag}, true, nil},
		{"batch-3-two-fixes", PatchInput{Changes: []PatchChange{patchTestOther, patchTestOther}, Batch: 3, Tag: patchTestTag}, false, []string{patchTestHeld2of3}},
		{"batch-3-three-fixes", PatchInput{Changes: []PatchChange{patchTestOther, patchTestOther, patchTestOther}, Batch: 3, Tag: patchTestTag}, true, nil},
		{"batch-1-two-fixes", PatchInput{Changes: []PatchChange{patchTestOther, patchTestOther}, Batch: 1, Tag: patchTestTag}, true, nil},
		{"batch-1-one-fix", PatchInput{Changes: []PatchChange{patchTestOther}, Batch: 1, Tag: patchTestTag}, true, nil},
		{"batch-0-read-as-1", PatchInput{Changes: []PatchChange{patchTestOther}, Batch: 0, Tag: patchTestTag}, true, nil},
		{"no-fix-carried", PatchInput{Changes: []PatchChange{patchTestCarry, patchTestCarry, patchTestCarry}, Batch: 1, Tag: patchTestTag}, false, []string{patchTestHeldNoFix}},
		{"no-fix-group-open", PatchInput{Changes: []PatchChange{patchTestPort1, patchTestCarry}, Open: group1Open, Batch: 1, Tag: patchTestTag}, false, []string{patchTestHeldNoFix}},
		{"no-fix-group-gone", PatchInput{Changes: []PatchChange{patchTestPort1, patchTestPort1}, Batch: 1, Tag: patchTestTag}, false, []string{patchTestHeldNoFix}},
		{"batch-3-carried-beside-fix", PatchInput{Changes: []PatchChange{patchTestCarry, patchTestOther}, Batch: 3, Tag: patchTestTag}, false, []string{patchTestHeld2of3}},
		{"batch-3-two-carried-beside-fix", PatchInput{Changes: []PatchChange{patchTestCarry, patchTestCarry, patchTestOther}, Batch: 3, Tag: patchTestTag}, true, nil},
		{"group-1-two-epics-open", PatchInput{Changes: []PatchChange{patchTestPort1, patchTestOther}, Open: []PatchGroup{{Group: 1, Epics: []string{patchTestEpicA, patchTestEpicB}}}, Batch: 3, Tag: patchTestTag}, false, []string{patchTestHeldGroup1AB, patchTestHeld1of3}},
		{"group-1-last-epic-gone", PatchInput{Changes: []PatchChange{patchTestPort1, patchTestPort1, patchTestOther}, Batch: 3, Tag: patchTestTag}, true, nil},
		{"group-1-listed-with-no-epics", PatchInput{Changes: []PatchChange{patchTestPort1, patchTestOther}, Open: []PatchGroup{{Group: 1}}, Batch: 3, Tag: patchTestTag}, true, nil},
		{"group-1-open-beside-fix-batch-1", PatchInput{Changes: []PatchChange{patchTestPort1, patchTestOther}, Open: group1Open, Batch: 1, Tag: patchTestTag}, true, nil},
		{"batch-3-no-group-loop-fix-beside-fix", PatchInput{Changes: []PatchChange{patchTestOther, patchTestLoop}, Batch: 3, Tag: patchTestTag}, true, nil},
		{"batch-3-last-group-closing-beside-fix", PatchInput{Changes: []PatchChange{patchTestPort2, patchTestOther}, Open: group1Open, Batch: 3, Tag: patchTestTag}, true, nil},
		{"open-group-beside-loop-fix", PatchInput{Changes: []PatchChange{patchTestPort1, patchTestLoop}, Open: group1Open, Batch: 3, Tag: patchTestTag}, true, nil},
		{"open-groups-beside-fix-batch-3", PatchInput{Changes: []PatchChange{patchTestPort2, patchTestOther, patchTestPort1}, Open: []PatchGroup{{Group: 2, Epics: []string{patchTestEpicB}}, {Group: 1, Epics: []string{patchTestEpicA}}}, Batch: 3, Tag: patchTestTag}, false, []string{patchTestHeldGroup1, patchTestHeldGroup2, patchTestHeld1of3}},
		{"no-changes", PatchInput{Batch: 3, Tag: patchTestTag}, false, []string{patchTestHeldNoFix}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := PatchDecide(c.in)
			if got.Named != c.wantNamed {
				t.Errorf("Named = %v, want %v", got.Named, c.wantNamed)
			}
			if !slices.Equal(got.Held, c.wantHeld) {
				t.Errorf("Held = %q, want %q", got.Held, c.wantHeld)
			}
			for _, line := range got.Held {
				if strings.HasPrefix(line, patchTestStep) {
					t.Errorf("held line %q starts %q, so lead-stop would keep the turn going", line, patchTestStep)
				}
			}
		})
	}
}
