package release

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// checkJSON holds Check's and Moved's cases, each want recorded from bin/lib/merge.sh's release_check
// and release_moved under bash 3.2, run from bin/swarm.sh's own frame on the fixture checkBuild makes,
// with merge_fail and base_for stubbed and a fake gh that answers as the case says. It keeps the
// fixture's commit SHAs in the recording run: a fixture that no longer builds the same commits fails
// before any case runs.
const checkJSON = "testdata/check.json"

// checkFixtureEnv, when set, names a folder TestCheck builds the fixture in and keeps, with its SHAs
// in shas.tsv there, for the recording run: it then checks nothing.
const checkFixtureEnv = "CHECK_FIXTURE"

const (
	// checkHead is every case's head commit: gh serves its plugin.json, and git never reads it.
	checkHead = "1111111111111111111111111111111111111111"
	// checkRepoName is a case's repo when it names none, checkOwnRepo the plugin's own (PluginRepo),
	// checkPR the PR's number and checkTarget the PR as the user gave it.
	checkRepoName = "o/r"
	checkOwnRepo  = "o/own"
	checkPR       = "7"
	checkTarget   = "https://github.com/o/r/pull/7"
	// checkOutside is the board's path in a case whose board is outside the project's repo.
	checkOutside = "/outside/board"
	// checkStay is a case's Move when origin's base stays where Check read it.
	checkStay = "-"
	// checkNoHeads is the fake gh's answer to release_done's pr list, which no case's board needs.
	checkNoHeads = "[]\n"
	// checkNoLine is a recorded Err where bash's set -e ended the run before merge_fail, printing no
	// line: Check gives errCheckNoVersion there.
	checkNoLine = "@@exit 1, no merge_fail@@"
)

// checkGh is a gh that fails for one of a case's reads: its exit and stderr.
type checkGh struct {
	Exit   int    `json:"exit"`
	Stderr string `json:"stderr"`
}

// checkWant is what Check or Moved gave, as bash left it: the lines it printed, the text merge_fail
// was given ("" for none), and RELEASE_BASE, RELEASE_VERSION and RELEASE_TAG after a pass.
type checkWant struct {
	Lines   []string `json:"lines"`
	Err     string   `json:"err"`
	Base    string   `json:"base,omitempty"`
	Version string   `json:"version,omitempty"`
	Tag     string   `json:"tag,omitempty"`
}

type checkCase struct {
	Name string `json:"name"`
	// Base is the PR's base branch, and WantBase base_for's answer ("" for Base); NoBaseFor has base_for fail.
	Base      string `json:"base"`
	WantBase  string `json:"want_base,omitempty"`
	NoBaseFor bool   `json:"no_base_for,omitempty"`
	// Repo is the PR's repo, checkRepoName when "".
	Repo    string `json:"repo,omitempty"`
	Human   bool   `json:"human,omitempty"`
	Outside bool   `json:"outside,omitempty"`
	// Old is plugin.json at every base commit but those OldAt names (by fixture commit), and New at the
	// head. OldGh and NewGh, when set, fail those reads.
	Old   string            `json:"old"`
	OldAt map[string]string `json:"old_at,omitempty"`
	OldGh *checkGh          `json:"old_gh,omitempty"`
	New   string            `json:"new"`
	NewGh *checkGh          `json:"new_gh,omitempty"`
	// Body is the PR's body, BodyGh a gh that fails to read it.
	Body   string   `json:"body"`
	BodyGh *checkGh `json:"body_gh,omitempty"`
	// PRs is the patch gate's gh pr list answer, each @<name>@ in it that fixture commit's SHA; PRsGh a
	// gh that fails it.
	PRs   string   `json:"prs,omitempty"`
	PRsGh *checkGh `json:"prs_gh,omitempty"`
	// Move, when set, runs Moved after Check passes: checkStay leaves origin's base, else it moves to
	// that fixture commit first.
	Move string `json:"move,omitempty"`
	// Check and Moved are the wants; WantGh is every gh call's args, in order, as bash ran them.
	Check  checkWant  `json:"check"`
	Moved  *checkWant `json:"moved,omitempty"`
	WantGh [][]string `json:"want_gh"`
}

type checkData struct {
	Commits map[string]string `json:"commits"`
	Cases   []checkCase       `json:"cases"`
}

// checkRead reads checkJSON, failing the test when it has no cases or commits.
func checkReadData(t *testing.T) checkData {
	t.Helper()
	b, err := os.ReadFile(checkJSON)
	if err != nil {
		t.Fatal(err)
	}
	var d checkData
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("%s: %v", checkJSON, err)
	}
	if len(d.Cases) == 0 || len(d.Commits) == 0 {
		t.Fatalf("%s has %d cases and %d commits; want some of each", checkJSON, len(d.Cases), len(d.Commits))
	}
	return d
}

// checkFixture is the project's clone, with origin a bare repo beside it.
type checkFixture struct {
	proj   *nonfixRulesRepo
	origin string
}

// checkBuild makes the fixture under root. init holds the board (h-rel, an agreed HLD granting
// release, over e-rel and its story s-rel; h-none, granting merge, over e-none and s-none), the code
// and the docs, and origin's tag v1.2.0. On retro, which adds a done retro for v1.3.0: minor and
// moving; docs-no (bin/x changes); docs-yes (README.md too); grant-yes (s-rel deleted); grant-no
// (s-none deleted); and late, a commit moving reaches in Moved's case. On init: patch-fix merges
// story/fix-main-abcdef0, which changes bin/x and README.md; patch-nonfix merges feature/x, which
// changes bin/x; and stray, which origin's tag v1.1.0 is on. main stays at init.
func checkBuild(t *testing.T, root string) *checkFixture {
	t.Helper()
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[commit]\n\tgpgsign = false\n[tag]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := nonfixRulesEnv(cfg)
	origin := &nonfixRulesRepo{t: t, dir: filepath.Join(root, "origin.git"), env: env}
	f := &nonfixRulesRepo{t: t, dir: filepath.Join(root, "proj"), env: env, shas: map[string]string{}}
	for _, r := range []*nonfixRulesRepo{origin, f} {
		if err := os.MkdirAll(r.dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	origin.git("init", "-q", "--bare")
	f.git("init", "-q")
	checkInit(f)
	f.commit("init")
	f.git("tag", "v1.2.0")
	checkMinorBranches(f)
	checkPatchBranches(f)
	f.git("checkout", "-q", "main")
	f.git("remote", "add", "origin", origin.dir)
	f.git("push", "-q", "origin", "main", "minor", "moving", "docs-no", "docs-yes", "grant-yes", "grant-no",
		"patch-fix", "patch-nonfix", "--tags")
	return &checkFixture{proj: f, origin: origin.dir}
}

// checkInit writes init's tree.
func checkInit(f *nonfixRulesRepo) {
	for path, text := range map[string]string{
		"README.md": "# x\n", "AGENTS.md": "# agents\n", "docs/guide.md": "# guide\n", "bin/x": "0\n",
		".claude-plugin/plugin.json": "{\"name\":\"x\",\"version\":\"1.2.0\"}\n", "docs/stories/README.md": "# Stories\n",
		"docs/hld/h-rel.md":      grantFM("status: agreed", "grants: [release]"),
		"docs/hld/h-none.md":     grantFM("status: agreed", "grants: [merge]"),
		"docs/epics/e-rel.md":    grantFM("status: active", "hld: h-rel"),
		"docs/epics/e-none.md":   grantFM("status: active", "hld: h-none"),
		"docs/stories/s-rel.md":  grantFM("status: ready", "kind: code", "epic: e-rel"),
		"docs/stories/s-none.md": grantFM("status: ready", "kind: code", "epic: e-none"),
	} {
		f.write(path, text)
	}
}

// checkOn checks out a new branch at the fixture commit from.
func checkOn(f *nonfixRulesRepo, from, branch string) {
	f.git("checkout", "-q", "-b", branch, f.shas[from])
}

// checkMinorBranches makes the branches on retro.
func checkMinorBranches(f *nonfixRulesRepo) {
	checkOn(f, "init", "minor")
	f.write("docs/retros/v1.3.0.md", "---\ndone: 2026-12-01\ncovers: v1.2.0..v1.3.0\n---\n\n# Retro\n")
	f.commit("retro")
	f.git("branch", "moving")
	checkOn(f, "retro", "docs-no")
	f.write("bin/x", "code\n")
	f.commit("code")
	checkOn(f, "code", "docs-yes")
	f.write("README.md", "# x, documented\n")
	f.commit("docs")
	checkOn(f, "retro", "grant-yes")
	f.remove("docs/stories/s-rel.md")
	f.commit("grant")
	checkOn(f, "retro", "grant-no")
	f.remove("docs/stories/s-none.md")
	f.commit("nogrant")
	checkOn(f, "retro", "late")
	f.write("bin/late", "late\n")
	f.commit("late")
}

// checkPatchBranches makes the branches on init.
func checkPatchBranches(f *nonfixRulesRepo) {
	checkOn(f, "init", "story/fix-main-abcdef0")
	f.write("bin/x", "fixed\n")
	f.write("README.md", "# x, fixed\n")
	f.commit("fixwork")
	checkOn(f, "init", "patch-fix")
	grantMerge(f, "fixmerge", "story/fix-main-abcdef0")
	checkOn(f, "init", "feature/x")
	f.write("bin/x", "feature\n")
	f.commit("featwork")
	checkOn(f, "init", "patch-nonfix")
	grantMerge(f, "featmerge", "feature/x")
	checkOn(f, "init", "stray")
	f.write("g", "stray\n")
	f.commit("stray")
	f.git("tag", "v1.1.0")
}

// checkRecordFixture builds the fixture in root and keeps it, for the recording run, with shas.tsv:
// each commit's name and SHA, a tab between, oldest first.
func checkRecordFixture(t *testing.T, root string) {
	t.Helper()
	fx := checkBuild(t, root)
	var b strings.Builder
	for _, n := range fx.proj.order {
		b.WriteString(n + "\t" + fx.proj.shas[n] + "\n")
	}
	if err := os.WriteFile(filepath.Join(root, "shas.tsv"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// checkFixtureFor builds the fixture in a temp folder and checks its commits are the ones data was
// recorded on, giving the replacer of each @<name>@ by its SHA.
func checkFixtureFor(t *testing.T, data checkData) (*checkFixture, *strings.Replacer) {
	t.Helper()
	fx := checkBuild(t, t.TempDir())
	for name, want := range data.Commits {
		if got := fx.proj.shas[name]; got != want {
			t.Fatalf("fixture commit %q is %s, recorded as %s: the fixture no longer builds what the wants were recorded on", name, got, want)
		}
	}
	if len(fx.proj.shas) != len(data.Commits) {
		t.Fatalf("the fixture makes %d commits, %d recorded", len(fx.proj.shas), len(data.Commits))
	}
	var subs []string
	for n, sha := range fx.proj.shas {
		subs = append(subs, "@"+n+"@", sha)
	}
	return fx, strings.NewReplacer(subs...)
}

// checkHost is the fake gh: plugin.json by ref, the PR's body, and the patch gate's pr list, as the
// case says; [] for release_done's pr list. It keeps each call's args and the time left on its
// context's deadline, -1 for none.
type checkHost struct {
	c     checkCase
	old   map[string]string // OldAt by SHA
	prs   string
	calls *[][]string
	left  *[]time.Duration
}

func (h checkHost) Run(ctx context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, slices.Clone(args))
	left := time.Duration(-1)
	if dl, ok := ctx.Deadline(); ok {
		left = time.Until(dl)
	}
	*h.left = append(*h.left, left)
	switch {
	case args[0] == "api":
		_, ref, _ := strings.Cut(args[len(args)-1], "?ref=")
		if ref == checkHead {
			return checkAnswer(h.c.New, h.c.NewGh)
		}
		if text, ok := h.old[ref]; ok {
			return checkAnswer(text, h.c.OldGh)
		}
		return checkAnswer(h.c.Old, h.c.OldGh)
	case args[0] == "pr" && args[1] == "view":
		b, _ := json.Marshal(map[string]string{"body": h.c.Body})
		return checkAnswer(string(b), h.c.BodyGh)
	case args[0] == "pr" && args[1] == "list" && slices.Contains(args, "--head"):
		return iface.GhResult{Stdout: []byte(checkNoHeads)}
	case args[0] == "pr" && args[1] == "list":
		return checkAnswer(h.prs, h.c.PRsGh)
	}
	return iface.GhResult{Exit: 1, Stderr: []byte("stub: unexpected gh " + strings.Join(args, " "))}
}

// checkAnswer is gh printing text, or failing as fail says.
func checkAnswer(text string, fail *checkGh) iface.GhResult {
	if fail != nil {
		return iface.GhResult{Exit: fail.Exit, Stderr: []byte(fail.Stderr)}
	}
	return iface.GhResult{Stdout: []byte(text)}
}

// checkReads is the Reads the check takes, over the Go the wiring runs: the judge's reads with
// plugin_version's (plugin.Version) and this plugin's repo checkOwnRepo. Its cache is stale: it says
// every change is a fix, so a patch gate that reads it passes what the fresh read refuses.
type checkReads struct {
	nonfixRulesReads
}

func (checkReads) PluginVersion(b []byte) (string, bool) { return plugin.Version(b) }

func (checkReads) NonFixGet(NonFixKey) (string, bool) { return "", true }

func (checkReads) NonFixPut(NonFixKey, string) {}

// checkRun is one case's run: its Deps and CheckIn, and what git and gh were given.
type checkRun struct {
	d    Deps
	in   CheckIn
	git  []iface.GitCall
	gh   [][]string
	left []time.Duration
}

// checkNew is a run of c on fx, with the real git, the fake gh and the real store, a fetch of
// origin's branch, and the board's reads as cmd/swarm gives them: frontmatter's get_fm and hld's
// ItemHLD and Grants.
func checkNew(fx *checkFixture, c checkCase, shas *strings.Replacer) *checkRun {
	f := fx.proj
	r := &checkRun{}
	old := map[string]string{}
	for name, text := range c.OldAt {
		old[f.shas[name]] = text
	}
	board := filepath.Join(f.dir, "docs")
	r.d = Deps{Repo: tagCallRepo{calls: &r.git}, Host: checkHost{c: c, old: old, prs: shas.Replace(c.PRs), calls: &r.gh, left: &r.left},
		Store: store.Files{}, Clock: time.Now, ProjectDir: f.dir, Board: board, BoardRel: "docs/", BoardInRepo: true,
		Excludes: []string{":(exclude)docs/"}, Reads: checkReads{nonfixRulesReads{projectDir: f.dir, pluginRepo: checkOwnRepo}}}
	paths := []string{"docs/stories/", "docs/epics/", "docs/hld/", "docs/Board.base", "docs/.obsidian/", "docs/retros/*.md"}
	if c.Outside {
		r.d.Board, r.d.BoardRel, r.d.BoardInRepo, r.d.Excludes, paths = checkOutside, "", false, nil, nil
	}
	reader := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: f.dir}
	r.in = CheckIn{Repo: checkOr(c.Repo, checkRepoName), Base: c.Base, Head: checkHead, PR: checkPR, Target: checkTarget,
		Human: c.Human, BoardPaths: paths,
		BaseFor: func() (string, bool) { return checkOr(c.WantBase, c.Base), !c.NoBaseFor },
		Fetch:   func(b string) bool { return checkFetch(f, b) },
		Grant: GrantIn{
			Status: func(b, file string) string {
				v, _, _ := frontmatter.Reader{Store: store.Files{}, Board: b, ProjectDir: f.dir}.GetFM(file, "status")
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
		}}
	return r
}

// checkOr is s, or or when s is "".
func checkOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// checkFetch is fetch_branch: origin's branch fetched into origin/<branch>, false when git fails.
func checkFetch(f *nonfixRulesRepo, branch string) bool {
	cmd := exec.Command("git", "-C", f.dir, "fetch", "-q", "origin", "+refs/heads/"+branch+":refs/remotes/origin/"+branch)
	cmd.Env = f.env
	return cmd.Run() == nil
}

// checkGot is what out and err give, as a want.
func checkGot(out CheckOut, err error) checkWant {
	got := checkWant{Lines: out.Lines}
	if err != nil {
		got.Err = err.Error()
		return got
	}
	got.Base, got.Version, got.Tag = out.Base, out.Version, out.Tag
	return got
}

// checkSame fails t when got is not want, lines compared with none as no lines.
func checkSame(t *testing.T, what string, got, want checkWant) {
	t.Helper()
	if len(got.Lines) == 0 && len(want.Lines) == 0 {
		got.Lines, want.Lines = nil, nil
	}
	if !slices.Equal(got.Lines, want.Lines) || got.Err != want.Err || got.Base != want.Base ||
		got.Version != want.Version || got.Tag != want.Tag {
		t.Errorf("%s: got %+v\nwant %+v", what, got, want)
	}
}

// check fails t when gh ran with other args than want, plugin.json's reads had a deadline (bash's
// pr_contents had none), the body's read was not bounded by checkBodyWait, or a git call ran outside
// the project or past gitBound.
func (r *checkRun) check(t *testing.T, want [][]string) {
	t.Helper()
	if len(r.gh) != len(want) || !slices.EqualFunc(r.gh, want, slices.Equal[[]string]) {
		t.Errorf("gh ran %q; want %q", r.gh, want)
	}
	for i, args := range r.gh {
		left := r.left[i]
		switch {
		case args[0] == "api" && left != -1:
			t.Errorf("gh %q had %v left; want no deadline", args, left)
		case args[0] == "pr" && args[1] == "view" && (left <= checkBodyWait-time.Second || left > checkBodyWait):
			t.Errorf("gh %q had %v left; want %v", args, left, checkBodyWait)
		}
	}
	tagCheckCalls(t, "", r.d.ProjectDir, r.git)
}

// TestCheck runs Check, then Moved where the case says, over every recorded case, each line and
// refusal as bash's release_check and release_moved gave them, with gh's args as bash ran them. The
// base: base_for failing, another base, no such branch on origin. plugin.json: absent and unreadable
// at the base and the head; not JSON; a JSON list; a version of two fields, a number, null or none; the
// base's version, one below it, a base version not x.y.z; more changed; true against 1; keys in another
// order and NaN on both sides (passes); Arabic-Indic digits (Python's \d reads them, the retro split
// refuses); leading zeros. The retro gate: a minor with and without its done retro; a patch of fixes,
// with a non-fix, with the fixes unreadable, with no tag on origin, with the tag off the base, in the
// plugin's own repo; both on a board outside the repo. merge = human with a grant, without, and on a
// patch. The docs gate passing, refusing, and passing on a Docs: none line; the body unreadable.
// Moved with origin unchanged and moved. The cache the reads give is stale, so it goes red when the
// patch gate reads through it, as it does when a changed key is ignored, or key order counts.
func TestCheck(t *testing.T) {
	tagSetup(t)
	if root := os.Getenv(checkFixtureEnv); root != "" {
		checkRecordFixture(t, root)
		return
	}
	t.Setenv("SWARM_GH_CACHE", t.TempDir())
	t.Setenv("SWARM_GH_FRESH", "")
	data := checkReadData(t)
	fx, shas := checkFixtureFor(t, data)
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			r := checkNew(fx, c, shas)
			out, err := r.d.Check(r.in)
			want := c.Check
			if want.Err == checkNoLine {
				want.Err = errCheckNoVersion.Error()
			}
			checkSame(t, "Check", checkGot(out, err), want)
			if c.Move != "" && err == nil {
				if c.Move != checkStay {
					fx.proj.git("push", "-q", "-f", "origin", fx.proj.shas[c.Move]+":refs/heads/"+c.Base)
				}
				out, err = r.d.Moved(r.in, out)
				if c.Moved == nil {
					t.Fatalf("case %s moves, and has no recorded want for Moved", c.Name)
				}
				checkSame(t, "Moved", checkGot(out, err), *c.Moved)
			}
			r.check(t, checkWantGh(c.WantGh, shas))
		})
	}
}

// checkWantGh is want with each @<name>@ in an arg replaced by that commit's SHA.
func checkWantGh(want [][]string, shas *strings.Replacer) [][]string {
	out := make([][]string, len(want))
	for i, args := range want {
		for _, a := range args {
			out[i] = append(out[i], shas.Replace(a))
		}
	}
	return out
}

// TestCheckCompare checks what the recorded cases do not reach: a field past 4300 digits, read as its
// value as the recording's python3 3.9 reads it (3.11 and later raise there); Python's tuple compare
// on fields of other lengths and with leading zeros; and the pop of a version only the head has.
func TestCheckCompare(t *testing.T) {
	long := strings.Repeat("1", 4301)
	for _, tc := range []struct{ name, old, head, want string }{
		{"a field past 4300 digits", `{"version":"1.2.0"}`, `{"version":"1.2.` + long + `"}`, ""},
		{"a longer field above", `{"version":"9.9.9"}`, `{"version":"10.0.0"}`, ""},
		{"a shorter field below", `{"version":"10.0.0"}`, `{"version":"9.9.10"}`, "its version 9.9.10 is not greater than '10.0.0' on main"},
		{"leading zeros read as their value", `{"version":"1.2.0"}`, `{"version":"01.02.0001"}`, ""},
		{"no version at the base", `{"name":"x"}`, `{"name":"x","version":"1.0.0"}`, "its version 1.0.0 is not greater than None on main"},
	} {
		if got := checkCompare(tc.old, tc.head, "main"); got != tc.want {
			t.Errorf("%s: got %q; want %q", tc.name, got, tc.want)
		}
	}
}
