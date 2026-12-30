package graph

import (
	"io/fs"
	"os"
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
)

// The folders and file under testdata/graph/. The recorder says how the two projects are built from them,
// and writes expected.tsv: <project> TAB <function> TAB <argument> TAB <output>, the last two Go-quoted.
const (
	graphDataDir     = "testdata/graph"
	graphBoardDir    = "board"
	graphStateDir    = "state"
	graphCommitted   = "committed"
	graphUncommitted = "uncommitted"
	graphExpected    = "expected.tsv"
	graphGitProject  = "git"
	graphNoHistory   = "nohist"
	graphSetupBound  = 30 * time.Second
	graphTrue        = "true"
	graphFalse       = "false"
)

// The functions a row names.
const (
	graphFnOpenItem        = "open_item"
	graphFnOpenParents     = "open_parents"
	graphFnBlockedWhy      = "blocked_why"
	graphFnLeadBlocked     = "lead_blocked"
	graphFnOpenDeps        = "open_deps"
	graphFnEpicAfterOnly   = "epic_after_only"
	graphFnHasChildEpics   = "has_child_epics"
	graphFnEpicPlanned     = "epic_planned"
	graphFnEpicDeletedHere = "epic_deleted_here"
)

// graphStoryFns and graphEpicFns are the functions the recorder calls on each story and each epic.
var (
	graphStoryFns = []string{graphFnOpenItem, graphFnOpenParents, graphFnBlockedWhy, graphFnLeadBlocked}
	graphEpicFns  = []string{graphFnOpenItem, graphFnEpicAfterOnly, graphFnHasChildEpics, graphFnEpicPlanned, graphFnEpicDeletedHere}
)

// graphRow is one recorded answer.
type graphRow struct{ project, fn, arg, want string }

// graphProject builds one of the recorder's two projects in a temp folder, and gives its Graph.
func graphProject(t *testing.T, kind string) Graph {
	t.Helper()
	root := t.TempDir()
	board := filepath.Join(root, graphBoardDir)
	copyTree(t, filepath.Join(graphDataDir, graphBoardDir), board)
	copyTree(t, filepath.Join(graphDataDir, graphStateDir), filepath.Join(root, ".swarm", "board-state"))
	g := Graph{Reader: frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root}, Repo: git.Repo{}}
	if kind == graphNoHistory {
		return g
	}
	committed := graphNames(t, graphCommitted)
	uncommitted := graphNames(t, graphUncommitted)
	copyTree(t, filepath.Join(graphDataDir, graphCommitted), board)
	copyTree(t, filepath.Join(graphDataDir, graphUncommitted), board)
	graphGit(t, root, "init", "-q", "-b", "main")
	graphGit(t, root, "add", graphBoardDir)
	graphGit(t, root, "commit", "-q", "-m", "Add the board")
	for _, n := range committed {
		graphGit(t, root, "rm", "-q", graphBoardDir+"/"+n)
	}
	graphGit(t, root, "commit", "-q", "-m", "Drop finished stories")
	for _, n := range uncommitted {
		if err := os.Remove(filepath.Join(board, n)); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

// graphNames is the files under testdata/graph/<dir>, relative to it.
func graphNames(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	base := filepath.Join(graphDataDir, dir)
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(base, p)
		names = append(names, filepath.ToSlash(rel))
		return err
	})
	if err != nil || len(names) == 0 {
		t.Fatalf("%s: %v, %d files", base, err, len(names))
	}
	return names
}

// graphGit runs git in dir with a fixed author and no signing or hooks, as the recorder's g does.
func graphGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	res, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: graphSetupBound, Args: append([]string{"-c", "user.name=t",
		"-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)})
	if err != nil || res.Code != 0 || res.TimedOut {
		t.Fatalf("git %q: %v %+v", args, err, res)
	}
}

// graphAnswer is the Go's answer for one row, as the recorder prints it.
func graphAnswer(t *testing.T, g Graph, c graphRow) string {
	t.Helper()
	item := g.Reader.Board + "/" + c.arg
	var yes bool
	var err error
	switch c.fn {
	case graphFnOpenItem:
		yes, err = g.OpenItem(item)
	case graphFnOpenParents:
		return graphNoErr(t, c)(g.OpenParents(item))
	case graphFnBlockedWhy:
		return graphNoErr(t, c)(g.BlockedWhy(item))
	case graphFnOpenDeps:
		return graphNoErr(t, c)(g.OpenDeps(c.arg))
	case graphFnLeadBlocked:
		yes, err = g.LeadBlocked(item)
	case graphFnEpicAfterOnly:
		yes, err = g.EpicAfterOnly(item)
	case graphFnHasChildEpics:
		yes, err = g.HasChildEpics(c.arg)
	case graphFnEpicPlanned:
		yes, err = g.EpicPlanned(c.arg)
	case graphFnEpicDeletedHere:
		yes, err = g.EpicDeletedHere(c.arg)
	default:
		t.Fatalf("unknown function %q", c.fn)
	}
	if err != nil {
		t.Fatalf("%s %s %s: %v", c.project, c.fn, c.arg, err)
	}
	if yes {
		return graphTrue
	}
	return graphFalse
}

// graphNoErr fails the test on a reader's error, and gives its answer.
func graphNoErr(t *testing.T, c graphRow) func(string, error) string {
	return func(out string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatalf("%s %s %s: %v", c.project, c.fn, c.arg, err)
		}
		return out
	}
}

func graphReadRows(t *testing.T) []graphRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(graphDataDir, graphExpected))
	if err != nil {
		t.Fatal(err)
	}
	var rows []graphRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("%s: a row with %d fields: %q", graphExpected, len(f), l)
		}
		arg, err := strconv.Unquote(`"` + f[2] + `"`)
		if err != nil {
			t.Fatalf("%s: %q: %v", graphExpected, f[2], err)
		}
		want, err := strconv.Unquote(`"` + f[3] + `"`)
		if err != nil {
			t.Fatalf("%s: %q: %v", graphExpected, f[3], err)
		}
		rows = append(rows, graphRow{project: f[0], fn: f[1], arg: arg, want: want})
	}
	return rows
}

// graphProjects builds both projects once for a test.
func graphProjects(t *testing.T) map[string]Graph {
	t.Helper()
	return map[string]Graph{graphGitProject: graphProject(t, graphGitProject), graphNoHistory: graphProject(t, graphNoHistory)}
}

// TestGraphRecorded: the Go gives what bin/lib/board.sh printed for every row of expected.tsv, in both
// projects. If someone changes a rule of the graph (a done story read as open, a split epic's child
// not walked, a deleted story missed, a hand step read as closed), the rows that show it go red.
func TestGraphRecorded(t *testing.T) {
	projects := graphProjects(t)
	for _, c := range graphReadRows(t) {
		g, ok := projects[c.project]
		if !ok {
			t.Fatalf("unknown project %q", c.project)
		}
		if got := graphAnswer(t, g, c); got != c.want {
			t.Errorf("%s: %s %q = %q; bash printed %q", c.project, c.fn, c.arg, got, c.want)
		}
	}
}

// TestGraphEveryItemRecorded: each story and epic under testdata/graph/board has a row of each of its
// functions in each project, so a fixture added without recording it fails here, not by passing
// unread.
func TestGraphEveryItemRecorded(t *testing.T) {
	have := map[string]bool{}
	for _, c := range graphReadRows(t) {
		have[c.project+" "+c.fn+" "+c.arg] = true
	}
	for _, project := range []string{graphGitProject, graphNoHistory} {
		for _, n := range graphNames(t, graphBoardDir) {
			fns, slug := graphStoryFns, ""
			if strings.HasPrefix(n, graphEpics+"/") {
				fns, slug = graphEpicFns, strings.TrimSuffix(strings.TrimPrefix(n, graphEpics+"/"), itemSuffix)
			}
			for _, fn := range fns {
				// An epic's open_item and epic_after_only take its file; its other functions, its slug.
				arg := n
				if slug != "" && fn != graphFnOpenItem && fn != graphFnEpicAfterOnly {
					arg = slug
				}
				if !have[project+" "+fn+" "+arg] {
					t.Errorf("%s: %s has no %s row: change both by hand", project, arg, fn)
				}
			}
		}
	}
}

// TestGraphNamedCases: the cases the story names, each with the value bash printed (bash 3.2, macOS,
// 2026-12-10), so a bad re-record of expected.tsv cannot change them.
func TestGraphNamedCases(t *testing.T) {
	cases := []struct {
		name string
		graphRow
	}{
		{"a done story is closed", graphRow{graphGitProject, graphFnOpenItem, "stories/done-story.md", graphFalse}},
		{"a state file's done wins over the file's ready", graphRow{graphGitProject, graphFnOpenItem, "stories/state-done.md", graphFalse}},
		{"CR line endings all through: done\\r is not done", graphRow{graphGitProject, graphFnOpenItem, "stories/crlf-done.md", graphTrue}},
		{"a CR ending depends_on", graphRow{graphGitProject, graphFnBlockedWhy, "stories/blocked-cr.md", "by open-story"}},
		{"a # comment in depends_on", graphRow{graphGitProject, graphFnBlockedWhy, "stories/blocked-comment.md", "by open-story"}},
		{"a hand step", graphRow{graphGitProject, graphFnBlockedWhy, "stories/blocked-hand.md", "by operator:x, which no agent builds"}},
		{"a hand step is the lead's", graphRow{graphGitProject, graphFnLeadBlocked, "stories/blocked-hand.md", graphTrue}},
		{"an open epic is an agent's", graphRow{graphGitProject, graphFnLeadBlocked, "stories/blocked-on-epic.md", graphFalse}},
		{"a story blocked by hand is the lead's", graphRow{graphGitProject, graphFnLeadBlocked, "stories/blocked-on-byhand.md", graphTrue}},
		{"no depends_on", graphRow{graphGitProject, graphFnBlockedWhy, "stories/byhand.md", "by hand: no depends_on"}},
		{"its depends_on finished", graphRow{graphGitProject, graphFnBlockedWhy, "stories/blocked-done-deps.md", "its depends_on is finished: swarm.sh unblock readies it"}},
		{"its epic waits, less its parent", graphRow{graphGitProject, graphFnBlockedWhy, "stories/epic-waits.md", "its depends_on is finished, but its epic deps-epic waits on wip-epic"}},
		{"a stacked_on parent", graphRow{graphGitProject, graphFnOpenParents, "stories/blocked-stacked.md", "open-story"}},
		{"open parents are open stories only", graphRow{graphGitProject, graphFnOpenParents, "stories/parents.md", "open-story child-story"}},
		{"a parent loop", graphRow{graphGitProject, graphFnOpenItem, "epics/loop-a.md", graphFalse}},
		{"an epic its own parent", graphRow{graphGitProject, graphFnOpenItem, "epics/self-loop.md", graphFalse}},
		{"a split epic with an open child", graphRow{graphGitProject, graphFnOpenItem, "epics/split-open.md", graphTrue}},
		{"a split epic with a done child", graphRow{graphGitProject, graphFnOpenItem, "epics/split-closed.md", graphFalse}},
		{"code stories deleted in a commit", graphRow{graphGitProject, graphFnOpenItem, "epics/after-committed.md", graphFalse}},
		{"code stories deleted, not committed", graphRow{graphGitProject, graphFnOpenItem, "epics/after-uncommitted.md", graphFalse}},
		{"the uncommitted deletion is seen", graphRow{graphGitProject, graphFnEpicDeletedHere, "after-uncommitted", graphTrue}},
		{"a deleted after: story is not", graphRow{graphGitProject, graphFnEpicDeletedHere, "after-never", graphFalse}},
		{"a re-scoped code story never finished", graphRow{graphGitProject, graphFnOpenItem, "epics/after-rescope.md", graphTrue}},
		{"only after: stories, ever", graphRow{graphGitProject, graphFnOpenItem, "epics/after-never.md", graphTrue}},
		{"no history reads as planned", graphRow{graphNoHistory, graphFnOpenItem, "epics/after-never.md", graphFalse}},
		{"a draft epic is never after-only", graphRow{graphNoHistory, graphFnEpicAfterOnly, "epics/draft-after.md", graphFalse}},
	}
	projects := graphProjects(t)
	rows := graphReadRows(t)
	for _, c := range cases {
		if got := graphAnswer(t, projects[c.project], c.graphRow); got != c.want {
			t.Errorf("%s: %s %s %q = %q; want %q", c.name, c.project, c.fn, c.arg, got, c.want)
		}
		if !slices.Contains(rows, c.graphRow) {
			t.Errorf("%s: expected.tsv has no row %+v", c.name, c.graphRow)
		}
	}
}

// TestGraphReadError: an item that cannot be read is open, as bash reads its status as none, and the
// read's error comes back beside the answer. If someone drops the error, this goes red.
func TestGraphReadError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with mode 000")
	}
	g := graphProject(t, graphNoHistory)
	item := g.Reader.Board + "/stories/done-story.md"
	if err := os.Chmod(item, 0); err != nil {
		t.Fatal(err)
	}
	if open, err := g.OpenItem(item); !open || err == nil {
		t.Errorf("OpenItem on an unreadable item = %v, %v; want true and an error", open, err)
	}
}

// TestGraphOpenEpicOverADoneStory: a story that waits on an open epic waits on work an agent may do, though
// a lead story of the epic's slug is done. If lead_blocked read that story in the epic's place, the line
// would say no agent builds it, and this goes red.
func TestGraphOpenEpicOverADoneStory(t *testing.T) {
	board := t.TempDir()
	for name, front := range map[string]string{
		"epics/x": "status: active", "stories/x": "status: done\nkind: lead", "stories/child": "status: blocked\nkind: code\ndepends_on: [x]",
	} {
		file := filepath.Join(board, name+itemSuffix)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("---\n"+front+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g := Graph{Reader: frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: board}, Repo: git.Repo{}}
	if why, err := g.BlockedWhy(filepath.Join(board, "stories", "child"+itemSuffix)); err != nil || why != "by x" {
		t.Errorf("BlockedWhy = %q, %v; want by x", why, err)
	}
}
