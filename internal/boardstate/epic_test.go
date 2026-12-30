package boardstate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fixture's layout and the placeholders cases.json writes its paths with.
const (
	epicCasesFile   = "testdata/epic/cases.json"
	epicProjectName = "proj"
	epicBoardName   = "docs" // board_dir's default, so the fixture's config can be empty
	epicReposRepo   = "svc"
	epicRootMark    = "<root>"
	epicProjectMark = "<project>"
	epicSetupBound  = 30 * time.Second
	epicConductStub = "e-" // the stub conduct_epic's answer: its argument after this
)

// epicCases is cases.json: each read's cases, with the wants bash gave over the fixture.
type epicCases struct {
	Stories []struct {
		Epic string   `json:"epic"`
		Want []string `json:"want"`
		Why  string   `json:"why"`
	} `json:"stories"`
	HasStories []struct {
		Epic string `json:"epic"`
		But  string `json:"but"`
		Want bool   `json:"want"`
		Why  string `json:"why"`
	} `json:"has_stories"`
	Built []epicYesNo `json:"built"`
	Stale []epicYesNo `json:"stale"`
	Tree  []struct {
		Repo string `json:"repo"`
		Slug string `json:"slug"`
		Want string `json:"want"`
	} `json:"worktree"`
	HLDPR []struct {
		HLD  string `json:"hld"`
		Kind string `json:"kind"`
		Want bool   `json:"want"`
		Why  string `json:"why"`
	} `json:"hld_pr"`
	Report []struct {
		Agent string `json:"agent"`
		Want  string `json:"want"`
	} `json:"report"`
	Repo []struct {
		Name string `json:"name"`
		Want string `json:"want"`
		Err  string `json:"err"`
		Why  string `json:"why"`
	} `json:"repo"`
}

// epicYesNo is one case of a read that answers yes or no for an epic.
type epicYesNo struct {
	Epic string `json:"epic"`
	Want bool   `json:"want"`
	Why  string `json:"why"`
}

// epicFixture is the fixture board's project, under root.
type epicFixture struct {
	root, project, board string
}

// epicExpand is s with cases.json's placeholders for the fixture's paths filled in.
func (f epicFixture) epicExpand(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, epicProjectMark, f.project), epicRootMark, f.root)
}

// epicBoard is the Board the Go reads the fixture with.
func (f epicFixture) epicBoard() *Board {
	return &Board{Graph: graph.Graph{Reader: frontmatter.Reader{Store: store.Files{}, Board: f.board, ProjectDir: f.project},
		Repo: git.Repo{}}}
}

// epicConductStubFn is the stub conduct_epic, as it was in the bash run that gave cases.json its wants.
func epicConductStubFn(agent string) string { return epicConductStub + agent }

// epicReadCases reads cases.json.
func epicReadCases(t *testing.T) epicCases {
	t.Helper()
	b, err := os.ReadFile(epicCasesFile)
	if err != nil {
		t.Fatal(err)
	}
	var c epicCases
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatalf("%s: %v", epicCasesFile, err)
	}
	return c
}

// epicItem is a board file: front matter of the pairs given, then a heading.
func epicItem(pairs ...string) string {
	var b strings.Builder
	b.WriteString("---\n")
	for i := 0; i+1 < len(pairs); i += 2 {
		b.WriteString(pairs[i] + ": " + pairs[i+1] + "\n")
	}
	b.WriteString("---\n\n# An item\n")
	return b.String()
}

// epicStory is a code story file of <epic> with <status>.
func epicStory(epic, status string) string {
	return epicItem("kind", "code", "status", status, "epic", epic)
}

// epicStep is one commit of the fixture's history: the files it writes and removes under the board,
// at a fixed author and commit time.
type epicStep struct {
	when   string
	msg    string
	write  map[string]string
	remove []string
}

// epicHistory is the fixture board's history:
//   - 01-01: every epic and story is planned;
//   - 01-02: built's, review's r3, draft's, after's, reused's and again's stories finish (each in
//     review when deleted), and reused's and again's epic files go with them;
//   - 01-03: reused's slug is taken again by a new epic file.
//
// After it, here's one story is deleted and the deletion is not committed, and again's slug is taken
// again by a new epic file that is not committed.
var epicHistory = []epicStep{
	{when: "2026-01-01T00:00:00Z", msg: "Plan the epics", write: map[string]string{
		"epics/empty.md":    epicItem("status", "active"),
		"epics/mixed.md":    epicItem("status", "active"),
		"epics/solo.md":     epicItem("status", "active"),
		"epics/built.md":    epicItem("status", "active"),
		"epics/review.md":   epicItem("status", "active"),
		"epics/draft.md":    epicItem("status", "draft"),
		"epics/after.md":    epicItem("status", "active"),
		"epics/here.md":     epicItem("status", "active"),
		"epics/reused.md":   epicItem("status", "active"),
		"epics/again.md":    epicItem("status", "active"),
		"stories/m1.md":     epicStory("mixed", "review"),
		"stories/m2.md":     epicStory("mixed", "done"),
		"stories/m3.md":     epicItem("kind", "lead", "status", "ready", "epic", "mixed", "after", "[mixed]"),
		"stories/s1.md":     epicStory("solo", "ready"),
		"stories/b1.md":     epicStory("built", "review"),
		"stories/r1.md":     epicStory("review", "review"),
		"stories/r3.md":     epicStory("review", "review"),
		"stories/d1.md":     epicStory("draft", "review"),
		"stories/a1.md":     epicStory("after", "review"),
		"stories/a2.md":     epicItem("kind", "lead", "status", "ready", "epic", "after", "after", "after"),
		"stories/h1.md":     epicStory("here", "ready"),
		"stories/u1.md":     epicStory("reused", "review"),
		"stories/g1.md":     epicStory("again", "review"),
		"stories/README.md": "# Stories\n",
	}},
	{when: "2026-01-02T00:00:00Z", msg: "Finish stories", remove: []string{
		"stories/b1.md", "stories/r3.md", "stories/d1.md", "stories/a1.md", "stories/u1.md", "epics/reused.md",
		"stories/g1.md", "epics/again.md"}},
	{when: "2026-01-03T00:00:00Z", msg: "Plan reused again", write: map[string]string{
		"epics/reused.md": epicItem("status", "active")}},
}

// epicReports are the conductor reports the fixture has, by epic, at each modification time: empty
// has none.
var epicReports = map[string]string{
	"built":  "2026-01-01T12:00:00Z",
	"review": "2026-01-01T23:59:59Z",
	"draft":  "2026-01-02T12:00:00Z",
	"reused": "2026-01-02T00:00:00Z",
}

// epicWorktrees are the board PR worktrees beside the project: a folder, a symlink to one, and a
// symlink that points nowhere.
const (
	epicPlanTree     = "_board-plan-alpha"
	epicFinishTree   = "_board-finish-beta"
	epicDanglingTree = "_board-plan-gamma"
)

// epicBuild makes the fixture under a new temp root: the project, a git repo with the board in it at
// docs/ and an empty .claude/swarm/config; its history (epicHistory), with here's story then deleted
// and again's epic file written, neither committed; the conductor reports; the worktrees beside it; and a repo svc under the root,
// which is repos_dir's default.
func epicBuild(t *testing.T) epicFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := epicFixture{root: root, project: root + "/" + epicProjectName}
	f.board = f.project + "/" + epicBoardName
	epicWrite(t, f.project+"/.claude/swarm/config", "")
	epicGit(t, f.project, "", "init", "-q", "-b", "main")
	for _, s := range epicHistory {
		for p, text := range s.write {
			epicWrite(t, f.board+"/"+p, text)
		}
		for _, p := range s.remove {
			epicGit(t, f.project, "", "rm", "-q", epicBoardName+"/"+p)
		}
		epicGit(t, f.project, "", "add", "-A", epicBoardName)
		epicGit(t, f.project, s.when, "commit", "-q", "-m", s.msg)
	}
	if err := os.Remove(f.board + "/stories/h1.md"); err != nil {
		t.Fatal(err)
	}
	epicWrite(t, f.board+"/epics/again.md", epicItem("status", "active"))
	for epic, when := range epicReports {
		p := f.project + epicReportDir + epic + epicReportTail
		epicWrite(t, p, "# Report\n")
		at, err := time.Parse(time.RFC3339, when)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	trees := root + "/" + epicProjectName + epicWorktreeTail
	epicMkdir(t, trees+"/"+epicPlanTree)
	epicMkdir(t, root+"/elsewhere")
	epicSymlink(t, root+"/elsewhere", trees+"/"+epicFinishTree)
	epicSymlink(t, root+"/nowhere", trees+"/"+epicDanglingTree)
	epicMkdir(t, root+"/"+epicReposRepo+"/.git")
	return f
}

func epicWrite(t *testing.T, p, text string) {
	t.Helper()
	epicMkdir(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func epicMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
}

func epicSymlink(t *testing.T, to, p string) {
	t.Helper()
	if err := os.Symlink(to, p); err != nil {
		t.Fatal(err)
	}
}

// epicGit runs git in dir with a fixed author and no signing or hooks, at commit time when (none: the
// clock's).
func epicGit(t *testing.T, dir, when string, args ...string) {
	t.Helper()
	var env []string
	if when != "" {
		env = []string{"GIT_AUTHOR_DATE=" + when, "GIT_COMMITTER_DATE=" + when}
	}
	res, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Env: env, Bound: epicSetupBound, Args: append([]string{"-c", "user.name=t",
		"-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)})
	if err != nil || res.Code != 0 || res.TimedOut {
		t.Fatalf("git %q: %v %+v", args, err, res)
	}
}

// epicSlugs is each path's file name less .md.
func epicSlugs(paths []string) []string {
	out := []string{}
	for _, p := range paths {
		out = append(out, strings.TrimSuffix(filepath.Base(p), epicSuffix))
	}
	return out
}

// TestEpicReads checks each read against the wants bash gave over the fixture. If EpicBuilt counted a
// story in review as merged, or read an epic whose slug was taken again, its new file committed or not,
// as built; if EpicReportStale
// read a report from the merge's own second as stale, or one a second older as fresh; if WorktreeFor
// cleaned its path; if HLDPROpen took a symlink that points nowhere; or if RepoDir took a name with a
// slash, a case goes red.
func TestEpicReads(t *testing.T) {
	f := epicBuild(t)
	c := epicReadCases(t)
	b := f.epicBoard()
	for _, tc := range c.Stories {
		got, err := b.EpicStories(tc.Epic)
		if err != nil || !slices.Equal(epicSlugs(got), tc.Want) {
			t.Errorf("EpicStories %q (%s): got %q, %v; want %q", tc.Epic, tc.Why, epicSlugs(got), err, tc.Want)
		}
	}
	for _, tc := range c.HasStories {
		if got, err := b.EpicHasStories(tc.Epic, tc.But); err != nil || got != tc.Want {
			t.Errorf("EpicHasStories %q %q (%s): got %v, %v; want %v", tc.Epic, tc.But, tc.Why, got, err, tc.Want)
		}
	}
	for _, tc := range c.Built {
		if got, err := b.EpicBuilt(tc.Epic); err != nil || got != tc.Want {
			t.Errorf("EpicBuilt %q (%s): got %v, %v; want %v", tc.Epic, tc.Why, got, err, tc.Want)
		}
	}
	for _, tc := range c.Stale {
		if got := b.EpicReportStale(tc.Epic); got != tc.Want {
			t.Errorf("EpicReportStale %q (%s): got %v; want %v", tc.Epic, tc.Why, got, tc.Want)
		}
	}
	for _, tc := range c.Tree {
		if got, want := WorktreeFor(f.epicExpand(tc.Repo), tc.Slug), f.epicExpand(tc.Want); got != want {
			t.Errorf("WorktreeFor %q %q: got %q; want %q", tc.Repo, tc.Slug, got, want)
		}
	}
	for _, tc := range c.HLDPR {
		if got := HLDPROpen(store.Files{}, f.project, tc.HLD, tc.Kind); got != tc.Want {
			t.Errorf("HLDPROpen %q %q (%s): got %v; want %v", tc.HLD, tc.Kind, tc.Why, got, tc.Want)
		}
	}
	for _, tc := range c.Report {
		if got, want := ConductorReport(f.project, epicConductStubFn, tc.Agent), f.epicExpand(tc.Want); got != want {
			t.Errorf("ConductorReport %q: got %q; want %q", tc.Agent, got, want)
		}
	}
	for _, tc := range c.Repo {
		got, err := base.RepoDir(store.Files{}, f.project, f.root, tc.Name)
		why := ""
		if err != nil {
			why = err.Error()
		}
		if got != f.epicExpand(tc.Want) || why != f.epicExpand(tc.Err) {
			t.Errorf("RepoDir %q (%s): got %q, error %q; want %q, %q", tc.Name, tc.Why, got, why, f.epicExpand(tc.Want), f.epicExpand(tc.Err))
		}
	}
}

// TestEpicBuiltReadsFinishedOnce: a Board reads stories_finished once, as bash keeps FINISHED_NOW for
// a run, so an epic asked after the history changed still reads the first answer. If EpicBuilt read
// the history again for each epic, the second ask goes red.
func TestEpicBuiltReadsFinishedOnce(t *testing.T) {
	f := epicBuild(t)
	b := f.epicBoard()
	if got, err := b.EpicBuilt("built"); err != nil || !got {
		t.Fatalf("EpicBuilt built: got %v, %v; want true", got, err)
	}
	fresh := f.epicBoard()
	epicWrite(t, f.board+"/epics/later.md", epicItem("status", "active"))
	epicWrite(t, f.board+"/stories/l1.md", epicStory("later", "review"))
	epicGit(t, f.project, "2026-01-04T00:00:00Z", "add", "-A", epicBoardName)
	epicGit(t, f.project, "2026-01-04T00:00:00Z", "commit", "-q", "-m", "Plan later")
	epicGit(t, f.project, "", "rm", "-q", epicBoardName+"/stories/l1.md")
	epicGit(t, f.project, "2026-01-05T00:00:00Z", "commit", "-q", "-m", "Finish later")
	if got, err := fresh.EpicBuilt("later"); err != nil || !got {
		t.Errorf("a new Board: EpicBuilt later: got %v, %v; want true", got, err)
	}
	if got, err := b.EpicBuilt("later"); err != nil || got {
		t.Errorf("the first Board: EpicBuilt later: got %v, %v; want false, from the history it read first", got, err)
	}
}
