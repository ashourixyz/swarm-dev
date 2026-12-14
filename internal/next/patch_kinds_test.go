package next

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// patchKindsTestDependabot is the dependabot login gh pr list names.
const patchKindsTestDependabot = "app/dependabot"

// patchKindsTestHead is each commit's merged PR head on the fixture's main, oldest first: the tag's
// commit, the board PR that plans the stories, then one change each, and a board-only edit last.
var patchKindsTestHeads = []string{
	"story/setup",
	"story/plan",
	"story/loop-fix",
	"story/port-grouped",
	"story/port-plain",
	"story/fix-main-abc1234",
	"story/tests-only",
	"dependabot/go_modules/x",
	"story/late-loop",
	"story/late-edit",
}

// patchKindsTestWant is the kinds of the fixture's seven changes: a loop fix, a port of a group-2
// epic, a port of an epic with no group:, a fix-main build, a tests-only change, a bot bump, and a
// fix whose loop: true was added on the board after its merge.
var patchKindsTestWant = []PatchChange{
	{Kind: PatchLoopFix}, {Kind: PatchPort, Group: 2}, {Kind: PatchOtherFix}, {Kind: PatchOtherFix},
	{Kind: PatchOtherFix}, {Kind: PatchOtherFix}, {Kind: PatchOtherFix},
}

// patchKindsTestRepo is the real git with each call counted. The calls whose arguments, joined by a
// blank, hold fail are cut at their bound, or with failCode set exit with it.
type patchKindsTestRepo struct {
	git.Repo
	calls    *int
	fail     string
	failCode int
}

func (r patchKindsTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	*r.calls++
	if r.fail != "" && strings.Contains(strings.Join(call.Args, " "), r.fail) {
		if r.failCode != 0 {
			return iface.GitResult{Code: r.failCode}, nil
		}
		return iface.GitResult{Code: -1, TimedOut: true}, nil
	}
	return r.Repo.Run(call)
}

// patchKindsTestHost is a gh that answers gh pr list with list, counting each call; cut makes each
// call cut short at its bound.
type patchKindsTestHost struct {
	list  []byte
	calls *int
	cut   bool
}

func (h patchKindsTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls++
	if h.cut {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	if len(args) < 2 || args[0] != "pr" || args[1] != "list" {
		return iface.GhResult{Exit: 1}
	}
	return iface.GhResult{Stdout: h.list}
}

// patchKindsTestReads is the board's reads (releaseTestReads) with the gate's cache in a map.
type patchKindsTestReads struct {
	releaseTestReads
	cache map[release.NonFixKey]string
}

func (r patchKindsTestReads) NonFixGet(k release.NonFixKey) (string, bool) {
	v, ok := r.cache[k]
	return v, ok
}

func (r patchKindsTestReads) NonFixPut(k release.NonFixKey, answer string) { r.cache[k] = answer }

// patchKindsTestStory is a story file's text with lines as its front matter. (releaseTestRepo's
// story step writes under storys/, so the fixture writes its stories as files.)
func patchKindsTestStory(lines ...string) string {
	return "---\n" + strings.Join(lines, "\n") + "\n---\n\n# story"
}

// patchKindsTestRig is the fixture with its fakes and their counts.
type patchKindsTestRig struct {
	f             *releaseTestRepo
	tag           release.OriginTag
	list          []byte
	cache         map[release.NonFixKey]string
	gitN, ghN     int
	gitFail       string
	gitFailCode   int
	ghCut         bool
	commits, keys []string
}

// patchKindsTestBuild makes the fixture: the tag's commit, a board commit with two epics (port-two
// with group: 2, plain with none) and the stories, then one change each for the heads above, each
// story PR deleting its story file but late-loop, whose file a board-only commit then gives loop: true.
func patchKindsTestBuild(t *testing.T) *patchKindsTestRig {
	t.Helper()
	releaseTestUnsetGit(t)
	steps := [][]string{
		{"epic", "port-two", "status: active", "group: 2"},
		{"epic", "plain", "status: active"},
		{"write", "docs/stories/loop-fix.md", patchKindsTestStory("kind: code", "fix: true", "loop: true")},
		{"write", "docs/stories/port-grouped.md", patchKindsTestStory("kind: code", "port: true", "epic: port-two")},
		{"write", "docs/stories/port-plain.md", patchKindsTestStory("kind: code", "port: true", "epic: plain")},
		{"write", "docs/stories/late-loop.md", patchKindsTestStory("kind: code", "fix: true")},
		{"commit"},
		{"write", "bin/loop", "loop"}, {"rm", "docs/stories/loop-fix.md"}, {"commit"},
		{"write", "bin/port1", "port1"}, {"rm", "docs/stories/port-grouped.md"}, {"commit"},
		{"write", "bin/port2", "port2"}, {"rm", "docs/stories/port-plain.md"}, {"commit"},
		{"write", "bin/fixmain", "fixmain"}, {"commit"},
		{"write", "tests/x_test.sh", "x"}, {"commit"},
		{"write", "go.mod", "module x"}, {"commit"},
		{"write", "bin/late", "late"}, {"commit"},
		{"write", "docs/stories/late-loop.md", patchKindsTestStory("kind: code", "fix: true", "loop: true")}, {"commit"},
		{"push"},
	}
	f := releaseTestBuild(t, t.TempDir(), releaseTestCase{Name: "patch-kinds", Steps: steps})
	g := &patchKindsTestRig{f: f, cache: map[release.NonFixKey]string{}}
	g.commits = strings.Fields(f.git("rev-list", "--reverse", "--first-parent", releaseOrigin+releaseTestBase))
	if len(g.commits) != len(patchKindsTestHeads) {
		t.Fatalf("the fixture has %d commits; want %d", len(g.commits), len(patchKindsTestHeads))
	}
	g.tag = release.OriginTag{Name: releaseTagPrefix + releaseTestVersion, Commit: g.commits[0]}
	type pr struct {
		Number      int               `json:"number"`
		HeadRefName string            `json:"headRefName"`
		MergeCommit map[string]string `json:"mergeCommit"`
		Author      map[string]string `json:"author"`
	}
	var prs []pr
	for i, c := range g.commits {
		author := "someone"
		if strings.HasPrefix(patchKindsTestHeads[i], "dependabot/") {
			author = patchKindsTestDependabot
		}
		prs = append(prs, pr{Number: 10 + i, HeadRefName: patchKindsTestHeads[i],
			MergeCommit: map[string]string{"oid": c}, Author: map[string]string{"login": author}})
	}
	b, err := json.Marshal(prs)
	if err != nil {
		t.Fatal(err)
	}
	g.list = b
	return g
}

// deps is the release.Deps PatchKinds runs with: the counted git and gh, and the board's reads.
func (g *patchKindsTestRig) deps() release.Deps {
	return release.Deps{
		Repo: patchKindsTestRepo{calls: &g.gitN, fail: g.gitFail, failCode: g.gitFailCode}, Host: patchKindsTestHost{list: g.list, calls: &g.ghN, cut: g.ghCut},
		Store: store.Files{}, Clock: func() time.Time { return time.Unix(releaseTestEpoch, 0) },
		Reads: patchKindsTestReads{
			releaseTestReads: releaseTestReads{fm: frontmatter.Reader{Store: store.Files{}, Board: g.f.board, ProjectDir: g.f.dir}},
			cache:            g.cache,
		},
		ProjectDir: g.f.dir, Board: g.f.board, BoardRel: g.f.rel, BoardInRepo: true,
		Excludes: []string{":(exclude)" + g.f.rel}, ReportSeconds: "30",
	}
}

// TestPatchKinds reads the fixture's seven changes. If someone reads a kind from the board now and
// not at the change's base, late-loop reads as a loop fix and this goes red; if a port's group is not
// read from its epic, or a fix-main, tests-only or bot head is read as anything but another fix, its
// row goes red. The board's open groups are port-two's group 2.
func TestPatchKinds(t *testing.T) {
	g := patchKindsTestBuild(t)
	got, err := PatchKinds(g.deps(), g.tag, releaseTestBase, 1)
	if err != nil {
		t.Fatalf("PatchKinds: %v", err)
	}
	if !got.Read {
		t.Fatal("PatchKinds read nothing with a group: epic on the board")
	}
	if !slices.Equal(got.Changes, patchKindsTestWant) {
		t.Errorf("kinds = %v; want %v", got.Changes, patchKindsTestWant)
	}
	open := []PatchGroup{{Group: 2, Epics: []string{"port-two"}}}
	if len(got.Open) != 1 || got.Open[0].Group != 2 || !slices.Equal(got.Open[0].Epics, open[0].Epics) {
		t.Errorf("open = %v; want %v", got.Open, open)
	}
	if g.ghN != 1 {
		t.Errorf("gh calls = %d; want 1", g.ghN)
	}
}

// TestPatchKindsAtBase checks late-loop, whose loop: true was added on the board after its merge,
// reads as another fix, since its story file is read at its base. If someone reads the story from the
// board or main now, it reads as a loop fix and names a patch at once, and this goes red.
func TestPatchKindsAtBase(t *testing.T) {
	g := patchKindsTestBuild(t)
	story := filepath.Join(g.f.board, "stories", "late-loop.md")
	if v, err := g.deps().Reads.FM(story, patchKindsLoop); err != nil || v != patchKindsTrue {
		t.Fatalf("the board's late-loop has loop: %q (%v); want true, or the case proves nothing", v, err)
	}
	got, err := PatchKinds(g.deps(), g.tag, releaseTestBase, 1)
	if err != nil {
		t.Fatalf("PatchKinds: %v", err)
	}
	if n := len(got.Changes); n != len(patchKindsTestWant) || got.Changes[n-1] != (PatchChange{Kind: PatchOtherFix}) {
		t.Errorf("kinds = %v; want late-loop, the last, another fix", got.Changes)
	}
}

// TestPatchKindsCache asks twice for the same tag and base commits. If someone drops the cache, the
// second read makes a gh call and this goes red. A patch gate answer kept for the same commits under
// release.NonFixRule must not be read as the kinds: if someone keys the kinds under that rule, the
// first read takes it and its kinds go red.
func TestPatchKindsCache(t *testing.T) {
	g := patchKindsTestBuild(t)
	gate := release.NonFixKey{Rule: release.NonFixRule, Repo: releaseTestNWO, Board: g.f.rel,
		From: g.commits[0], To: g.commits[len(g.commits)-1]}
	g.cache[gate] = strings.Repeat(patchKindsLoopLine+"\n", len(patchKindsTestWant)-1) + patchKindsLoopLine
	for i := range 2 {
		got, err := PatchKinds(g.deps(), g.tag, releaseTestBase, 1)
		if err != nil {
			t.Fatalf("read %d: %v", i+1, err)
		}
		if !slices.Equal(got.Changes, patchKindsTestWant) {
			t.Errorf("read %d: kinds = %v; want %v", i+1, got.Changes, patchKindsTestWant)
		}
		if g.ghN != 1 {
			t.Errorf("read %d: gh calls = %d; want 1", i+1, g.ghN)
		}
	}
}

// TestPatchKindsNoGroup has no group: epic on the board. With batch 1, if someone makes PatchKinds
// read the changes anyway, it makes git or gh calls next did not make before and this goes red. With
// batch 2 it reads them, so the counts are no fakes that never count.
func TestPatchKindsNoGroup(t *testing.T) {
	g := patchKindsTestBuild(t)
	g.f.step([]string{"epic", "port-two", "status: active"})
	got, err := PatchKinds(g.deps(), g.tag, releaseTestBase, 1)
	if err != nil {
		t.Fatalf("batch 1: %v", err)
	}
	if got.Read || got.Changes != nil || got.Open != nil || g.gitN != 0 || g.ghN != 0 {
		t.Errorf("batch 1: got %+v with %d git and %d gh calls; want nothing read and no call", got, g.gitN, g.ghN)
	}
	got, err = PatchKinds(g.deps(), g.tag, releaseTestBase, 2)
	if err != nil {
		t.Fatalf("batch 2: %v", err)
	}
	if !got.Read || len(got.Changes) != len(patchKindsTestWant) || g.gitN == 0 || g.ghN != 1 {
		t.Errorf("batch 2: got %+v with %d git and %d gh calls; want the kinds read through 1 gh call", got, g.gitN, g.ghN)
	}
}

// TestPatchKindsErrors breaks one read in each case. If someone reads a cut gh list, a story file git
// could not read, or a walk ChangeRows could not make as an answer, that case gives kinds and no
// error, and goes red; so does an error that does not name the read, or a failed read that is cached.
func TestPatchKindsErrors(t *testing.T) {
	cases := []struct {
		name, fail, want string
		code             int
		cut              bool
	}{
		{name: "cut gh list", cut: true, want: "patch kinds: non_fix_change: gh pr list --repo " + releaseTestNWO + " --state merged gave no answer within 60 s"},
		{name: "story file", fail: ":docs/stories/loop-fix.md", want: "git cannot read docs/stories/loop-fix.md at "},
		{name: "story blob", fail: ":docs/stories/loop-fix.md", code: 128, want: "git cannot read docs/stories/loop-fix.md at "},
		{name: "ChangeRows", fail: "--parents", want: "patch kinds: non_fix_change: git cannot list the commits in "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := patchKindsTestBuild(t)
			g.gitFail, g.gitFailCode, g.ghCut = c.fail, c.code, c.cut
			got, err := PatchKinds(g.deps(), g.tag, releaseTestBase, 1)
			if err == nil {
				t.Fatalf("PatchKinds gave %+v and no error; want one naming %q", got, c.want)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error = %q; want it to hold %q", err, c.want)
			}
			if len(g.cache) != 0 {
				t.Errorf("a failed read was cached: %v", g.cache)
			}
		})
	}
}

// TestPatchKindsNoBase lists no PR for the tag's commit or the board commit, so the first change has
// no base to read its story at. The patch gate passes such a story head only as a tests-only change,
// so it is another fix, and the walk is not cached. If someone makes it an error, or reads it as its
// story says (a loop fix), or caches it, this goes red.
func TestPatchKindsNoBase(t *testing.T) {
	g := patchKindsTestBuild(t)
	var prs []map[string]any
	if err := json.Unmarshal(g.list, &prs); err != nil {
		t.Fatal(err)
	}
	if g.list, _ = json.Marshal(prs[2:]); g.list == nil {
		t.Fatal("the list did not marshal")
	}
	got, err := PatchKinds(g.deps(), g.tag, releaseTestBase, 1)
	if err != nil {
		t.Fatalf("PatchKinds: %v", err)
	}
	want := append([]PatchChange{{Kind: PatchOtherFix}}, patchKindsTestWant[1:]...)
	if !slices.Equal(got.Changes, want) {
		t.Errorf("kinds = %v; want %v", got.Changes, want)
	}
	if len(g.cache) != 0 {
		t.Errorf("a walk with no base was cached: %v", g.cache)
	}
}

// TestPatchKindsSameRange moves origin/main past the walk once the cache key has read it, as a fetch
// meanwhile would. If someone walks the ref again and not the key's SHAs, the kinds kept under the
// key hold a change past its range, and this goes red.
func TestPatchKindsSameRange(t *testing.T) {
	g := patchKindsTestBuild(t)
	g.f.step([]string{"write", "bin/later", "later"})
	g.f.commit()
	later := g.f.git("rev-parse", "HEAD")
	old := g.commits[len(g.commits)-1]
	moved := patchKindsTestMover{patchKindsTestRepo: patchKindsTestRepo{calls: &g.gitN}, f: g.f, at: old, to: later}
	d := g.deps()
	d.Repo = &moved
	got, err := PatchKinds(d, g.tag, releaseTestBase, 1)
	if err != nil {
		t.Fatalf("PatchKinds: %v", err)
	}
	if !moved.done {
		t.Fatal("origin/main never moved, so the case proves nothing")
	}
	if !slices.Equal(got.Changes, patchKindsTestWant) {
		t.Errorf("kinds = %v; want the %d changes of the key's range", got.Changes, len(patchKindsTestWant))
	}
}

// patchKindsTestMover is the counted git that moves origin/main from at to to once a rev-parse has
// read it at.
type patchKindsTestMover struct {
	patchKindsTestRepo
	f      *releaseTestRepo
	at, to string
	done   bool
}

func (m *patchKindsTestMover) Run(call iface.GitCall) (iface.GitResult, error) {
	r, err := m.patchKindsTestRepo.Run(call)
	if !m.done && len(call.Args) > 0 && call.Args[0] == "rev-parse" && strings.TrimSpace(r.Stdout) == m.at {
		m.done = true
		m.f.git("update-ref", "refs/remotes/"+releaseOrigin+releaseTestBase, m.to)
	}
	return r, err
}

// TestPatchKindsParse round-trips each kind through the cached answer's form. If someone writes a
// form patchKindsParse cannot read, every cached read misses; one that reads a bad line as a kind
// goes red on the bad lines.
func TestPatchKindsParse(t *testing.T) {
	all := []PatchChange{{Kind: PatchLoopFix}, {Kind: PatchPort, Group: 3}, {Kind: PatchOtherFix}}
	got, ok := patchKindsParse(patchKindsFormat(all))
	if !ok || !slices.Equal(got, all) {
		t.Errorf("round trip = %v, %v; want %v", got, ok, all)
	}
	for _, bad := range []string{"", "port 0", "port x", "loop\nfix", strconv.Itoa(1)} {
		if got, ok := patchKindsParse(bad); ok {
			t.Errorf("patchKindsParse(%q) = %v; want no answer", bad, got)
		}
	}
}
