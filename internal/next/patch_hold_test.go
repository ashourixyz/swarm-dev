package next

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/release"
)

// The lines the patch hold's cases want. patchHoldTestStage is the stage's own release-held: line for
// the staged epic st (stage: v1.3.0, above the tag v1.2.0).
const (
	patchHoldTestGroup = "release-held: port group 1 has open epics: g1, so its patch waits"
	patchHoldTestStage = "release-held: v1.3.0, open epics: st, patches only"
	patchHoldTestBatch = "release-held: 2 of 3 fixes since v1.2.0, none loop: true: the patch waits (patch_batch)"
	patchHoldTestOne   = "release-held: 1 of 3 fixes since v1.2.0, none loop: true: the patch waits (patch_batch)"
	patchHoldTestNoFix = "release-held: no patch is named, as no change since v1.2.0 is from a fix: true story or bumps a dependency that ships"
	patchHoldTestPatch = "release v1.2.1 (patch)"
	patchHoldTestBare  = "release"
	patchHoldTestFixes = "fix-main-abc1234"
)

// patchHoldTestChange is one change since the tag: story/<Slug>'s merge, with the story file Lines
// planned before it and deleted by it, or with no Lines a fix-main build's merge (story/<Slug>), which
// has no story.
type patchHoldTestChange struct {
	Slug  string
	Lines []string
}

// patchHoldTestPort is a port: true story of g1, the group-1 epic.
func patchHoldTestPort(slug string) patchHoldTestChange {
	return patchHoldTestChange{Slug: slug, Lines: []string{"kind: code", "port: true", "epic: g1"}}
}

// patchHoldTestFix is a fix: true story, with loop: true when loop is set.
func patchHoldTestFix(slug string, loop bool) patchHoldTestChange {
	c := patchHoldTestChange{Slug: slug, Lines: []string{"kind: code", "fix: true"}}
	if loop {
		c.Lines = append(c.Lines, "loop: true")
	}
	return c
}

// patchHoldTestBuild makes the fixture: the tag's commit (v1.2.0), a board commit with the epics
// (each its slug and front-matter lines) and the changes' stories, then one commit for each change,
// pushed. The patch gate's memo says every change is a fix, so the arm reaches its patch places; gh
// pr list names each commit's merged PR, for PatchKinds' walk. The rig's counts are zero on return.
func patchHoldTestBuild(t *testing.T, epics [][]string, changes []patchHoldTestChange) *patchKindsTestRig {
	t.Helper()
	releaseTestUnsetGit(t)
	var steps [][]string
	for _, e := range epics {
		steps = append(steps, append([]string{"epic"}, e...))
	}
	for _, c := range changes {
		if c.Lines != nil {
			steps = append(steps, []string{"write", "docs/stories/" + c.Slug + ".md", patchKindsTestStory(c.Lines...)})
		}
	}
	steps = append(steps, []string{"commit"})
	heads := []string{"story/setup", "story/plan"}
	for i, c := range changes {
		steps = append(steps, []string{"write", "bin/c" + strconv.Itoa(i), c.Slug})
		if c.Lines != nil {
			steps = append(steps, []string{"rm", "docs/stories/" + c.Slug + ".md"})
		}
		steps = append(steps, []string{"commit"})
		heads = append(heads, "story/"+c.Slug)
	}
	steps = append(steps, []string{"push"})
	f := releaseTestBuild(t, t.TempDir(), releaseTestCase{Name: "patch-hold", Steps: steps, Memo: []string{}})
	commits := strings.Fields(f.git("rev-list", "--reverse", "--first-parent", releaseOrigin+releaseTestBase))
	if len(commits) != len(heads) {
		t.Fatalf("the fixture has %d commits; want %d", len(commits), len(heads))
	}
	var prs []map[string]any
	for i, c := range commits {
		prs = append(prs, map[string]any{"number": 10 + i, "headRefName": heads[i],
			"mergeCommit": map[string]string{"oid": c}, "author": map[string]string{"login": "someone"}})
	}
	list, err := json.Marshal(prs)
	if err != nil {
		t.Fatal(err)
	}
	return &patchKindsTestRig{f: f, list: list, cache: map[release.NonFixKey]string{},
		tag: release.OriginTag{Name: releaseTagPrefix + releaseTestVersion, Commit: commits[0]}}
}

// patchHoldTestG1 is the group-1 epic g1; patchHoldTestSt is st, the epic of the stage v1.3.0, a draft
// with no story.
var (
	patchHoldTestG1 = []string{"g1", "status: active", "group: 1"}
	patchHoldTestSt = []string{"st", "status: draft", "stage: v1.3.0"}
)

// patchHoldTestGone takes epic slug off the board, as its finish does, in the checkout alone: the
// board's open groups are read from the checkout, and the changes' epics at their bases.
func patchHoldTestGone(t *testing.T, g *patchKindsTestRig, slug string) {
	t.Helper()
	if err := os.Remove(filepath.Join(g.f.board, patchKindsEpics, slug+patchKindsExt)); err != nil {
		t.Fatal(err)
	}
}

// TestPatchHoldGroup runs the arm through both patch places, the bare patch (no staged epic) and a
// held stage's patch (st on the board, none of its work merged), with group-1 ports and one fix merged
// since the tag and patch_batch 3. While g1 is on the board the arm names no release and holds the patch on a line naming
// group 1 and g1, then the batch's line; with the stage, the stage's own line comes first. If someone drops the hold at
// either place, that place names the patch and goes red; if the stage's line is lost or the order
// changes, the stage case goes red. Once g1 has left the board, if the patch is not named, both go
// red.
func TestPatchHoldGroup(t *testing.T) {
	for _, tc := range []struct {
		name   string
		epics  [][]string
		held   string
		patch  string
		goneHd string
	}{
		{name: "the bare patch", epics: [][]string{patchHoldTestG1}, held: patchHoldTestGroup + "\n" + patchHoldTestOne, patch: patchHoldTestBare},
		{name: "a held stage's patch", epics: [][]string{patchHoldTestG1, patchHoldTestSt},
			held: patchHoldTestStage + "\n" + patchHoldTestGroup + "\n" + patchHoldTestOne, patch: patchHoldTestPatch, goneHd: patchHoldTestStage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changes := []patchHoldTestChange{patchHoldTestPort("p1"), patchHoldTestPort("p2"), patchHoldTestFix("f1", false)}
			g := patchHoldTestBuild(t, tc.epics, changes)
			got := Release(g.deps(), 3)
			if got.Lines != nil || got.Held != tc.held {
				t.Errorf("g1 open: got lines %q, held %q; want no lines, held %q", got.Lines, got.Held, tc.held)
			}
			patchHoldTestGone(t, g, "g1")
			got = Release(g.deps(), 3)
			if len(got.Lines) != 2 || got.Lines[0] != tc.patch || got.Held != tc.goneHd {
				t.Errorf("g1 gone: got lines %q, held %q; want %q and its why, held %q", got.Lines, got.Held, tc.patch, tc.goneHd)
			}
		})
	}
}

// TestPatchHoldNoFix runs both patch places with every kind of change a patch may hold but no fix: a port of
// a group whose epic is gone, a port of an epic with no group, a story PR with neither field (a tests-only
// change) and a fix-main build. The arm names no release at the default batch or a larger one, and says
// why. One fix: true story more, and the same range names the patch. If someone names a patch no fix is
// in, the first half goes red; if the rule holds a patch with a fix in it, the second does.
func TestPatchHoldNoFix(t *testing.T) {
	carried := []patchHoldTestChange{
		patchHoldTestPort("p1"),
		{Slug: "p2", Lines: []string{"kind: code", "port: true", "epic: e1"}},
		{Slug: "t1", Lines: []string{"kind: code"}},
		{Slug: patchHoldTestFixes},
	}
	for _, tc := range []struct {
		name  string
		epics [][]string
		stage string
		patch string
	}{
		{name: "the bare patch", epics: [][]string{patchHoldTestG1, {"e1", "status: active"}}, patch: patchHoldTestBare},
		{name: "a held stage's patch", epics: [][]string{patchHoldTestG1, {"e1", "status: active"}, patchHoldTestSt},
			stage: patchHoldTestStage, patch: patchHoldTestPatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := patchHoldTestBuild(t, tc.epics, carried)
			patchHoldTestGone(t, g, "g1")
			for _, batch := range []int{1, 3} {
				got := Release(g.deps(), batch)
				if want := patchHoldJoin(tc.stage, []string{patchHoldTestNoFix}); got.Lines != nil || got.Held != want {
					t.Errorf("no fix, batch %d: got lines %q, held %q; want no lines, held %q", batch, got.Lines, got.Held, want)
				}
			}
			g = patchHoldTestBuild(t, tc.epics, append(slices.Clone(carried), patchHoldTestFix("f1", false)))
			got := Release(g.deps(), 1)
			if len(got.Lines) != 2 || got.Lines[0] != tc.patch || got.Held != tc.stage {
				t.Errorf("a fix joined: got lines %q, held %q; want %q and its why, held %q", got.Lines, got.Held, tc.patch, tc.stage)
			}
		})
	}
}

// TestPatchHoldUnread cuts PatchKinds' gh list at both patch places. A failed kinds read must name
// no patch, and its line must name the failure. If someone reads the failure as no hold, the arm names
// the patch and this goes red; if the line drops the error, it goes red too.
func TestPatchHoldUnread(t *testing.T) {
	const why = "patch kinds: non_fix_change: gh pr list --repo " + releaseTestNWO + " --state merged gave no answer within 30 s"
	want := patchHoldUnread + releaseTagPrefix + releaseTestVersion + patchHoldUnreadTail + why
	for _, tc := range []struct {
		name  string
		epics [][]string
		held  string
	}{
		{name: "the bare patch", epics: [][]string{patchHoldTestG1}, held: want},
		{name: "a held stage's patch", epics: [][]string{patchHoldTestG1, patchHoldTestSt}, held: patchHoldTestStage + "\n" + want},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := patchHoldTestBuild(t, tc.epics, []patchHoldTestChange{patchHoldTestPort("p1")})
			g.ghCut = true
			got := Release(g.deps(), 1)
			if got.Lines != nil || got.Held != tc.held {
				t.Errorf("got lines %q, held %q; want no lines, held %q", got.Lines, got.Held, tc.held)
			}
		})
	}
}

// TestPatchHoldBatch runs the bare patch with patch_batch 3 and no group: epic. Two other fixes hold
// the patch on a `2 of 3` line; a fix-main build counts as another fix, so it and one fix say `2 of 3`
// too; one loop: true fix names the patch at once. If someone drops the batch, the first two name the
// patch and go red; if a fix-main build is not counted, it says `1 of 3`; if loop: true is not read,
// the last holds the patch.
func TestPatchHoldBatch(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changes []patchHoldTestChange
		held    string
	}{
		{name: "two other fixes", changes: []patchHoldTestChange{patchHoldTestFix("f1", false), patchHoldTestFix("f2", false)}, held: patchHoldTestBatch},
		{name: "a fix and a fix-main build", changes: []patchHoldTestChange{patchHoldTestFix("f1", false), {Slug: patchHoldTestFixes}}, held: patchHoldTestBatch},
		{name: "one loop fix", changes: []patchHoldTestChange{patchHoldTestFix("l1", true)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := patchHoldTestBuild(t, [][]string{{"e1", "status: active"}}, tc.changes)
			got := Release(g.deps(), 3)
			if tc.held != "" {
				if got.Lines != nil || got.Held != tc.held {
					t.Errorf("got lines %q, held %q; want no lines, held %q", got.Lines, got.Held, tc.held)
				}
				return
			}
			if len(got.Lines) != 2 || got.Lines[0] != patchHoldTestBare || got.Held != "" {
				t.Errorf("got lines %q, held %q; want the patch named and nothing held", got.Lines, got.Held)
			}
		})
	}
}

// TestPatchHoldDefault runs the arm with the default batch, 1, on a board with no group: epic and two
// other fixes. The patch is named, its kinds read through one gh call, and a second run on the unmoved base
// asks gh nothing. If someone drops the kinds' cache, every next makes the call and this goes red.
func TestPatchHoldDefault(t *testing.T) {
	g := patchHoldTestBuild(t, [][]string{{"e1", "status: active"}},
		[]patchHoldTestChange{patchHoldTestFix("f1", false), patchHoldTestFix("f2", false)})
	for i := range 2 {
		got := Release(g.deps(), 1)
		if len(got.Lines) != 2 || got.Lines[0] != patchHoldTestBare || got.Held != "" {
			t.Errorf("run %d: got lines %q, held %q; want the patch named and nothing held", i+1, got.Lines, got.Held)
		}
		if g.ghN != 1 {
			t.Errorf("run %d: %d gh calls in all; want 1", i+1, g.ghN)
		}
	}
}
