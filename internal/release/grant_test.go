package release

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// grantJSON holds Grant's cases, each want recorded from bin/lib/merge.sh's release_grant under bash
// 3.2, run from bin/swarm.sh's own frame on the fixture grantBuild makes, with a fake gh that answers
// each story's pr list as the case says and [] for any other. It keeps the fixture's commit SHAs in
// the recording run: a fixture that no longer builds the same commits fails before any case runs.
const grantJSON = "testdata/grant.json"

// grantFixtureEnv, when set, names a folder TestGrant builds the fixture in and keeps, with its SHAs
// in shas.tsv there, for the recording run: it then checks nothing.
const grantFixtureEnv = "GRANT_FIXTURE"

// grantStartsCase is the case TestGrantStarts counts the git starts of: three deleting commits whose
// epics origin all has.
const grantStartsCase = "three deleting commits whose epics origin all has"

// grantNoGh is the fake gh's answer for a story the case gives none.
const grantNoGh = "[]\n"

// grantGh is the fake gh's answer for one story: each @<name>@ in Stdout is that fixture commit's SHA.
type grantGh struct {
	Stdout string `json:"stdout,omitempty"`
	Stderr string `json:"stderr,omitempty"`
	Exit   int    `json:"exit,omitempty"`
}

type grantCase struct {
	Name string `json:"name"`
	// Tag and Checked are fixture commits by name; a Tag no commit has is passed as it is.
	Tag     string `json:"tag"`
	Checked string `json:"checked"`
	// Outside runs with the board outside the repo.
	Outside bool `json:"outside,omitempty"`
	// State is the board-state files the case writes under .swarm/board-state/stories, by slug.
	State map[string]string `json:"state,omitempty"`
	// Gh is the fake gh's answer for each story's pr list, by slug.
	Gh map[string]grantGh `json:"gh,omitempty"`
	// Want is release_grant's line, "" for none, and WantGh gh's args as bash ran it, in order.
	Want   string     `json:"want"`
	WantGh [][]string `json:"want_gh"`
}

type grantData struct {
	Commits map[string]string `json:"commits"`
	Cases   []grantCase       `json:"cases"`
}

// grantRead reads grantJSON, failing the test when it has no cases or commits.
func grantRead(t *testing.T) grantData {
	t.Helper()
	b, err := os.ReadFile(grantJSON)
	if err != nil {
		t.Fatal(err)
	}
	var d grantData
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("%s: %v", grantJSON, err)
	}
	if len(d.Cases) == 0 || len(d.Commits) == 0 {
		t.Fatalf("%s has %d cases and %d commits; want some of each", grantJSON, len(d.Cases), len(d.Commits))
	}
	return d
}

// grantFM is a board file's front matter: each line between the --- lines, then a heading.
func grantFM(lines ...string) string {
	return "---\n" + strings.Join(lines, "\n") + "\n---\n\n# An item\n"
}

// grantWriteStory writes docs/stories/<slug>.md with status and epic.
func grantWriteStory(f *nonfixRulesRepo, slug, status, epic string) {
	f.write(nonfixRulesBoardRel+"stories/"+slug+".md", grantFM("status: "+status, "kind: code", "epic: "+epic))
}

// grantWriteEpic writes docs/epics/<slug>.md, with hld: when hld is not empty.
func grantWriteEpic(f *nonfixRulesRepo, slug, hld string) {
	lines := []string{"status: active"}
	if hld != "" {
		lines = append(lines, "hld: "+hld)
	}
	f.write(nonfixRulesBoardRel+"epics/"+slug+".md", grantFM(lines...))
}

// grantMerge merges branch into the checked-out branch as a merge commit named name.
func grantMerge(f *nonfixRulesRepo, name, branch string) {
	f.t.Helper()
	f.tick++
	f.git("merge", "-q", "--no-ff", "-m", name, branch)
	f.shas[name] = f.git("rev-parse", "HEAD")
	f.order = append(f.order, name)
}

// grantDelete removes each story and commits as name.
func grantDelete(f *nonfixRulesRepo, name string, slugs ...string) {
	for _, s := range slugs {
		f.remove(nonfixRulesBoardRel + "stories/" + s + ".md")
	}
	f.commit(name)
}

// grantBuild makes the fixture under root: the project's repo at root/proj. Its init commit holds the
// HLDs (h-rel agreed with release, h-none agreed with merge, h-draft a draft with release, h-bad with
// a grant hld_grants dies on), an epic over each (e-rel, e-none, e-draft, e-bad), e-plain and e-late
// with no HLD, e-gone over h-rel, and a story in each. Then main deletes the stories one commit at a
// time; story/side merges main back in (deleting s-old against its own first parent) before main
// merges it; story/m deletes s-merge and main merges it; e-gone goes after its story, and e-late gains
// h-rel after its story; and done-add adds the done stories done-pr follows. stray is a commit off init
// no branch of main holds.
func grantBuild(t *testing.T, root string) *nonfixRulesRepo {
	t.Helper()
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &nonfixRulesRepo{t: t, dir: filepath.Join(root, "proj"), env: nonfixRulesEnv(cfg), shas: map[string]string{}}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f.git("init", "-q")
	grantInit(f)
	f.commit("init")
	f.write("f", "1\n")
	f.commit("other")
	grantDelete(f, "del-rel1", "s-rel1")
	grantDelete(f, "del-none", "s-none")
	grantDelete(f, "del-plain", "s-plain")
	grantDelete(f, "del-draft", "s-draft")
	grantDelete(f, "del-bad", "s-bad")
	grantDelete(f, "del-rel2", "s-rel2")
	grantDelete(f, "del-rel3", "s-rel3")
	grantDelete(f, "del-rel4", "s-rel4")
	grantBranches(f)
	grantDelete(f, "del-gone", "s-gone")
	f.remove(nonfixRulesBoardRel + "epics/e-gone.md")
	f.commit("del-epic")
	grantDelete(f, "del-late", "s-late")
	grantWriteEpic(f, "e-late", "h-rel")
	f.commit("late-hld")
	grantWriteStory(f, "s-done", "done", "e-none")
	grantWriteStory(f, "s-grant", "done", "e-rel")
	grantWriteStory(f, "s-state", "ready", "e-none")
	f.commit("done-add")
	f.write("f", "3\n")
	f.commit("done-pr")
	f.git("checkout", "-q", "-b", "stray", f.shas["init"])
	f.write("g", "stray\n")
	f.commit("stray")
	f.git("checkout", "-q", "main")
	return f
}

// grantInit writes the init commit's board.
func grantInit(f *nonfixRulesRepo) {
	for name, fm := range map[string][]string{
		"h-rel":   {"status: agreed", "grants: [release]"},
		"h-none":  {"status: agreed", "grants: [merge]"},
		"h-draft": {"status: draft", "grants: [release]"},
		"h-bad":   {"status: agreed", "grants: [release, nope]"},
	} {
		f.write(nonfixRulesBoardRel+"hld/"+name+".md", grantFM(fm...))
	}
	for epic, h := range map[string]string{"e-rel": "h-rel", "e-none": "h-none", "e-draft": "h-draft", "e-bad": "h-bad",
		"e-plain": "", "e-gone": "h-rel", "e-late": ""} {
		grantWriteEpic(f, epic, h)
	}
	for slug, epic := range map[string]string{"s-rel1": "e-rel", "s-rel2": "e-rel", "s-rel3": "e-rel", "s-rel4": "e-rel",
		"s-none": "e-none", "s-plain": "e-plain", "s-draft": "e-draft", "s-bad": "e-bad", "s-gone": "e-gone",
		"s-late": "e-late", "s-merge": "e-plain", "s-old": "e-plain"} {
		grantWriteStory(f, slug, "ready", epic)
	}
	f.write(nonfixRulesBoardRel+"stories/README.md", "# Stories\n")
	f.write("f", "0\n")
}

// grantBranches makes the two story branches: story/side adds s-new and merges main after main deleted
// s-old, then main (at tag-old) merges it; story/m deletes s-merge and main merges it.
func grantBranches(f *nonfixRulesRepo) {
	f.git("branch", "story/side")
	grantDelete(f, "del-old", "s-old")
	f.git("checkout", "-q", "story/side")
	grantWriteStory(f, "s-new", "ready", "e-plain")
	f.commit("side-1")
	grantMerge(f, "side-merge", "main")
	f.git("checkout", "-q", "main")
	f.write("f", "2\n")
	f.commit("tag-old")
	grantMerge(f, "merge-side", "story/side")
	f.git("checkout", "-q", "-b", "story/m")
	grantDelete(f, "m-1", "s-merge")
	f.git("checkout", "-q", "main")
	grantMerge(f, "merge-m", "story/m")
}

// grantRecordFixture builds the fixture in root and keeps it, for the recording run, with shas.tsv:
// each commit's name and SHA, a tab between, oldest first.
func grantRecordFixture(t *testing.T, root string) {
	t.Helper()
	f := grantBuild(t, root)
	var b strings.Builder
	for _, n := range f.order {
		b.WriteString(n + "\t" + f.shas[n] + "\n")
	}
	if err := os.WriteFile(filepath.Join(root, "shas.tsv"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// grantHost is the fake gh: it answers each pr list by the story its --head names, [] for a story
// answers lacks. It keeps each call's args and the time left on its context's deadline.
type grantHost struct {
	answers map[string]iface.GhResult
	calls   *[][]string
	left    *[]time.Duration
}

func (h grantHost) Run(ctx context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, slices.Clone(args))
	left := time.Duration(-1)
	if dl, ok := ctx.Deadline(); ok {
		left = time.Until(dl)
	}
	*h.left = append(*h.left, left)
	if i := slices.Index(args, "--head"); i >= 0 && i+1 < len(args) {
		if r, ok := h.answers[strings.TrimPrefix(args[i+1], "story/")]; ok {
			return r
		}
	}
	return iface.GhResult{Stdout: []byte(grantNoGh)}
}

// grantStore is the real store, keeping each view folder MkdirTemp made, or failing each MkdirTemp
// when fail is set.
type grantStore struct {
	store.Files
	views *[]string
	fail  bool
}

func (s grantStore) MkdirTemp(dir, pattern string) (string, error) {
	if s.fail {
		return "", os.ErrPermission
	}
	v, err := s.Files.MkdirTemp(dir, pattern)
	if err == nil {
		*s.views = append(*s.views, v)
	}
	return v, err
}

// grantRun is one Grant run over the fixture: its Deps, and what git, gh and MkdirTemp were given.
type grantRun struct {
	d     Deps
	in    GrantIn
	git   []iface.GitCall
	gh    [][]string
	left  []time.Duration
	views []string
}

// grantNew is a run of c over f, with the real git (but where cut says), the fake gh and the real
// store, and the board's reads as cmd/swarm gives them: frontmatter's get_fm and hld's ItemHLD and Grants.
func grantNew(f *nonfixRulesRepo, c grantCase, shas *strings.Replacer, cut func([]string) bool) *grantRun {
	r := &grantRun{}
	answers := map[string]iface.GhResult{}
	for slug, a := range c.Gh {
		answers[slug] = iface.GhResult{Stdout: []byte(shas.Replace(a.Stdout)), Stderr: []byte(a.Stderr), Exit: a.Exit}
	}
	st := grantStore{views: &r.views}
	board := filepath.Join(f.dir, strings.TrimSuffix(nonfixRulesBoardRel, "/"))
	r.d = Deps{Repo: tagCallRepo{cut: cut, calls: &r.git}, Host: grantHost{answers: answers, calls: &r.gh, left: &r.left},
		Store: st, ProjectDir: f.dir, Board: board, BoardRel: nonfixRulesBoardRel, BoardInRepo: !c.Outside}
	reader := frontmatter.Reader{Store: st, Board: board, ProjectDir: f.dir}
	tag := c.Tag
	if sha, ok := f.shas[c.Tag]; ok {
		tag = sha
	}
	r.in = GrantIn{Repo: "o/r", Base: "main", Version: "1.0.0", Tag: tag, Checked: f.shas[c.Checked],
		Status: func(b, file string) string {
			v, _, _ := frontmatter.Reader{Store: st, Board: b, ProjectDir: f.dir}.GetFM(file, "status")
			return strings.TrimRight(string(v), "\n")
		},
		ItemHLD: func(item, epics, hlds string) string {
			v, _ := hld.ItemHLD(reader, item, epics, hlds)
			return v
		},
		Grants: func(file string) ([]string, bool) {
			g, err := hld.Grants(reader, file)
			var die *hld.DieError
			return g, !errors.As(err, &die)
		},
	}
	return r
}

// grantSetState writes the case's board-state files, and removes them when t ends.
func grantSetState(t *testing.T, f *nonfixRulesRepo, state map[string]string) {
	t.Helper()
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Join(f.dir, ".swarm")) })
	for slug, text := range state {
		f.write(".swarm/board-state/stories/"+slug, text)
	}
}

// check fails t when gh ran with other args than want or past grantListWait, a git call ran outside
// the project or past gitBound, or a view folder is left.
func (r *grantRun) check(t *testing.T, want [][]string) {
	t.Helper()
	if len(r.gh) != len(want) || !slices.EqualFunc(r.gh, want, slices.Equal[[]string]) {
		t.Errorf("gh ran %q; want %q", r.gh, want)
	}
	for _, left := range r.left {
		if left <= grantListWait-time.Second || left > grantListWait {
			t.Errorf("gh had %v left; want %v", left, grantListWait)
		}
	}
	tagCheckCalls(t, "", r.d.ProjectDir, r.git)
	for _, v := range r.views {
		if _, err := os.Lstat(v); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the view folder %s is still there (%v); want it removed", v, err)
		}
	}
}

// grantFixture builds the fixture in a temp folder and checks its commits are the ones data was
// recorded on, giving the replacer of each @<name>@ by its SHA.
func grantFixture(t *testing.T, data grantData) (*nonfixRulesRepo, *strings.Replacer) {
	t.Helper()
	f := grantBuild(t, t.TempDir())
	for name, want := range data.Commits {
		if got := f.shas[name]; got != want {
			t.Fatalf("fixture commit %q is %s, recorded as %s: the fixture no longer builds what the wants were recorded on", name, got, want)
		}
	}
	if len(f.shas) != len(data.Commits) {
		t.Fatalf("the fixture makes %d commits, %d recorded", len(f.shas), len(data.Commits))
	}
	var subs []string
	for n, sha := range f.shas {
		subs = append(subs, "@"+n+"@", sha)
	}
	return f, strings.NewReplacer(subs...)
}

// TestGrant runs Grant over every recorded case, each line as bash's release_grant gave it, with gh's
// args as bash ran them and bounded, every git call in the project within gitBound, and the view
// folder gone after each. Deleted stories: none; under an HLD that grants release, one that does not,
// a draft, none, and one whose grants: cannot be read; several, the newest commit's first; three
// deleting commits; a story branch's merge of the base, not listed; a story deleted in a merge commit,
// read at its first parent; an epic gone on origin but at the commit's parent; an epic origin changed
// since, origin's read. Done stories: merged since the tag, before it, off the base, with gh failing
// or answering what the json helper cannot read; under a grant, counted, and not with gh failing;
// done only in the board state. Then the board outside the repo, mktemp -d failing and git log
// failing. It goes red when --first-parent is dropped, origin's epics are not laid over the commit's,
// a gh that fails reads as merged, the status is read without the board state, or the view is left.
func TestGrant(t *testing.T) {
	tagSetup(t)
	if root := os.Getenv(grantFixtureEnv); root != "" {
		grantRecordFixture(t, root)
		return
	}
	data := grantRead(t)
	f, shas := grantFixture(t, data)
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			grantSetState(t, f, c.State)
			r := grantNew(f, c, shas, nil)
			if got := r.d.Grant(r.in); got != c.Want {
				t.Errorf("got %q; want %q", got, c.Want)
			}
			r.check(t, c.WantGh)
			wantViews := 1
			if c.Outside {
				wantViews = 0
			}
			if len(r.views) != wantViews {
				t.Errorf("made %d view folders; want %d", len(r.views), wantViews)
			}
		})
	}
}

// TestGrantStarts counts the git starts of three deleting commits whose epics origin all has: one
// ls-tree of each commit's parent's epics and no git show of an epic there, beside one show of each
// story. It goes red when the parent's epics are read whole, or read again for each story.
func TestGrantStarts(t *testing.T) {
	tagSetup(t)
	data := grantRead(t)
	f, shas := grantFixture(t, data)
	i := slices.IndexFunc(data.Cases, func(c grantCase) bool { return c.Name == grantStartsCase })
	if i < 0 {
		t.Fatalf("%s has no case %q", grantJSON, grantStartsCase)
	}
	r := grantNew(f, data.Cases[i], shas, nil)
	if got := r.d.Grant(r.in); got != data.Cases[i].Want {
		t.Fatalf("got %q; want %q", got, data.Cases[i].Want)
	}
	lsTrees, epicShows, storyShows := 0, 0, 0
	for _, call := range r.git {
		arg := call.Args[len(call.Args)-1]
		switch {
		case call.Args[0] == "ls-tree" && strings.HasSuffix(arg, "^:"+nonfixRulesBoardRel+"epics"):
			lsTrees++
		case call.Args[0] == "show" && strings.Contains(arg, "^:"+nonfixRulesBoardRel+"epics/"):
			epicShows++
		case call.Args[0] == "show" && strings.Contains(arg, "^:"+nonfixRulesBoardRel+"stories/"):
			storyShows++
		}
	}
	if lsTrees != 3 || epicShows != 0 || storyShows != 3 {
		t.Errorf("ran %d ls-trees of a parent's epics, %d shows of a parent's epic and %d of a story; want 3, 0 and 3",
			lsTrees, epicShows, storyShows)
	}
}

// TestGrantBound checks what bash had no bound for, or no way to give: a done story's gh pr list cut
// at grantListWait, or that cannot start, reads as gh unable to list its PRs; a git log cut at
// gitBound is the list's failing line, and a story's git show cut there is the story's; the view
// folder goes either way. A MkdirTemp that fails is mktemp -d's line, with no git call: macOS's mktemp
// -d falls back where TMPDIR names no folder, so the recording run could not give it.
func TestGrantBound(t *testing.T) {
	tagSetup(t)
	data := grantRead(t)
	f, shas := grantFixture(t, data)
	const unknown = "story s-done, done on the board (gh cannot list its PRs, so it may have merged since v1.0.0), is under no agreed HLD that grants release"
	for _, tc := range []struct {
		name string
		gh   iface.GhResult
	}{
		{"cut", iface.GhResult{Exit: -1, CutShort: true, Stdout: []byte(`[{"mergeCommit":{"oid":"` + f.shas["done-pr"] + `"}}]`)}},
		{"no start", iface.GhResult{Exit: -1, NoStart: errors.New("exec: no gh")}},
		{"a signal", iface.GhResult{Exit: -1, Signal: 9}},
	} {
		r := grantNew(f, grantCase{Tag: "done-add", Checked: "done-pr"}, shas, nil)
		r.d.Host = grantHost{answers: map[string]iface.GhResult{"s-done": tc.gh}, calls: &r.gh, left: &r.left}
		if got := r.d.Grant(r.in); got != unknown {
			t.Errorf("gh %s: got %q; want %q", tc.name, got, unknown)
		}
	}
	for _, tc := range []struct {
		name, arg, want string
	}{
		{"log", "log", "git cannot list the stories deleted on origin/main since v1.0.0"},
		{"show", "show", "git cannot read docs/stories/s-rel1.md before " + f.shas["del-rel1"][:7]},
	} {
		cut := func(args []string) bool {
			return args[0] == tc.arg && (tc.arg != "show" || strings.Contains(args[1], "stories/"))
		}
		r := grantNew(f, grantCase{Tag: "other", Checked: "del-rel1"}, shas, cut)
		if got := r.d.Grant(r.in); got != tc.want {
			t.Errorf("git %s cut: got %q; want %q", tc.name, got, tc.want)
		}
		r.check(t, nil)
	}
	r := grantNew(f, grantCase{Tag: "other", Checked: "del-rel1"}, shas, nil)
	r.d.Store = grantStore{views: &r.views, fail: true}
	if got, want := r.d.Grant(r.in), "mktemp -d failed, so the stories merged since v1.0.0 cannot be read"; got != want || len(r.git) != 0 {
		t.Errorf("MkdirTemp failing: got %q after %d git calls; want %q after none", got, len(r.git), want)
	}
}
