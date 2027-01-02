package next

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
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

// The folders and files under testdata/ready/. record.sh says how the two projects are built from
// them, and wrote expected.tsv: <project> TAB <function> TAB <argument> TAB <output>, the last two
// Go-quoted.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/next/testdata/ready/record.sh
const (
	readyTestDir       = "testdata/ready"
	readyTestBoard     = "board"
	readyTestSwarm     = "swarm"
	readyTestBuilt     = "built"
	readyTestWorktrees = "worktrees"
	readyTestExpected  = "expected.tsv"
	readyTestOut       = "out" // BOARD_IN_REPO=0
	readyTestIn        = "in"  // BOARD_IN_REPO=1
	readyTestBound     = 30 * time.Second
	readyTestTrue      = "true"
	readyTestFalse     = "false"
	readyTestOnly      = "only="
	readyTestLater     = "later-"
	readyTestNoArg     = "-"
	// readyTestAgentKinds is bin/lib/build.sh's AGENT_KINDS, which record.sh's bash read.
	readyTestAgentKinds = "code docs chore"
)

// The functions a row names.
const (
	readyFnBuildable  = "buildable_story"
	readyFnStarted    = "one_off_started"
	readyFnDepHolds   = "dep_holds"
	readyFnEpicReady  = "epic_ready_story"
	readyFnBoardReady = "board_ready"
	readyFnHolding    = "epic_holding_deps"
	readyFnPlannables = "plannable_epics"
	readyFnPlannable  = "plannable_epic"
	readyFnUnblocked  = "unblocked_epic"
)

// readyTestModes are board_ready's arguments as a row names them.
var readyTestModes = map[string]ReadyMode{readyTestNoArg: ReadyPlain, "--review": ReadyReview, "--started": ReadyStarted}

// readyTestRow is one recorded answer.
type readyTestRow struct{ project, fn, arg, want string }

// TestReady runs each rule of ready.go on record.sh's two projects and checks each answer is the one
// the bash gave. If a rule drifts from its bash (a ready story of kind lead read as buildable, a started
// one-off listed by plain board_ready or dropped by --started, a done story counted as open by
// dep_holds, a resuming HLD's epic offered for planning, a later epic with stories offered as
// unblocked), its rows go red.
func TestReady(t *testing.T) {
	rows := readyTestRows(t)
	seen := map[string]bool{}
	projects := map[string]ReadyDeps{}
	for _, c := range rows {
		seen[c.fn] = true
		key := c.project + "\t" + readyTestOnlyEpic(c)
		d, ok := projects[key]
		if !ok {
			d = readyTestProject(t, c)
			projects[key] = d
		}
		if got := readyTestAnswer(t, d, c); got != c.want {
			t.Errorf("%s %s %q: got %q, want %q", c.project, c.fn, c.arg, got, c.want)
		}
	}
	for _, fn := range []string{readyFnBuildable, readyFnStarted, readyFnDepHolds, readyFnEpicReady,
		readyFnBoardReady, readyFnHolding, readyFnPlannables, readyFnPlannable, readyFnUnblocked} {
		if !seen[fn] {
			t.Errorf("expected.tsv has no %s row", fn)
		}
	}
}

// readyTestRows reads expected.tsv.
func readyTestRows(t *testing.T) []readyTestRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(readyTestDir, readyTestExpected))
	if err != nil {
		t.Fatal(err)
	}
	var rows []readyTestRow
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("expected.tsv: %q has %d fields, want 4", l, len(f))
		}
		rows = append(rows, readyTestRow{project: f[0], fn: f[1], arg: readyTestUnquote(t, f[2]),
			want: readyTestUnquote(t, f[3])})
	}
	return rows
}

func readyTestUnquote(t *testing.T, s string) string {
	t.Helper()
	v, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		t.Fatalf("expected.tsv: %q: %v", s, err)
	}
	return v
}

// readyTestProject builds a project as record.sh does: a git checkout with no commit holding the
// board, .swarm/ and a <project>-wt/<slug> folder for each slug in worktrees. For a row of
// unblocked_epic whose argument is only=<epic>, every other later epic is off the board. No rule here
// writes, so TestReady builds each project once and shares it between rows. Its ReadyDeps' funcs answer
// as bash's helpers do on this board, epic_built as record.sh's stand-in does.
func readyTestProject(t *testing.T, c readyTestRow) ReadyDeps {
	t.Helper()
	root := filepath.Join(t.TempDir(), c.project)
	board := filepath.Join(root, readyTestBoard)
	readyTestCopy(t, filepath.Join(readyTestDir, readyTestBoard), board)
	readyTestCopy(t, filepath.Join(readyTestDir, readyTestSwarm), filepath.Join(root, ".swarm"))
	if err := os.MkdirAll(filepath.Join(root, ".swarm", "board-state"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := git.Repo{}.Run(iface.GitCall{Dir: root, Bound: readyTestBound, Args: []string{"init", "-q", root}})
	if err != nil || res.Code != 0 || res.TimedOut {
		t.Fatalf("git init: %v %+v", err, res)
	}
	for _, s := range readyTestLines(t, readyTestWorktrees) {
		if err := os.MkdirAll(root+"-wt/"+s, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if only := readyTestOnlyEpic(c); only != "" {
		later, _ := filepath.Glob(filepath.Join(board, "epics", readyTestLater+"*.md"))
		for _, f := range later {
			if filepath.Base(f) != only+".md" {
				if err := os.Remove(f); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root}
	built := readyTestLines(t, readyTestBuilt)
	stories := func(epic string) ([]string, error) { return readyTestEpicStories(r, epic) }
	return ReadyDeps{
		Graph:      graph.Graph{Reader: r, Repo: git.Repo{}},
		InRepo:     c.project == readyTestIn,
		AgentKinds: readyTestAgentKinds,
		EpicBuilt:  func(epic string) (bool, error) { return slices.Contains(built, epic), nil },
		EpicHasStories: func(epic string) (bool, error) {
			s, err := stories(epic)
			return len(s) > 0, err
		},
		EpicStories: stories,
		RepoDir:     func(name string) (string, error) { return base.RepoDir(r.Store, root, root+"/repos", name) },
		WorktreeFor: func(src, slug string) string { return path.Dir(src) + "/" + path.Base(src) + "-wt/" + slug },
	}
}

// readyTestOnlyEpic is the <epic> of an unblocked_epic row whose argument is only=<epic>, else "".
func readyTestOnlyEpic(c readyTestRow) string {
	if only, ok := strings.CutPrefix(c.arg, readyTestOnly); ok && c.fn == readyFnUnblocked {
		return only
	}
	return ""
}

// readyTestEpicStories is epic_stories <epic>: the board's stories whose epic: is <epic>, but an after:
// lead story of it (kind lead, with <epic> among its after: slugs), in board order.
func readyTestEpicStories(r frontmatter.Reader, epic string) ([]string, error) {
	files, err := graph.BoardFiles(r.Store, r.Board, readyStories)
	var out []string
	for _, f := range files {
		e, _, _ := r.FM(f, readyKeyEpic)
		kind, _, _ := r.GetFM(f, readyKeyKind)
		after, _ := graph.FMList(r, f, "after")
		if strings.TrimRight(string(e), "\n") != epic {
			continue
		}
		if strings.TrimRight(string(kind), "\n") == "lead" && slices.Contains(strings.Fields(after), epic) {
			continue
		}
		out = append(out, f)
	}
	return out, err
}

// readyTestAnswer is the Go's answer for one row, as record.sh prints it.
func readyTestAnswer(t *testing.T, d ReadyDeps, c readyTestRow) string {
	t.Helper()
	board := d.Graph.Reader.Board
	var yes bool
	var lines []string
	var one string
	var err error
	switch c.fn {
	case readyFnBuildable:
		yes, err = d.BuildableStory(board + "/" + c.arg)
	case readyFnStarted:
		yes, err = d.OneOffStarted(c.arg)
	case readyFnDepHolds:
		s, serr := d.Graph.OpenItem(board + "/stories/" + c.arg + ".md")
		e, eerr := d.Graph.OpenItem(board + "/epics/" + c.arg + ".md")
		if serr != nil || eerr != nil {
			t.Fatalf("open_item %s: %v %v", c.arg, serr, eerr)
		}
		yes, err = d.DepHolds(c.arg, s, e)
	case readyFnEpicReady:
		yes, err = d.EpicReadyStory(c.arg)
	case readyFnBoardReady:
		mode, ok := readyTestModes[c.arg]
		if !ok {
			t.Fatalf("board_ready: no mode %q", c.arg)
		}
		lines, err = d.BoardReady(mode)
		one = strings.Join(lines, "\n")
	case readyFnHolding:
		files, gerr := graph.BoardFiles(d.Graph.Reader.Store, board, readyEpics)
		if gerr != nil {
			t.Fatal(gerr)
		}
		lines, err = d.EpicHoldingDeps(files)
		one = strings.Join(lines, "\n")
	case readyFnPlannables:
		lines, err = d.PlannableEpics()
		one = strings.Join(lines, "\n")
	case readyFnPlannable:
		one, err = d.PlannableEpic()
	case readyFnUnblocked:
		one, err = d.UnblockedEpic()
	default:
		t.Fatalf("expected.tsv: no function %q", c.fn)
	}
	if err != nil {
		t.Errorf("%s %s %q: %v", c.project, c.fn, c.arg, err)
	}
	switch c.fn {
	case readyFnBuildable, readyFnStarted, readyFnDepHolds, readyFnEpicReady:
		if yes {
			return readyTestTrue
		}
		return readyTestFalse
	}
	return one
}

// readyTestLines is the lines of testdata/ready/<name>.
func readyTestLines(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(readyTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(b))
}

// readyTestCopy copies the regular files under src to dst, keeping their paths.
func readyTestCopy(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dst, rel)), 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// readyTestStatStore is the real store, but a Stat of a path in fail returns its error.
type readyTestStatStore struct {
	store.Files
	fail map[string]error
}

func (s readyTestStatStore) Stat(p string) (fs.FileInfo, error) {
	if err := s.fail[p]; err != nil {
		return nil, err
	}
	return s.Files.Stat(p)
}

// TestReadyStartedFailsClosed checks one_off_started fails closed: a worktree whose Stat fails with a
// permission error counts as started, with the path and the error noted, while a missing worktree is
// still not started and a folder still is. If started read any Stat error as no build, the unreadable
// worktree's story would read as unstarted and get a second build over the first.
func TestReadyStartedFailsClosed(t *testing.T) {
	d := readyTestProject(t, readyTestRow{project: readyTestOut})
	src, err := d.RepoDir("")
	if err != nil {
		t.Fatal(err)
	}
	const denied = "s-none"
	wt := d.WorktreeFor(src, denied)
	perm := &fs.PathError{Op: "stat", Path: wt, Err: fs.ErrPermission}
	d.Graph.Reader.Store = readyTestStatStore{fail: map[string]error{wt: perm}}

	yes, err := d.OneOffStarted(denied)
	if !yes {
		t.Errorf("one_off_started %s with a permission error on its worktree: got false, want true", denied)
	}
	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), wt) {
		t.Errorf("one_off_started %s: got error %v, want the permission error with %s", denied, err, wt)
	}
	for slug, want := range map[string]bool{"s-act": false, "s-started": true} {
		yes, err := d.OneOffStarted(slug)
		if yes != want || err != nil {
			t.Errorf("one_off_started %s: got %v, %v, want %v, nil", slug, yes, err, want)
		}
	}
}

// If PlannableEpics stopped leaving out an epic under the lead's hold, hid the next one with it, or took a
// hold on a story for the epic that shares its slug, or if HeldEpics named one that could not be planned
// anyway, this goes red.
func TestReadyHeldEpics(t *testing.T) {
	d := readyTestProject(t, readyTestRow{project: readyTestOut})
	all, err := d.PlannableEpics()
	if err != nil || len(all) < 3 {
		t.Fatalf("plannable %q, error %v; want three epics or more", all, err)
	}
	shared := all[2]
	story := d.Graph.Reader.Board + "/stories/" + shared + ".md"
	if err := os.WriteFile(story, []byte("---\nstatus: later\nkind: code\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		holds      map[string]bool
		free, held []string
	}{
		{"no hold", nil, all, nil},
		{"the first held", map[string]bool{all[0]: true}, all[1:], all[:1]},
		{"a story's slug", map[string]bool{shared: true}, all, nil},
		{"an epic that waits on another", map[string]bool{"plan-dep": true}, all, nil},
	} {
		d.EpicHolds = func() map[string]bool { return tc.holds }
		free, ferr := d.PlannableEpics()
		held, herr := d.HeldEpics()
		if err := errors.Join(ferr, herr); err != nil || !slices.Equal(free, tc.free) || !slices.Equal(held, tc.held) {
			t.Errorf("%s: plannable %q, held %q, error %v; want %q and %q", tc.name, free, held, err, tc.free, tc.held)
		}
		if first, err := d.PlannableEpic(); err != nil || first != tc.free[0] {
			t.Errorf("%s: the step's epic %q, error %v; want %q", tc.name, first, err, tc.free[0])
		}
	}
}
