package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// nonfixTestJSON holds the walk's cases, each a run of non_fix_change on the fixture nonfixTestBuild
// makes (a port of tests/non_fix_test.sh's), with its want recorded from bin/lib/board.sh under bash
// 3.2: the exit, the lines, the why, the gh calls and the cache files left. commits holds each fixture
// commit's SHA in the recording run, so a fixture that no longer builds the same commits fails before
// any case runs. parse holds gh lists, each with what the Python in non_fix_change printed for it.
const nonfixTestJSON = "testdata/nonfix.json"

// nonfixTestFixtureEnv, when set, names a folder TestNonFixChange builds the fixture in and keeps,
// with shas.tsv (each commit's name and SHA) and prs.json (the list the stub gh prints), for the
// recording run: it then runs no case.
const nonfixTestFixtureEnv = "NONFIX_FIXTURE"

// nonfixTestRepo is the repo every case asks about: no plugin's own repo, so only the rules every
// repo has apply.
const nonfixTestRepo = "o/r"

// nonfixTestPlugin is the plugin repo the cases' PluginRepo answers.
const nonfixTestPlugin = "ashourixyz/swarm-dev"

// The clones a case can run in, beside the fixture's repo.
const (
	nonfixTestShallow   = "shallow"    // one commit deep, at s13, with the tag
	nonfixTestShallowFM = "shallow-fm" // one commit deep, at fixmain, with the tag
)

// The boards a case can name: docs/ and board/ in the repo, or one outside it.
const (
	nonfixTestDocs    = "docs"
	nonfixTestBoard   = "board"
	nonfixTestOutside = "outside"
)

// What the stub gh does in a case.
const (
	nonfixTestList  = "list"  // prints the fixture's list
	nonfixTestFail  = "fail"  // exits 1
	nonfixTestSleep = "sleep" // runs until it is cut, up to nonfixTestCap
)

// The report deadlines a case can run under: one a second ahead, or one a second past.
const (
	nonfixTestAhead = "ahead"
	nonfixTestPast  = "past"
)

// nonfixTestCap is the longest the sleeping gh runs: a call that is never cut ends here, so a missing
// deadline fails the case on its elapsed time rather than hanging the test.
const nonfixTestCap = 30 * time.Second

// nonfixTestCutBy is how soon a cut case must end: well before the sleeping gh's cap.
const nonfixTestCutBy = 15 * time.Second

// nonfixTestReportSeconds is REPORT_SECONDS in the cut cases.
const nonfixTestReportSeconds = "1"

// nonfixTestPR is one merged PR the stub gh lists: its merge commit by fixture name, "" for one gh
// gives no commit for, and its author's login.
type nonfixTestPR struct {
	number int
	head   string
	commit string
	author string
}

// nonfixTestRun is one non_fix_change run a case makes before its own, with gh listing the PRs, to
// fill the cache.
type nonfixTestRun struct {
	Board string `json:"board"`
	From  string `json:"from"`
	To    string `json:"to"`
}

type nonfixTestWant struct {
	Code  int      `json:"code"`
	Out   []string `json:"out"`
	Err   string   `json:"err"`
	Gh    []string `json:"gh"`
	Cache []string `json:"cache"`
	// CacheText is each cache file's bytes, by its name.
	CacheText map[string]string `json:"cache_text"`
}

// nonfixTestCase is one run: from and to are fixture commit names, or refs as git reads them.
type nonfixTestCase struct {
	Name   string          `json:"name"`
	Clone  string          `json:"clone,omitempty"`
	Board  string          `json:"board"`
	From   string          `json:"from"`
	To     string          `json:"to"`
	Repo   string          `json:"repo,omitempty"` // nonfixTestRepo when ""
	Prior  []nonfixTestRun `json:"prior,omitempty"`
	Gh     string          `json:"gh"`
	Fresh  bool            `json:"fresh,omitempty"`
	Dirty  bool            `json:"dirty,omitempty"`
	Wait   string          `json:"wait,omitempty"`
	Report string          `json:"report,omitempty"`
	Want   *nonfixTestWant `json:"want"`
}

// nonfixTestParse is one gh list and the lines non_fix_change's Python printed for it, "<oid> <number>
// <head> <author>" each, or fail when it exited non-zero.
type nonfixTestParse struct {
	Name  string   `json:"name"`
	Input string   `json:"input"`
	Lines []string `json:"lines"`
	Fail  bool     `json:"fail"`
}

type nonfixTestData struct {
	Commits map[string]string `json:"commits"`
	Cases   []nonfixTestCase  `json:"cases"`
	Parse   []nonfixTestParse `json:"parse"`
}

// nonfixTestRead reads nonfixTestJSON, failing the test when it has no cases or a case has no
// recorded want.
func nonfixTestRead(t *testing.T) nonfixTestData {
	t.Helper()
	b, err := os.ReadFile(nonfixTestJSON)
	if err != nil {
		t.Fatal(err)
	}
	var d nonfixTestData
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("%s: %v", nonfixTestJSON, err)
	}
	if len(d.Cases) == 0 || len(d.Commits) == 0 || len(d.Parse) == 0 {
		t.Fatalf("%s has %d cases, %d commits and %d lists; want some of each", nonfixTestJSON, len(d.Cases), len(d.Commits), len(d.Parse))
	}
	for _, c := range d.Cases {
		if c.Want == nil {
			t.Fatalf("%s: case %q has no recorded want", nonfixTestJSON, c.Name)
		}
	}
	return d
}

// nonfixTestFixture is the built fixture: its repo, the folder its clones are in, and its PRs.
type nonfixTestFixture struct {
	*nonfixRulesRepo
	root string
	prs  []nonfixTestPR
}

// story writes docs/stories/<slug>.md as the bash test's story does: front, then after the front
// matter a heading and body.
func (f *nonfixTestFixture) story(slug string, front []string, body ...string) {
	lines := append(append([]string{"---"}, front...), "---", "", "# A story")
	f.write(nonfixRulesBoardRel+"stories/"+slug+".md", strings.Join(append(lines, body...), "\n")+"\n")
}

// pr lists PR n from head, merged as the commit named commit, by author ("t" when "").
func (f *nonfixTestFixture) pr(n int, head, commit, author string) {
	if author == "" {
		author = "t"
	}
	f.prs = append(f.prs, nonfixTestPR{number: n, head: head, commit: commit, author: author})
}

// merge merges branch into main with --no-ff, a second after the last commit, as name.
func (f *nonfixTestFixture) merge(branch, name string) {
	f.t.Helper()
	f.git("checkout", "-q", "main")
	f.tick++
	f.git("merge", "-q", "--no-ff", branch, "-m", "Merge "+branch)
	f.shas[name] = f.git("rev-parse", "HEAD")
	f.order = append(f.order, name)
}

// ready is a ready code story's front matter, then more.
func nonfixTestReady(more ...string) []string {
	return append([]string{"status: ready", "kind: code"}, more...)
}

// nonfixTestBuild makes the fixture under root as tests/non_fix_test.sh makes it, with fixed dates
// and identity: the repo at root/proj, tagged v1.2.0 at old, its boards in docs/ and board/, and the
// two shallow clones. Each commit is named as the bash test names its SHA, lower-cased.
func nonfixTestBuild(t *testing.T, root string) *nonfixTestFixture {
	t.Helper()
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &nonfixTestFixture{nonfixRulesRepo: &nonfixRulesRepo{t: t, dir: filepath.Join(root, "proj"), env: nonfixRulesEnv(cfg), shas: map[string]string{}}, root: root}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f.git("init", "-q")
	f.write(".git/info/exclude", ".claude/\n.swarm/\n")
	f.write("docs/stories/README.md", "# Stories\n")
	f.write("board/stories/README.md", "# Stories\n")
	f.write("bin/a", "a\n")
	f.story("old", nonfixTestReady())
	f.commit("init")
	f.write("bin/old", "old\n")
	f.story("old", []string{"status: done", "kind: code"})
	f.commit("old")
	f.pr(1, "story/old", "old", "")
	f.git("tag", "v1.2.0")
	nonfixTestPlan(f)
	nonfixTestMerges(f)
	nonfixTestBots(f)
	f.pr(99, "story/s2", "", "")
	f.git("branch", "s13-tip", f.shas["s13"])
	f.git("branch", "fm-tip", f.shas["fixmain"])
	for _, c := range [][2]string{{nonfixTestShallow, "s13-tip"}, {nonfixTestShallowFM, "fm-tip"}} {
		dir := filepath.Join(root, c[0])
		f.git("clone", "-q", "--depth", "1", "--branch", c[1], "file://"+f.dir, dir)
		clone := &nonfixRulesRepo{t: t, dir: dir, env: f.env}
		clone.git("fetch", "-q", "--depth", "1", "origin", "tag", "v1.2.0")
		clone.write(".git/info/exclude", ".claude/\n.swarm/\n")
	}
	return f
}

// nonfixTestPlan is the planner's board PR, then the squash merges and direct pushes before s7.
func nonfixTestPlan(f *nonfixTestFixture) {
	f.story("s1", nonfixTestReady("fix: true  # a fix"))
	f.story("s2", nonfixTestReady())
	f.story("s3", nonfixTestReady("fix: yes"))
	f.story("s4", nonfixTestReady("fix: true"))
	f.story("s5", nonfixTestReady())
	f.story("s6", nonfixTestReady(), "fix: true")
	for _, s := range []string{"s7", "s8"} {
		f.story(s, nonfixTestReady())
	}
	for _, s := range []string{"s9", "s10", "s11", "s13"} {
		f.story(s, nonfixTestReady("fix: true"))
	}
	f.commit("plan")
	f.pr(2, "board/plan", "plan", "")
	// The direct push, nopr, has no PR (number 0).
	for _, c := range []struct {
		name, file, text, head string
		n                      int
	}{
		{"s1", "bin/s1", "1", "story/s1", 3}, {"s2", "bin/s2", "2", "story/s2", 4}, {"s3", "bin/s3", "3", "story/s3", 5},
		{"handfix", "bin/x", "x", "fix/x", 6}, {"nopr", "bin/np", "np", "", 0}, {"fixmain", "bin/fm", "fm", "story/fix-main-abc1234", 7},
	} {
		f.write(c.file, c.text+"\n")
		f.commit(c.name)
		if c.n != 0 {
			f.pr(c.n, c.head, c.name, "")
		}
	}
	f.remove("docs/stories/s4.md")
	f.write("bin/s4", "4\n")
	f.commit("s4")
	f.pr(8, "story/s4", "s4", "")
	f.write("bin/fmd", "d\n")
	f.commit("decoy")
	f.pr(9, "story/fix-main-docs", "decoy", "")
	f.story("s5", nonfixTestReady("fix: true"))
	f.write("bin/s5", "5\n")
	f.commit("s5")
	f.pr(10, "story/s5", "s5", "")
	f.write("bin/s6", "6\n")
	f.commit("s6")
	f.pr(11, "story/s6", "s6", "")
}

// nonfixTestMerges is the --no-ff merges and the rebase merges, s7 to s13.
func nonfixTestMerges(f *nonfixTestFixture) {
	f.git("checkout", "-q", "-b", "story/s7")
	f.write("bin/s7", "7\n")
	f.commit("s7side")
	f.merge("story/s7", "noff")
	f.pr(12, "story/s7", "noff", "")
	// s8's first commit adds fix: true to its own story, its second changes code.
	f.story("s8", nonfixTestReady("fix: true"))
	f.commit("mark")
	f.write("bin/s8", "8\n")
	f.commit("reb")
	f.pr(13, "story/s8", "reb", "")
	f.write("bin/s9a", "9\n")
	f.commit("reb1")
	f.write("bin/s9b", "9\n")
	f.commit("reb2")
	f.pr(14, "story/s9", "reb2", "")
	f.story("s10", nonfixTestReady("fix: false"))
	f.commit("s10-unmark")
	f.write("bin/s10", "10\n")
	f.commit("unmark")
	f.pr(15, "story/s10", "unmark", "")
	f.remove("docs/stories/s11.md")
	f.commit("s11-rm")
	f.write("bin/s11", "11\n")
	f.commit("gone")
	f.pr(16, "story/s11", "gone", "")
	f.story("s12", nonfixTestReady("fix: true"))
	f.commit("s12-add")
	f.git("checkout", "-q", "-b", "story/s12")
	f.remove("docs/stories/s12.md")
	f.write("bin/s12", "12\n")
	f.commit("s12side")
	f.merge("story/s12", "noff2")
	f.pr(17, "story/s12", "noff2", "")
	f.story("s13", nonfixTestReady("fix: false"))
	f.commit("s13-unmark")
	f.remove("docs/stories/s13.md")
	f.commit("s13-rm")
	f.write("bin/s13", "13\n")
	f.commit("s13")
	f.pr(18, "story/s13", "s13", "")
}

// nonfixTestBots is the dependency bots' version bumps, after s13.
func nonfixTestBots(f *nonfixTestFixture) {
	const ci, action = ".github/workflows/ci.yml", ".github/actions/setup/action.yml"
	f.write(ci, "uses: actions/checkout@1111111\n")
	f.write("go.mod", "module x\n")
	f.write("sub/go.sum", "")
	f.write(action, "uses: actions/setup-go@1111111\n")
	f.commit("wf")
	f.pr(30, "story/s1", "wf", "")
	for _, c := range []struct {
		name, pin, head, author string
		n                       int
	}{
		{"db", "2222222", "dependabot/github_actions/actions-9b754199e2", "app/dependabot", 31},
		{"db-more", "3333333", "dependabot/github_actions/more", "app/dependabot", 32},
		{"db-user", "4444444", "dependabot/github_actions/by-hand", "alice", 33},
		{"db-branch", "5555555", "bump-actions", "app/dependabot", 34},
		{"db-cross", "6666666", "renovate/actions", "app/dependabot", 35},
	} {
		f.write(ci, "uses: actions/checkout@"+c.pin+"\n")
		if c.name == "db-more" {
			f.write("bin/b", "b\n")
		}
		f.commit(c.name)
		f.pr(c.n, c.head, c.name, c.author)
	}
	f.write("go.mod", "module x\ngo 1.22\n")
	f.write("sub/go.sum", "h\n")
	f.write(action, "uses: actions/setup-go@2222222\n")
	f.commit("rv")
	f.pr(36, "renovate/go-deps", "rv", "app/renovate")
}

// nonfixTestListJSON is the list the stub gh prints, as the bash test's write_prs writes it: each
// PR's number, head, merge commit and author, and a bot's is_bot.
func nonfixTestListJSON(t *testing.T, f *nonfixTestFixture) []byte {
	t.Helper()
	var items []map[string]any
	for _, p := range f.prs {
		item := map[string]any{"number": p.number, "headRefName": p.head, "mergeCommit": nil}
		if p.commit != "" {
			item["mergeCommit"] = map[string]any{"oid": f.shas[p.commit]}
			item["author"] = map[string]any{"login": p.author, "is_bot": strings.HasPrefix(p.author, "app/")}
		}
		items = append(items, item)
	}
	b, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// nonfixTestRecordFixture builds the fixture in root and keeps it, for the recording run, with
// shas.tsv (each commit's name and SHA, a tab between, oldest first) and prs.json.
func nonfixTestRecordFixture(t *testing.T, root string) {
	t.Helper()
	f := nonfixTestBuild(t, root)
	var b strings.Builder
	for _, n := range f.order {
		b.WriteString(n + "\t" + f.shas[n] + "\n")
	}
	if err := os.WriteFile(filepath.Join(root, "shas.tsv"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "prs.json"), nonfixTestListJSON(t, f), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nonfixTestHost is the stub gh: it lists the fixture's PRs, fails, or runs until its context ends,
// up to nonfixTestCap. It keeps each call's arguments, and the time left on its context's deadline.
type nonfixTestHost struct {
	do    string
	list  []byte
	calls *[][]string
	left  *time.Duration
}

func (h nonfixTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, args)
	if dl, ok := ctx.Deadline(); ok && h.left != nil {
		*h.left = time.Until(dl)
	}
	switch h.do {
	case nonfixTestFail:
		return iface.GhResult{Exit: 1}
	case nonfixTestSleep:
		select {
		case <-ctx.Done():
			return iface.GhResult{Exit: -1, CutShort: true}
		case <-time.After(nonfixTestCap):
			return iface.GhResult{Stdout: h.list}
		}
	}
	return iface.GhResult{Stdout: h.list}
}

// nonfixTestReads is the judge's reads (nonfixRulesReads) with the cache over ghcache, the Go the
// wiring runs, in the folder SWARM_GH_CACHE names. It counts the puts.
type nonfixTestReads struct {
	nonfixRulesReads
	puts *int
}

func (r nonfixTestReads) NonFixGet(k NonFixKey) (string, bool) {
	return ghcache.Cache{Store: store.Files{}}.GetNonFix(ghcache.NonFix(k))
}

func (r nonfixTestReads) NonFixPut(k NonFixKey, answer string) {
	*r.puts++
	// bash hands the answer over with <<<, which adds a newline; PutNonFix takes it off.
	ghcache.Cache{Store: store.Files{}}.PutNonFix(ghcache.NonFix(k), []byte(answer+"\n"))
}

// nonfixTestRig is what a case runs with: its git and gh calls and its puts, kept.
type nonfixTestRig struct {
	git   []iface.GitCall
	gh    [][]string
	left  time.Duration
	puts  int
	cache string
}

// deps is the Deps a run on board in the folder dir takes, gh doing do.
func (g *nonfixTestRig) deps(dir, board, do string, list []byte) Deps {
	d := Deps{
		Repo: nonfixRulesCutRepo{calls: &g.git}, Host: nonfixTestHost{do: do, list: list, calls: &g.gh, left: &g.left},
		Reads:      nonfixTestReads{nonfixRulesReads: nonfixRulesReads{projectDir: dir, pluginRepo: nonfixTestPlugin}, puts: &g.puts},
		ProjectDir: dir, BoardRel: board + "/", BoardInRepo: board != nonfixTestOutside,
		Excludes: []string{":(exclude)" + board + "/"}, Clock: time.Now,
	}
	if !d.BoardInRepo {
		d.BoardRel, d.Excludes = "", nil
	}
	return d
}

// files is every file under the cache's folder, its path from there, sorted.
func (g *nonfixTestRig) files(t *testing.T) []string {
	t.Helper()
	got := []string{}
	err := filepath.WalkDir(g.cache, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(g.cache, p)
		got = append(got, filepath.ToSlash(rel))
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	slices.Sort(got)
	return got
}

// nonfixTestRef is a case's from or to: a fixture commit's SHA by its name, else the ref as given.
func nonfixTestRef(shas map[string]string, ref string) string {
	if s, ok := shas[ref]; ok {
		return s
	}
	return ref
}

// nonfixTestRunCase runs c on the fixture: its prior runs with gh listing, then its own run, the
// cache empty before them. It gives the run's answer as bash's would read: its exit, lines and why.
func nonfixTestRunCase(t *testing.T, f *nonfixTestFixture, list []byte, c nonfixTestCase) (*nonfixTestRig, nonfixTestWant, time.Duration) {
	t.Helper()
	g := &nonfixTestRig{cache: filepath.Join(t.TempDir(), "gh-cache")}
	t.Setenv("SWARM_GH_CACHE", g.cache)
	t.Setenv("SWARM_GH_FRESH", "")
	dir := f.dir
	if c.Clone != "" {
		dir = filepath.Join(f.root, c.Clone)
	}
	for _, p := range c.Prior {
		if _, err := g.deps(dir, p.Board, nonfixTestList, list).NonFixChange(nonfixTestRepo, nonfixTestRef(f.shas, p.From), nonfixTestRef(f.shas, p.To)); err != nil {
			t.Fatalf("case %s: prior run %v: %v", c.Name, p, err)
		}
	}
	if c.Fresh {
		t.Setenv("SWARM_GH_FRESH", "1")
	}
	if c.Dirty {
		nonfixTestDirty(t, dir)
	}
	g.git, g.gh, g.puts = nil, nil, 0
	d := g.deps(dir, c.Board, c.Gh, list)
	d.NonFixWait = c.Wait
	switch c.Report {
	case nonfixTestAhead:
		d.ReportEnd, d.ReportSeconds = time.Now().Add(time.Second), nonfixTestReportSeconds
	case nonfixTestPast:
		d.ReportEnd, d.ReportSeconds = time.Now().Add(-time.Second), nonfixTestReportSeconds
	}
	repo := c.Repo
	if repo == "" {
		repo = nonfixTestRepo
	}
	start := time.Now()
	lines, err := d.NonFixChange(repo, nonfixTestRef(f.shas, c.From), nonfixTestRef(f.shas, c.To))
	took := time.Since(start)
	got := nonfixTestWant{Out: lines, Gh: []string{}, Cache: g.files(t), CacheText: map[string]string{}}
	for _, name := range got.Cache {
		b, err := os.ReadFile(filepath.Join(g.cache, name))
		if err != nil {
			t.Fatal(err)
		}
		got.CacheText[name] = string(b)
	}
	if got.Out == nil {
		got.Out = []string{}
	}
	if err != nil {
		got.Code, got.Err = 1, err.Error()
	}
	for _, call := range g.gh {
		got.Gh = append(got.Gh, strings.Join(call, " "))
	}
	return g, got, took
}

// nonfixTestDirty gives s2 fix: true in dir's checkout, and done in the board's state, as the bash
// test does: the walk reads git at the commits alone, so neither changes its answer. The checkout
// is put back after the test.
func nonfixTestDirty(t *testing.T, dir string) {
	t.Helper()
	p := filepath.Join(dir, "docs/stories/s2.md")
	was, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.WriteFile(p, was, 0o644); err != nil {
			t.Error(err)
		}
	})
	if err := os.WriteFile(p, []byte("---\nstatus: done\nkind: code\nfix: true\n---\n\n# A story\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, ".swarm/board-state/stories")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "s2"), []byte("status: done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nonfixTestFixtureFor builds the fixture in a temp dir and checks it made the recorded commits.
func nonfixTestFixtureFor(t *testing.T, data nonfixTestData) *nonfixTestFixture {
	t.Helper()
	f := nonfixTestBuild(t, t.TempDir())
	for name, want := range data.Commits {
		if got := f.shas[name]; got != want {
			t.Fatalf("fixture commit %q is %s, recorded as %s: the fixture no longer builds what the wants were recorded on", name, got, want)
		}
	}
	if len(f.shas) != len(data.Commits) {
		t.Fatalf("the fixture makes %d commits, %d recorded", len(f.shas), len(data.Commits))
	}
	return f
}

// nonfixTestZone is a time zone 14 hours east of UTC, where the fixture's commits, at 10:00 UTC, fall
// on the next day: a day read in local time then differs from the UTC day bash reads.
var nonfixTestZone = time.FixedZone("UTC+14", 14*60*60)

// TestNonFixChange runs the walk over every recorded case, each as bash's non_fix_change gave it: its
// exit, its lines, its why, its one gh call (the day before from's commit date in UTC, which the run
// reads in a zone where local time is a day on) and the cache files it leaves, rule<NonFixRule>-... where
// bash had rule3-.... It goes red when a change's row takes the wrong base or PR, a refusal's line drifts,
// an answer is cached that bash would not cache (a no-PR line, a read past an unlisted commit, a
// shallow edge, an empty range), a cached answer is missed or read when fresh, the day is read in
// local time, or a cut or failed gh reads as a list.
//
// It builds the fixture once, checks it makes the recorded commits, then runs the cases, the
// call-shape check and the wait check on it as subtests. With nonfixTestFixtureEnv set, it only builds
// the fixture for the recording run.
func TestNonFixChange(t *testing.T) {
	nonfixRulesUnsetGit(t)
	if root := os.Getenv(nonfixTestFixtureEnv); root != "" {
		nonfixTestRecordFixture(t, root)
		return
	}
	was := time.Local
	time.Local = nonfixTestZone
	t.Cleanup(func() { time.Local = was })
	data := nonfixTestRead(t)
	f := nonfixTestFixtureFor(t, data)
	list := nonfixTestListJSON(t, f)
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			g, got, took := nonfixTestRunCase(t, f, list, c)
			want := *c.Want
			if got.Code != want.Code || !slices.Equal(got.Out, want.Out) || got.Err != want.Err ||
				!slices.Equal(got.Gh, want.Gh) || !slices.Equal(got.Cache, want.Cache) || !maps.Equal(got.CacheText, want.CacheText) {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
			if c.Gh == nonfixTestSleep {
				nonfixTestCut(t, c, g, took)
			}
		})
	}
	t.Run("call shape", func(t *testing.T) { nonfixTestShape(t, f, list) })
	t.Run("wait", func(t *testing.T) { nonfixTestWaits(t, f, list) })
}

// nonfixTestCut checks a cut case beyond its want: it ended well before the sleeping gh's cap, a
// deadline already past started no gh and took no time to say so, and nothing was put in the cache.
// It goes red when gh runs under a context with no deadline, or one past the report's.
func nonfixTestCut(t *testing.T, c nonfixTestCase, g *nonfixTestRig, took time.Duration) {
	t.Helper()
	if took >= nonfixTestCutBy {
		t.Errorf("the cut case took %v; want under %v", took, nonfixTestCutBy)
	}
	if c.Report == nonfixTestPast && (len(g.gh) != 0 || took >= time.Second) {
		t.Errorf("a deadline already past ran gh %d times and took %v; want no gh, at once", len(g.gh), took)
	}
	if g.puts != 0 {
		t.Errorf("the cut case put %d answers in the cache; want none", g.puts)
	}
}

// nonfixTestShape checks the full range's calls, as tests/non_fix_test.sh does: one git log, the range's
// messages that the revert pairs read, and the changes one rev-list (first-parent, full history, the
// board's folder excluded) then one of every commit with its parents, each in the project dir within
// gitBound with no stdin. It goes red when the walk drops --full-history or the board's exclude, lists
// the changes twice, or reads git log for anything but the one read of the messages.
func nonfixTestShape(t *testing.T, f *nonfixTestFixture, list []byte) {
	g, got, _ := nonfixTestRunCase(t, f, list, nonfixTestCase{Name: "shape", Board: nonfixTestDocs, From: "v1.2.0", To: "s13", Gh: nonfixTestList})
	if got.Code != 0 || len(got.Gh) != 1 {
		t.Fatalf("got %+v; want an answer from one gh call", got)
	}
	span := f.shas["old"] + ".." + f.shas["s13"]
	want := []string{"rev-list --reverse --first-parent --full-history " + span + " -- . :(exclude)docs/",
		"rev-list --reverse --first-parent --parents " + span}
	var revLists, changeLists []string
	logs := 0
	for _, call := range g.git {
		line := strings.Join(call.Args, " ")
		if call.Args[0] == "log" {
			logs++
			if logs > 1 || line != "log -z --first-parent --no-show-signature --format=%H%n%B "+span {
				t.Errorf("git log ran: %q; want one read of the messages in %s", line, span)
			}
		}
		if call.Args[0] == "rev-list" {
			revLists = append(revLists, line)
			if slices.Contains(call.Args, "--reverse") && slices.Contains(call.Args, "--full-history") {
				changeLists = append(changeLists, line)
			}
		}
		if call.Bound != gitBound || call.Dir != f.dir || call.Stdin != "" {
			t.Errorf("git %q ran in %q within %v with stdin %q; want %q within %v, no stdin", line, call.Dir, call.Bound, call.Stdin, f.dir, gitBound)
		}
	}
	if len(revLists) < len(want) || !slices.Equal(revLists[:len(want)], want) || len(changeLists) != 1 {
		t.Errorf("rev-lists %q; want first %q, and one list of changes", revLists, want)
	}
}

// nonfixTestWaits checks the bound outside a report: NonFixWait's seconds when it is a whole number
// from 1 up, else nonfixWaitDefault (30). It goes red when an invalid wait is taken as given, or a
// valid one is not.
func nonfixTestWaits(t *testing.T, f *nonfixTestFixture, list []byte) {
	def := nonfixWaitDefault * time.Second
	for wait, want := range map[string]time.Duration{"": def, "0": def, "abc": def,
		"07": def, "-5": def, "5": 5 * time.Second, "90": 90 * time.Second} {
		g := &nonfixTestRig{cache: filepath.Join(t.TempDir(), "gh-cache")}
		t.Setenv("SWARM_GH_CACHE", g.cache)
		d := g.deps(f.dir, nonfixTestDocs, nonfixTestList, list)
		d.NonFixWait = wait
		if _, err := d.NonFixChange(nonfixTestRepo, "v1.2.0", f.shas["s1"]); err != nil {
			t.Fatal(err)
		}
		if g.left > want || g.left < want-time.Second {
			t.Errorf("wait %q: gh's context had %v left; want %v", wait, g.left, want)
		}
	}
}

// TestNonFixParse reads each recorded gh list as the walk does, and checks it against what
// non_fix_change's Python printed, folded by merge commit as its awk folds them (a later PR with
// the same commit wins). It goes red when an oid, number, head or login is read more loosely or more
// strictly than the Python reads it, or a list the Python fails on is read, such as one whose kept
// row has a lone surrogate escape, which a bot's head could carry past the bot rule.
func TestNonFixParse(t *testing.T) {
	for _, c := range nonfixTestRead(t).Parse {
		got, ok := nonfixParse([]byte(c.Input))
		if ok == c.Fail {
			t.Errorf("%s: read %v; want failed %v", c.Name, ok, c.Fail)
			continue
		}
		if !ok {
			// The Python's lines before it failed are no answer.
			continue
		}
		want := map[string]nonfixPR{}
		for _, l := range c.Lines {
			f := strings.Fields(l)
			if len(f) != 4 {
				t.Fatalf("%s: recorded line %q is not four fields", c.Name, l)
			}
			want[f[0]] = nonfixPR{number: f[1], head: f[2], author: f[3]}
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", c.Name, got, want)
		}
	}
}

// nonfixTestRowSpec is one row ChangeRows gives: its change, base and parent by fixture commit name
// ("-" for none), then its PR's number, head and author, all "" for a change no PR lists.
type nonfixTestRowSpec [6]string

// nonfixTestRowCases are ranges whose rows are written out. On the docs board from the tag to
// db-user: a squash merge's base is the last listed commit before it, a --no-ff merge's is its first
// parent, a direct push and a rebase merge's middle commit have no PR, and a bot's PR has its login.
// On the board/ board, the planner's commit is a change, and its base is from, named by the tag. In
// the shallow clone, the edge commit has no parent.
var nonfixTestRowCases = []struct {
	name, clone, board, from, to string
	rows                         []nonfixTestRowSpec
}{
	{"the tag to db-user", "", nonfixTestDocs, "v1.2.0", "db-user", []nonfixTestRowSpec{
		{"s1", "plan", "plan", "3", "story/s1", "t"}, {"s2", "s1", "s1", "4", "story/s2", "t"},
		{"s3", "s2", "s2", "5", "story/s3", "t"}, {"handfix", "s3", "s3", "6", "fix/x", "t"},
		{"nopr", "handfix", "handfix", "", "", ""}, {"fixmain", "handfix", "nopr", "7", "story/fix-main-abc1234", "t"},
		{"s4", "fixmain", "fixmain", "8", "story/s4", "t"}, {"decoy", "s4", "s4", "9", "story/fix-main-docs", "t"},
		{"s5", "decoy", "decoy", "10", "story/s5", "t"}, {"s6", "s5", "s5", "11", "story/s6", "t"},
		{"noff", "s6", "s6", "12", "story/s7", "t"}, {"reb", "noff", "mark", "13", "story/s8", "t"},
		{"reb1", "reb", "reb", "", "", ""}, {"reb2", "reb", "reb1", "14", "story/s9", "t"},
		{"unmark", "reb2", "s10-unmark", "15", "story/s10", "t"}, {"gone", "unmark", "s11-rm", "16", "story/s11", "t"},
		{"noff2", "s12-add", "s12-add", "17", "story/s12", "t"}, {"s13", "noff2", "s13-rm", "18", "story/s13", "t"},
		{"wf", "s13", "s13", "30", "story/s1", "t"},
		{"db", "wf", "wf", "31", "dependabot/github_actions/actions-9b754199e2", "app/dependabot"},
		{"db-more", "db", "db", "32", "dependabot/github_actions/more", "app/dependabot"},
		{"db-user", "db-more", "db-more", "33", "dependabot/github_actions/by-hand", "alice"},
	}},
	{"the board/ board's first change", "", nonfixTestBoard, "v1.2.0", "s1", []nonfixTestRowSpec{
		{"plan", "old", "old", "2", "board/plan", "t"}, {"s1", "plan", "plan", "3", "story/s1", "t"},
	}},
	{"a shallow clone's edge", nonfixTestShallow, nonfixTestDocs, "v1.2.0", "HEAD", []nonfixTestRowSpec{
		{"s13", "old", "-", "18", "story/s13", "t"},
	}},
}

// nonfixTestRow is spec as a NonFixRow, each commit name as its SHA.
func nonfixTestRow(shas map[string]string, spec nonfixTestRowSpec) NonFixRow {
	sha := func(name string) string {
		if name == "-" {
			return name
		}
		return shas[name]
	}
	return NonFixRow{Change: sha(spec[0]), Base: sha(spec[1]), Parent: sha(spec[2]), Number: spec[3], Head: spec[4], Author: spec[5]}
}

// nonfixTestJudged is JudgeChange's lines over rows, from the commit from names, as NonFixChange
// gives them: each line that is not "", in order.
func nonfixTestJudged(t *testing.T, d Deps, repo, from string, rows []NonFixRow) []string {
	t.Helper()
	sha, ok := d.nonfixCommit(from)
	if !ok {
		t.Fatalf("git cannot read %q", from)
	}
	own, lines := d.Own(repo), []string{}
	for _, r := range rows {
		if line, _, _ := d.JudgeChange(own, sha, r, nil); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// TestChangeRows runs ChangeRows on the walk's fixture and stub gh. Over each recorded case with no
// prior run, it gives bash's why for a refusal, makes bash's gh calls, puts nothing in the cache, and
// gives no row for a range with no change; JudgeChange over its rows gives bash's lines, which
// TestNonFixChange holds NonFixChange to. Over each written-out range, it gives those rows, oldest
// first, after a NonFixChange over the same range filled the cache, with one gh call of its own. It
// goes red when ChangeRows skips a check NonFixChange makes, joins a row on another base, parent or
// PR, passes from to the join as given rather than as its SHA, or reads or writes the cache.
func TestChangeRows(t *testing.T) {
	nonfixRulesUnsetGit(t)
	was := time.Local
	time.Local = nonfixTestZone
	t.Cleanup(func() { time.Local = was })
	data := nonfixTestRead(t)
	f := nonfixTestFixtureFor(t, data)
	list := nonfixTestListJSON(t, f)
	for _, c := range data.Cases {
		// A prior run fills the cache for a case whose want is the cached answer: ChangeRows reads none.
		if len(c.Prior) > 0 {
			continue
		}
		t.Run(c.Name, func(t *testing.T) { nonfixTestRowsRecorded(t, f, list, c) })
	}
	for _, c := range nonfixTestRowCases {
		t.Run("rows: "+c.name, func(t *testing.T) {
			g := &nonfixTestRig{cache: filepath.Join(t.TempDir(), "gh-cache")}
			t.Setenv("SWARM_GH_CACHE", g.cache)
			t.Setenv("SWARM_GH_FRESH", "")
			dir := f.dir
			if c.clone != "" {
				dir = filepath.Join(f.root, c.clone)
			}
			d := g.deps(dir, c.board, nonfixTestList, list)
			from, to := nonfixTestRef(f.shas, c.from), nonfixTestRef(f.shas, c.to)
			lines, err := d.NonFixChange(nonfixTestRepo, from, to)
			if err != nil {
				t.Fatal(err)
			}
			before := len(g.gh)
			rows, err := d.ChangeRows(nonfixTestRepo, from, to)
			if err != nil {
				t.Fatal(err)
			}
			want := []NonFixRow{}
			for _, spec := range c.rows {
				want = append(want, nonfixTestRow(f.shas, spec))
			}
			if !slices.Equal(rows, want) {
				t.Errorf("rows\n got  %+v\n want %+v", rows, want)
			}
			if calls := len(g.gh) - before; calls != 1 {
				t.Errorf("ChangeRows made %d gh calls after NonFixChange's; want 1", calls)
			}
			if got := nonfixTestJudged(t, d, nonfixTestRepo, from, rows); !slices.Equal(got, lines) {
				t.Errorf("JudgeChange over the rows gives %q; NonFixChange gave %q", got, lines)
			}
		})
	}
}

// nonfixTestRowsRecorded runs ChangeRows as c's own run, the cache empty, and checks it against c's
// recorded want.
func nonfixTestRowsRecorded(t *testing.T, f *nonfixTestFixture, list []byte, c nonfixTestCase) {
	t.Helper()
	g := &nonfixTestRig{cache: filepath.Join(t.TempDir(), "gh-cache")}
	t.Setenv("SWARM_GH_CACHE", g.cache)
	t.Setenv("SWARM_GH_FRESH", "")
	dir := f.dir
	if c.Clone != "" {
		dir = filepath.Join(f.root, c.Clone)
	}
	if c.Dirty {
		nonfixTestDirty(t, dir)
	}
	d := g.deps(dir, c.Board, c.Gh, list)
	d.NonFixWait = c.Wait
	switch c.Report {
	case nonfixTestAhead:
		d.ReportEnd, d.ReportSeconds = time.Now().Add(time.Second), nonfixTestReportSeconds
	case nonfixTestPast:
		d.ReportEnd, d.ReportSeconds = time.Now().Add(-time.Second), nonfixTestReportSeconds
	}
	repo := c.Repo
	if repo == "" {
		repo = nonfixTestRepo
	}
	from := nonfixTestRef(f.shas, c.From)
	rows, err := d.ChangeRows(repo, from, nonfixTestRef(f.shas, c.To))
	want, gh := *c.Want, []string{}
	for _, call := range g.gh {
		gh = append(gh, strings.Join(call, " "))
	}
	if !slices.Equal(gh, want.Gh) {
		t.Errorf("gh calls %q; want %q", gh, want.Gh)
	}
	if files := g.files(t); len(files) != 0 {
		t.Errorf("ChangeRows left cache files %q; want none", files)
	}
	switch {
	case want.Code != 0:
		if err == nil || err.Error() != want.Err || rows != nil {
			t.Errorf("got rows %+v, error %v; want no row and %q", rows, err, want.Err)
		}
	case err != nil:
		t.Fatalf("error %v; want lines %q", err, want.Out)
	case len(want.Gh) == 0 && len(rows) != 0:
		t.Errorf("a range with no change gave rows %+v; want none", rows)
	default:
		if got := nonfixTestJudged(t, d, repo, from, rows); !slices.Equal(got, want.Out) {
			t.Errorf("JudgeChange over the rows gives %q; want %q", got, want.Out)
		}
	}
}

// nonfixTestCommit commits the whole tree under message, a second after the last commit, and gives its
// SHA.
func nonfixTestCommit(f *nonfixRulesRepo, message string) string {
	f.t.Helper()
	f.tick++
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", message)
	return f.git("rev-parse", "HEAD")
}

// nonfixTestRevert is one revert pair case: on a branch from the range's start, PR #20 (story/<slug>)
// adds bin/rv and takes its story off the board, then revert makes the later commits, each of whose
// SHAs is PR #21, #22 and on. want and used are the gate's lines and accepted: lines, each %[n]s the
// seven characters of the case's nth commit, %[1]s being #20's; cut names the git call that is cut.
type nonfixTestRevert struct {
	name, slug string
	revert     func(f *nonfixRulesRepo, change string) []string
	heads      []string // the later commits' PR heads, in order
	want, used []string
	cut        string
	put        bool
}

// TestRevertPairs runs the gate over a PR and the commits after it that may revert it, in a repo that
// is not the plugin's own. It goes red when a revert by git's or GitHub's message does not take both
// rows out with one accepted: line, when a revert whose diff outside the board differs pairs, when the
// board's own files stop a pair, when a message naming a change outside the range pairs, when a cut git
// read pairs or is cached, and when a revert of a revert takes the original change out.
func TestRevertPairs(t *testing.T) {
	nonfixRulesUnsetGit(t)
	f := nonfixRulesBuild(t, t.TempDir())
	f.write("bin/out", "out\n")
	out := nonfixTestCommit(f, "Add out (#19)")
	f.story("s-rv")
	f.story("s-rvfix", "fix: true")
	f.story("s-rr")
	from := nonfixTestCommit(f, "Plan the reverts (#7)")
	gitRevert := func(f *nonfixRulesRepo, change string) []string {
		f.tick++
		f.git("revert", "--no-edit", change)
		return []string{f.git("rev-parse", "HEAD")}
	}
	byHand := func(message string, files map[string]string) func(*nonfixRulesRepo, string) []string {
		return func(f *nonfixRulesRepo, change string) []string {
			for p, text := range files {
				if text == "" {
					f.remove(p)
				} else {
					f.write(p, text)
				}
			}
			return []string{nonfixTestCommit(f, fmt.Sprintf(message, change))}
		}
	}
	const rv = "revert-20-story/s-rv"
	a := "%[1]s #20 story/s-rv: docs/stories/s-rv.md had no fix: true before the merge"
	b := "%[2]s #21 " + rv + ": not a story or fix-main branch"
	pair := "accepted: %[1]s #20 reverted by %[2]s #21"
	for _, c := range []nonfixTestRevert{
		{name: "git revert, the story file back too", slug: "s-rv", revert: gitRevert, heads: []string{rv}, used: []string{pair}, put: true},
		{name: "GitHub's revert PR", slug: "s-rv", revert: byHand("Revert \"Add rv (#20)\" (#21)\n\nReverts o/r#20\n", map[string]string{"bin/rv": ""}),
			heads: []string{rv}, used: []string{pair}, put: true},
		{name: "GitHub's revert PR of another repo", slug: "s-rv", revert: byHand("Revert (#21)\n\nReverts o/other#20\n", map[string]string{"bin/rv": ""}),
			heads: []string{rv}, want: []string{a, b}, put: true},
		{name: "a revert one line off", slug: "s-rv", revert: byHand("Revert\n\nThis reverts commit %s.\n", map[string]string{"bin/rv": "1\n"}),
			heads: []string{rv}, want: []string{a, b}, put: true},
		{name: "a revert that leaves the story off the board", slug: "s-rv", revert: byHand("Revert\n\nThis reverts commit %s, outside the board.\n", map[string]string{"bin/rv": ""}),
			heads: []string{rv}, used: []string{pair}, put: true},
		{name: "a revert of a change before the range", slug: "s-rvfix", revert: byHand("Revert\n\nThis reverts commit "+out+".\n", map[string]string{"bin/out": ""}),
			heads: []string{rv}, want: []string{b}, put: true},
		{name: "GitHub's revert PR of a PR before the range", slug: "s-rvfix", revert: byHand("Revert (#21)\n\nReverts o/r#19\n", map[string]string{"bin/out": ""}),
			heads: []string{rv}, want: []string{b}, put: true},
		{name: "a cut diff read", slug: "s-rv", revert: gitRevert, heads: []string{rv}, want: []string{a, b}, cut: "diff-tree"},
		{name: "a cut message read", slug: "s-rv", revert: gitRevert, heads: []string{rv}, want: []string{a, b}, cut: "log"},
		{name: "a revert of the revert", slug: "s-rv", revert: func(f *nonfixRulesRepo, change string) []string {
			first := gitRevert(f, change)
			return append(first, gitRevert(f, first[0])...)
		}, heads: []string{rv, "story/s-rr"}, used: []string{pair}, want: []string{"%[3]s #22 story/s-rr: docs/stories/s-rr.md had no fix: true before the merge"}, put: true},
		{name: "a fix's revert", slug: "s-rvfix", revert: gitRevert, heads: []string{"revert-20-story/s-rvfix"}, used: []string{pair}, put: true},
	} {
		nonfixTestRevertCase(t, f, from, out, c)
	}
}

// nonfixTestRevertCase builds c's commits on a branch from from and runs the gate over them.
func nonfixTestRevertCase(t *testing.T, f *nonfixRulesRepo, from, out string, c nonfixTestRevert) {
	t.Helper()
	f.git("checkout", "-q", "-B", "rv", from)
	f.write("bin/rv", "1\n2\n")
	f.remove(nonfixRulesBoardRel + "stories/" + c.slug + ".md")
	commits := []string{nonfixTestCommit(f, "Add rv (#20)")}
	commits = append(commits, c.revert(f, commits[0])...)
	prs := [][3]string{{"7", "board/plan", from}, {"19", "story/out", out}, {"20", "story/" + c.slug, commits[0]}}
	short := make([]any, len(commits))
	for i, sha := range commits {
		short[i] = sha[:7]
		if i > 0 {
			prs = append(prs, [3]string{strconv.Itoa(20 + i), c.heads[i-1], sha})
		}
	}
	format := func(lines []string) []string {
		var got []string
		for _, l := range lines {
			got = append(got, fmt.Sprintf(l, short...))
		}
		return got
	}
	puts := 0
	d := nonfixRulesDeps(f.dir, nonfixRulesCase{PluginRepo: "x/y"})
	d.Reads = nonfixRulesAcceptReads{nonfixRulesReads{projectDir: f.dir, pluginRepo: "x/y"}, &puts}
	d.Host = nonfixRulesAcceptHost(nonfixRulesAcceptPRs(prs...))
	if c.cut != "" {
		d.Repo = nonfixRulesCutRepo{cut: nonfixRulesFirst(c.cut), calls: &[]iface.GitCall{}}
	}
	got, used, err := d.nonfixGate("o/r", from, commits[len(commits)-1])
	want, wantUsed := format(c.want), format(c.used)
	if err != nil || !slices.Equal(got, want) || !slices.Equal(used, wantUsed) {
		t.Errorf("%s: got %q, used %q, %v; want %q, used %q", c.name, got, used, err, want, wantUsed)
	}
	if (puts == 1) != c.put {
		t.Errorf("%s: the answer was cached %d times; want cached %v", c.name, puts, c.put)
	}
}

// The real pair the gate must take out: #2861, which merged during v0.48.11's freeze, and its revert
// #2866, from v0.48.10's commit.
const (
	nonfixTestRealFrom     = "560f4308a7a8de5d445534682e4066a2c0101790"
	nonfixTestRealChange   = "bddc4e18468dbff1ea2b1eaa8aa9ec148c111fc0"
	nonfixTestRealRevert   = "eac543ae18d1a35013defb1bdf08c83841855e23"
	nonfixTestRealRepo     = "ashourixyz/swarm-dev"
	nonfixTestRealBoardRel = "board/"
)

// nonfixTestRealSubject is the PR number GitHub's squash leaves at a subject's end.
var nonfixTestRealSubject = regexp.MustCompile(`\(#([0-9]+)\)$`)

// TestRevertPairsReal runs the gate over v0.48.10..eac543a in this repo's own history, each commit's PR
// read from its subject, with #2861 from story/wake-floor-busy (no fix: true) and #2866 from GitHub's
// revert branch: it must print no line for either and one accepted: line for the pair. It skips where
// the checkout lacks those commits (a copy without .git, a shallow clone). It goes red when git's
// `This reverts commit <sha>, outside the board.` line does not pair, or when the board's story file,
// which #2861 took off and #2866 left off, or a change to AGENTS.md between the two stops the pair.
func TestRevertPairsReal(t *testing.T) {
	nonfixRulesUnsetGit(t)
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	dir := strings.TrimSpace(string(root))
	if err != nil || exec.Command("git", "-C", dir, "cat-file", "-e", nonfixTestRealRevert+"^{commit}").Run() != nil ||
		exec.Command("git", "-C", dir, "cat-file", "-e", nonfixTestRealFrom+"^{commit}").Run() != nil {
		t.Skip("this checkout does not hold v0.48.10..eac543a")
	}
	out, err := exec.Command("git", "-C", dir, "log", "--first-parent", "--format=%H %s", nonfixTestRealFrom+".."+nonfixTestRealRevert).Output()
	if err != nil {
		t.Fatal(err)
	}
	prs := [][3]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		sha, subject, _ := strings.Cut(line, " ")
		m := nonfixTestRealSubject.FindStringSubmatch(subject)
		if m == nil {
			continue
		}
		head := "story/other-" + m[1]
		switch sha {
		case nonfixTestRealChange:
			head = "story/wake-floor-busy"
		case nonfixTestRealRevert:
			head = "revert-2861-story/wake-floor-busy"
		}
		prs = append(prs, [3]string{m[1], head, sha})
	}
	prs = append(prs, [3]string{"2848", "board/before", nonfixTestRealFrom})
	d := Deps{Repo: git.Repo{}, ProjectDir: dir, BoardRel: nonfixTestRealBoardRel, BoardInRepo: true,
		Excludes: []string{":(exclude)" + nonfixTestRealBoardRel},
		Reads:    nonfixRulesAcceptReads{nonfixRulesReads{projectDir: dir, pluginRepo: "x/y"}, new(int)},
		Host:     nonfixRulesAcceptHost(nonfixRulesAcceptPRs(prs...))}
	lines, used, err := d.nonfixGate(nonfixTestRealRepo, nonfixTestRealFrom, nonfixTestRealRevert)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		if strings.HasPrefix(l, nonfixTestRealChange[:7]) || strings.HasPrefix(l, nonfixTestRealRevert[:7]) {
			t.Errorf("the gate judged the pair: %q", l)
		}
	}
	want := "accepted: bddc4e1 #2861 reverted by eac543a #2866"
	if !slices.Contains(used, want) {
		t.Errorf("used %q; want %q", used, want)
	}
}
