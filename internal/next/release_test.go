package next

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/plugin"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// The files under testdata/release/. cases.json holds the cases, each the steps that build its
// fixture; record.sh ran next_step's release arm in bash on each fixture, and wrote expected.tsv:
// <case name> TAB <origin/main's SHA> TAB <the arm's lines, joined by LF> TAB <RELEASE_HELD>, the last two
// Go-quoted without their quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/next/testdata/release/record.sh
const (
	releaseTestDir      = "testdata/release"
	releaseTestCases    = "cases.json"
	releaseTestExpected = "expected.tsv"
	// releaseTestBoardRel is an in-repo fixture's board, from the repo root.
	releaseTestBoardRel = "docs/"
	// releaseTestEpoch is each fixture's first commit time; each commit is a second after the last. The
	// clock reads it too.
	releaseTestEpoch = 1768471200
	// releaseTestVersion is plugin.json's version at the first commit, which carries its tag, unless a
	// case names one.
	releaseTestVersion = "1.2.0"
	// releaseTestNWO is the owner/name .swarm/origin-repo names for the fixture's origin.
	releaseTestNWO = "owner/repo"
	// releaseTestMemoEpoch dates every memo: one dated ahead of the clock is read, so both the
	// recording run's real clock and this test's read it.
	releaseTestMemoEpoch = "9999999999"
	// releaseTestRoot stands for the fixture's folder in a line, so the recording run's paths and this
	// test's compare.
	releaseTestRoot = "@ROOT@"
	releaseTestBase = "main"
)

// releaseTestCase is one case. Version is plugin.json's version at the first commit (releaseTestVersion
// when unset), and the first commit carries the tag v<Version>. Steps run in order after it
// (releaseTestRepo.step). Outside puts the board beside the repo, not in it, and AtRoot at the repo's
// root. Memo, when it is not nil, is the patch gate's answer kept in .swarm/release-memo for the tag Tag
// (v<Version> when unset) to origin/main: [] for every change a fix. With no memo the gate has no answer
// to read.
type releaseTestCase struct {
	Name    string     `json:"name"`
	Version string     `json:"version,omitempty"`
	Tag     string     `json:"tag,omitempty"`
	Steps   [][]string `json:"steps"`
	Outside bool       `json:"outside,omitempty"`
	AtRoot  bool       `json:"at_root,omitempty"`
	Memo    []string   `json:"memo"`
}

func (c releaseTestCase) version() string {
	if c.Version != "" {
		return c.Version
	}
	return releaseTestVersion
}

func (c releaseTestCase) tag() string {
	if c.Tag != "" {
		return c.Tag
	}
	return releaseTagPrefix + c.version()
}

// releaseTestRootPaths is a root board's board_paths, as TestMergeReadsExcludes (cmd/swarm) holds them.
var releaseTestRootPaths = []string{"stories/", "epics/", "hld/", "Board.base", ".obsidian/", "retros/*.md"}

// releaseTestWant is one expected.tsv row.
type releaseTestWant struct {
	head  string
	lines []string
	held  string
}

// releaseTestRepo is one case's fixture: the repo at dir, its bare origin beside it, and its board.
type releaseTestRepo struct {
	t          *testing.T
	root, dir  string
	board, rel string
	env        []string
	tick       int
}

// git runs git in the fixture with its environment and the current tick's date, failing the test
// when git fails.
func (f *releaseTestRepo) git(args ...string) string {
	f.t.Helper()
	date := fmt.Sprintf("%d +0000", releaseTestEpoch+f.tick)
	cmd := exec.Command("git", append([]string{"-C", f.dir}, args...)...)
	cmd.Env = append(slices.Clone(f.env), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *releaseTestRepo) write(path, text string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *releaseTestRepo) commit() {
	f.t.Helper()
	f.tick++
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", fmt.Sprintf("change %d", f.tick))
}

// step runs one step:
//
//	epic <slug> <line>...   write the board's epic with those front-matter lines
//	story <slug> <line>...  write the board's story the same way
//	write <path> <text>     write a file in the repo, its text and a LF
//	rm <path>...            git rm the files
//	commit                  commit the whole tree
//	tag <name>              move the tag <name> to HEAD
//	untag <name>            delete the tag <name>
//	sidetag <name>          move the tag <name> to a new commit that no branch has
//	push                    push HEAD to origin's main and every tag to origin, fetch, and point
//	                        origin/HEAD at it
//	unorigin                drop the origin remote from the config, keeping its refs, so git names no
//	                        origin
func (f *releaseTestRepo) step(s []string) {
	f.t.Helper()
	switch s[0] {
	case "epic", "story":
		front := append(append([]string{"---"}, s[2:]...), "---", "", "# "+s[1], "")
		f.write(filepath.Join(f.board, s[0]+"s", s[1]+".md"), strings.Join(front, "\n"))
	case "write":
		f.write(filepath.Join(f.dir, s[1]), s[2]+"\n")
	case "rm":
		f.git(append([]string{"rm", "-q"}, s[1:]...)...)
	case "commit":
		f.commit()
	case "tag":
		f.git("tag", "-f", s[1])
	case "untag":
		f.git("tag", "-d", s[1])
	case "sidetag":
		f.git("tag", "-f", s[1], f.git("commit-tree", "HEAD^{tree}", "-m", "side"))
	case "push":
		f.git("push", "-q", "--tags", "origin", "HEAD:"+releaseTestBase)
		f.git("fetch", "-q", "origin")
		f.git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+releaseTestBase)
	case "unorigin":
		f.git("config", "--remove-section", "remote.origin")
	default:
		f.t.Fatalf("unknown step %q", s)
	}
}

// releaseTestBuild makes c's fixture under root: the repo at root/proj, its origin at root/origin.git,
// its board at root/proj/docs (or root/board, outside the repo, or root/proj itself), a first commit with
// the board's READMEs and plugin.json that carries the tag, then c's steps, then .swarm/ with the
// origin's name cached (while git names an origin) and c's memo.
func releaseTestBuild(t *testing.T, root string, c releaseTestCase) *releaseTestRepo {
	t.Helper()
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[commit]\n\tgpgsign = false\n[tag]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &releaseTestRepo{t: t, root: root, dir: filepath.Join(root, "proj"), env: releaseTestEnv(cfg)}
	f.board, f.rel = filepath.Join(f.dir, releaseTestBoardRel), releaseTestBoardRel
	if c.Outside {
		f.board = filepath.Join(root, "board")
		f.rel = f.board + "/"
	}
	if c.AtRoot {
		f.board, f.rel = f.dir, ""
	}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f.git("init", "-q")
	f.git("init", "-q", "--bare", filepath.Join(root, "origin.git"))
	f.git("remote", "add", "origin", filepath.Join(root, "origin.git"))
	f.write(filepath.Join(f.board, "stories", "README.md"), "# Stories\n")
	f.write(filepath.Join(f.board, "epics", "README.md"), "# Epics\n")
	f.write(filepath.Join(f.dir, ".claude-plugin", "plugin.json"), `{"name": "p", "version": "`+c.version()+`"}`+"\n")
	f.write(filepath.Join(f.dir, "bin", "a"), "a\n")
	f.commit()
	f.git("tag", releaseTagPrefix+c.version())
	for _, s := range c.Steps {
		f.step(s)
	}
	swarm := filepath.Join(f.dir, ".swarm")
	if err := os.MkdirAll(swarm, 0o755); err != nil {
		t.Fatal(err)
	}
	if url, err := f.gitOK("remote", "get-url", "origin"); err == nil {
		f.write(filepath.Join(swarm, "origin-repo"), url+" "+releaseTestNWO+"\n")
	}
	if c.Memo != nil {
		key := "rule" + release.NonFixRule + " " + releaseTestNWO + " " + f.git("rev-parse", releaseTagRef+c.tag()+"^{commit}") +
			" " + f.git("rev-parse", releaseOrigin+releaseTestBase+"^{commit}") + " " + f.rel
		f.write(filepath.Join(swarm, "release-memo"), releaseTestMemoEpoch+"\n"+key+"\n"+strings.Join(c.Memo, "\n")+"\n")
	}
	return f
}

// gitOK is git's output, or an error when git fails.
func (f *releaseTestRepo) gitOK(args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", f.dir}, args...)...)
	cmd.Env = f.env
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// releaseTestEnv is the process's environment with every GIT_ variable left out, so a hook's GIT_DIR
// cannot point the fixture's git elsewhere, and git reads no config but cfg.
func releaseTestEnv(cfg string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_CONFIG_GLOBAL="+cfg, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
}

// releaseTestUnsetGit unsets every GIT_ variable for the rest of t, so the git adapter the arm runs
// through, which passes the process's environment on, reads the fixture.
func releaseTestUnsetGit(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// releaseTestHost is a gh that every call fails, and that keeps each call: the fixtures' caches answer
// every read the arm makes, so no case may reach gh.
type releaseTestHost struct{ calls *[][]string }

func (h releaseTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, args)
	return iface.GhResult{Exit: 1}
}

// releaseTestReads is release.Reads over a fixture's board with no state files and no report, as
// cmd/swarm's releaseReads reads it there. The gate's own reads are not reached, since a memo or a
// failed origin read answers first, so they panic; its cache says the one change of a patch is a fix. filesFail makes Files fail for that kind.
type releaseTestReads struct {
	fm        frontmatter.Reader
	filesFail string
}

func (r releaseTestReads) FMText(text, key string) string {
	out, _, _ := r.fm.GetFMText([]byte(text), key)
	return strings.TrimRight(string(out), "\n")
}

func (r releaseTestReads) FM(file, key string) (string, error) {
	out, _, err := r.fm.GetFMOrGone(file, key)
	if errors.Is(err, frontmatter.ErrGone) {
		return "", nil
	}
	return strings.TrimRight(string(out), "\n"), err
}

func (r releaseTestReads) Files(kind string) ([]string, error) {
	if kind == r.filesFail {
		return nil, errors.New("the board cannot be listed")
	}
	return graph.BoardFiles(r.fm.Store, r.fm.Board, kind)
}

func (releaseTestReads) FirstSlug(value string) (string, error) {
	line, _, _ := strings.Cut(graph.SlugList(value), "\n")
	if w := strings.Fields(line); len(w) > 0 {
		return w[0], nil
	}
	return "-", nil
}

func (releaseTestReads) PluginVersion(b []byte) (string, bool) { return plugin.Version(b) }
func (releaseTestReads) PluginRepo() (string, bool)            { panic("the arm reads no plugin repo") }
func (releaseTestReads) Touches(string) ([]release.TouchesFile, error) {
	panic("the arm reads no touches")
}
func (releaseTestReads) NonFixGet(k release.NonFixKey) (string, bool) {
	if k.Rule != patchKindsRule {
		panic("the arm reads no gate cache")
	}
	return patchKindsOtherLine, true
}
func (releaseTestReads) NonFixPut(release.NonFixKey, string) { panic("the arm writes no gate cache") }

// deps is the release.Deps the arm runs with on the fixture, as bash's release_reader hands them to
// the binary: the real git and store, the gh above, and the board's excludes (board_excludes: its
// folder in the repo, releaseTestRootPaths for a board at the root, none outside it).
func (f *releaseTestRepo) deps(calls *[][]string) release.Deps {
	var excludes []string
	switch {
	case f.rel == "":
		for _, p := range releaseTestRootPaths {
			excludes = append(excludes, ":(exclude)"+p)
		}
	case !strings.HasPrefix(f.rel, "/"):
		excludes = []string{":(exclude)" + f.rel}
	}
	return release.Deps{
		Repo: git.Repo{}, Host: releaseTestHost{calls: calls}, Store: store.Files{},
		Clock:      func() time.Time { return time.Unix(releaseTestEpoch, 0) },
		Reads:      releaseTestReads{fm: frontmatter.Reader{Store: store.Files{}, Board: f.board, ProjectDir: f.dir}},
		ProjectDir: f.dir, Board: f.board, BoardRel: f.rel, BoardInRepo: !strings.HasPrefix(f.rel, "/"),
		Excludes: excludes, ReportSeconds: "30",
	}
}

// releaseTestRead reads cases.json and, when wanted, expected.tsv, failing the test
// when either is empty or a case has no row or a row no case.
func releaseTestRead(t *testing.T, wanted bool) ([]releaseTestCase, map[string]releaseTestWant) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(releaseTestDir, releaseTestCases))
	if err != nil {
		t.Fatal(err)
	}
	var cases []releaseTestCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatalf("%s: %v", releaseTestCases, err)
	}
	if len(cases) == 0 {
		t.Fatalf("%s has no cases", releaseTestCases)
	}
	if !wanted {
		return cases, nil
	}
	b, err = os.ReadFile(filepath.Join(releaseTestDir, releaseTestExpected))
	if err != nil {
		t.Fatal(err)
	}
	wants := map[string]releaseTestWant{}
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("%s: %q has %d fields, want 4", releaseTestExpected, l, len(f))
		}
		var lines []string
		if s := releaseTestUnquote(t, f[2]); s != "" {
			lines = strings.Split(s, "\n")
		}
		wants[f[0]] = releaseTestWant{head: f[1], lines: lines, held: releaseTestUnquote(t, f[3])}
	}
	names := map[string]bool{}
	for _, c := range cases {
		names[c.Name] = true
		if _, ok := wants[c.Name]; !ok {
			t.Errorf("%s has no row for the case %q", releaseTestExpected, c.Name)
		}
	}
	for name := range wants {
		if !names[name] {
			t.Errorf("%s has a row for %q, which is no case", releaseTestExpected, name)
		}
	}
	return cases, wants
}

func releaseTestUnquote(t *testing.T, s string) string {
	t.Helper()
	v, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		t.Fatalf("%s: %q: %v", releaseTestExpected, s, err)
	}
	return v
}

// TestRelease runs next_step's release arm over every case and checks its lines and its release-held:
// line are what bash's arm gave on the same fixture, or, for the cases from "a commit of the board's
// alone" on, what the bash test of the steps wanted. It goes red when the arm stops answering as the
// bash did: a patch-version retro file (v1.2.5.md above the tag v1.2.0) selecting a release, a higher
// done retro chosen over the lowest, the retro step's --since keeping a patch tag where its minor's tag
// is here, a board outside the repo read as a patch, a board's own commit counted as a change (its
// folder's, or a root board's paths, retros/*.md among them), a script under a root board's retros/ not
// counted, a release named with no plugin.json, no tag or a tag off origin/main, a held stage's patch or
// release-held: line lost, or a stage's release cut with no done retro. No case may call gh: each read
// the gate makes is answered by the fixture's caches, or fails first. Each fixture's tags are on its origin too, which
// the arm reads; "no origin remote" is the Go's own want, where bash read the local tag and then
// failed the fixes read: with no origin to read the tag from, the arm names no step and its
// release-held: line names the read.
//
// Each case builds its own fixture and checks its origin/main is the recorded head first, so a fixture
// that drifted from the wants goes red before any want is compared.
func TestRelease(t *testing.T) {
	releaseTestUnsetGit(t)
	cases, wants := releaseTestRead(t, true)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			want := wants[c.Name]
			f := releaseTestBuild(t, t.TempDir(), c)
			if head := f.git("rev-parse", releaseOrigin+releaseTestBase); head != want.head {
				t.Fatalf("the fixture's origin/main is %s, recorded as %s: it no longer builds what the want was recorded on", head, want.head)
			}
			var calls [][]string
			got := Release(f.deps(&calls), 1)
			for i, l := range got.Lines {
				got.Lines[i] = strings.ReplaceAll(l, f.root, releaseTestRoot)
			}
			got.Held = strings.ReplaceAll(got.Held, f.root, releaseTestRoot)
			if !slices.Equal(got.Lines, want.lines) || got.Held != want.held {
				t.Errorf("got lines %q, held %q;\nwant lines %q, held %q", got.Lines, got.Held, want.lines, want.held)
			}
			if len(calls) > 0 {
				t.Errorf("the arm called gh: %q", calls)
			}
		})
	}
	t.Run("a board read that fails", func(t *testing.T) { releaseTestUnread(t, cases) })
	t.Run("a retro step whose tag this clone lacks", func(t *testing.T) { releaseTestLocalTag(t, cases) })
}

// releaseTestLocalTag checks what no bash want shows: swarm.sh retro reads this clone's tags, so a
// retro step whose --since tag this clone has at origin's commit says nothing more, and one whose tag
// this clone lacks, or has on another commit, adds the fetch that brings origin's tag here. It goes red
// if the step sends the lead to a retro that cannot find the tag, or reads another window, unwarned.
func releaseTestLocalTag(t *testing.T, cases []releaseTestCase) {
	i := slices.IndexFunc(cases, func(c releaseTestCase) bool { return c.Name == "a minor with no retro" })
	if i < 0 {
		t.Fatal("no case a minor with no retro")
	}
	const fetch = "; swarm.sh retro reads this clone's tags, and its v1.2.0 is missing or not origin's: run git fetch --force origin tag v1.2.0 first"
	for _, tc := range []struct {
		name string
		edit []string // the git call that moves this clone's tag, none for as pushed
		warn bool
	}{
		{name: "as pushed"},
		{name: "deleted here", edit: []string{"tag", "-d", "v1.2.0"}, warn: true},
		{name: "on another commit here", edit: []string{"tag", "-f", "v1.2.0", "HEAD"}, warn: true},
	} {
		f := releaseTestBuild(t, t.TempDir(), cases[i])
		if tc.edit != nil {
			f.git(tc.edit...)
		}
		var calls [][]string
		got := Release(f.deps(&calls), 1)
		if len(got.Lines) != 2 || got.Lines[0] != "retro v1.3.0" || strings.HasSuffix(got.Lines[1], fetch) != tc.warn {
			t.Errorf("%s: got lines %q; want the retro v1.3.0 step, its why ending %q: %v", tc.name, got.Lines, fetch, tc.warn)
		}
	}
}

// releaseTestUnread checks what no bash want shows: a board read that fails in ReleaseStage names no
// step, and keeps held's release-held: line naming the error, as the binary's _reader release-stage
// printed them for bash. It goes red if the failure is read as no stage, which would name a bare
// release that a stage may hold.
func releaseTestUnread(t *testing.T, cases []releaseTestCase) {
	i := slices.IndexFunc(cases, func(c releaseTestCase) bool { return c.Name == "a held stage's patch" })
	if i < 0 {
		t.Fatal("no case a held stage's patch")
	}
	f := releaseTestBuild(t, t.TempDir(), cases[i])
	var calls [][]string
	d := f.deps(&calls)
	d.Reads = releaseTestReads{fm: frontmatter.Reader{Store: store.Files{}, Board: f.board, ProjectDir: f.dir}, filesFail: "epics"}
	got := Release(d, 1)
	if got.Lines != nil || !strings.HasPrefix(got.Held, releaseStageUnread) || !strings.Contains(got.Held, "the board cannot be listed") {
		t.Errorf("got lines %q, held %q; want no lines, and held starting %q and naming the error", got.Lines, got.Held, releaseStageUnread)
	}
}
