package next

import (
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// The folders and files under testdata/stage/. record.sh says how each project of cases is built, and
// wrote expected.tsv: <case> TAB <function> TAB <argument> TAB <output>, the last two Go-quoted.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/next/testdata/stage/record.sh
const (
	stageTestDir       = "testdata/stage"
	stageTestBoard     = "board"
	stageTestCasesFile = "cases"
	stageTestExpected  = "expected.tsv"
	stageTestBound     = 30 * time.Second
	stageTestNone      = "-"
	stageTestIn        = "1" // a cases line's in_repo for BOARD_IN_REPO=1
	stageTestTrue      = "true"
	stageTestFalse     = "false"
	stageTestWho       = "stage <stage@example.com> 1704067200 +0000"
	stageTestOrigin    = "-origin.git" // the project's origin, beside it
)

// The functions a row names.
const (
	stageFnStaged    = "staged_draft"
	stageFnDue       = "stage_due"
	stageFnStep      = "stage_step"
	stageFnGit       = "stage_due_git"
	stageFnPROpen    = "stage_pr_open"
	stageFnWorktrees = "stage_worktrees"
	stageFnBlocked   = "hld_blocked"
)

// stageTestCase is one line of cases.
type stageTestCase struct {
	name, inRepo, base, tags, side, worktrees, drop string
}

// stageTestRow is one recorded answer.
type stageTestRow struct{ project, fn, arg, want string }

// stageTestRepo is a Repo that counts the git calls made through it.
type stageTestRepo struct {
	iface.Repo
	calls int
}

func (r *stageTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.calls++
	return r.Repo.Run(call)
}

// TestStage runs each rule of stage.go on record.sh's projects and checks each answer is the one the
// bash gave, with each project's tags on its origin too. stage_due_git's count is the Go's own where
// a draft is staged: symbolic-ref, the two reads that key origin's tags (its URL and origin/<base>'s
// commit) and one ancestry read, where bash made two, as the run's earlier read of origin's tags
// answers the third call. If a rule drifts from its bash (a draft staged without its HLD's epics grant or on a board
// outside the repo, the lowest stage or the tag compared as text, a stage offered while its PR's
// worktree is there, a git read with no draft staged, an HLD not ending in ## Epics passed on a board
// in the repo), its rows go red.
func TestStage(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	cases := stageTestCases(t)
	seen := map[string]bool{}
	projects := map[string]StageDeps{}
	for _, c := range stageTestRows(t) {
		seen[c.fn] = true
		d, ok := projects[c.project]
		if !ok {
			k, found := cases[c.project]
			if !found {
				t.Fatalf("expected.tsv: no case %q in cases", c.project)
			}
			d = stageTestProject(t, k)
			projects[c.project] = d
		}
		if got := stageTestAnswer(t, d, c); got != c.want {
			t.Errorf("%s %s %q: got %q, want %q", c.project, c.fn, c.arg, got, c.want)
		}
	}
	for _, fn := range []string{stageFnStaged, stageFnDue, stageFnStep, stageFnGit, stageFnPROpen,
		stageFnWorktrees, stageFnBlocked} {
		if !seen[fn] {
			t.Errorf("expected.tsv has no %s row", fn)
		}
	}
	for name := range cases {
		if _, ok := projects[name]; !ok {
			t.Errorf("expected.tsv has no row for the case %s", name)
		}
	}
}

// stageTestCases reads cases, by name.
func stageTestCases(t *testing.T) map[string]stageTestCase {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(stageTestDir, stageTestCasesFile))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]stageTestCase{}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if len(f) != 7 {
			t.Fatalf("cases: %q has %d fields, want 7", l, len(f))
		}
		out[f[0]] = stageTestCase{name: f[0], inRepo: f[1], base: f[2], tags: f[3], side: f[4], worktrees: f[5], drop: f[6]}
	}
	return out
}

// stageTestRows reads expected.tsv.
func stageTestRows(t *testing.T) []stageTestRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(stageTestDir, stageTestExpected))
	if err != nil {
		t.Fatal(err)
	}
	var rows []stageTestRow
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("expected.tsv: %q has %d fields, want 4", l, len(f))
		}
		rows = append(rows, stageTestRow{project: f[0], fn: f[1], arg: stageTestUnquote(t, f[2]),
			want: stageTestUnquote(t, f[3])})
	}
	return rows
}

func stageTestUnquote(t *testing.T, s string) string {
	t.Helper()
	v, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		t.Fatalf("expected.tsv: %q: %v", s, err)
	}
	return v
}

// stageTestItems is a cases column's comma-separated items, none for -.
func stageTestItems(s string) []string {
	if s == stageTestNone {
		return nil
	}
	return strings.Split(s, ",")
}

// stageTestGit runs git in dir with stdin, failing the test when git fails.
func stageTestGit(t *testing.T, dir, stdin string, args ...string) {
	t.Helper()
	res, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: stageTestBound, Stdin: stdin, Args: args})
	if err != nil || res.Code != 0 || res.TimedOut {
		t.Fatalf("git %s: %v %+v", strings.Join(args, " "), err, res)
	}
}

// stageTestProject builds the case's project as record.sh does, and gives the StageDeps over it, its
// Repo a stageTestRepo.
func stageTestProject(t *testing.T, c stageTestCase) StageDeps {
	t.Helper()
	root := filepath.Join(t.TempDir(), c.name)
	board := filepath.Join(root, stageTestBoard)
	readyTestCopy(t, filepath.Join(stageTestDir, stageTestBoard), board)
	if err := os.MkdirAll(filepath.Join(root, ".swarm", "board-state"), 0o755); err != nil {
		t.Fatal(err)
	}
	stageTestGit(t, root, "", "init", "-q", "--template=", "-b", "main", root)
	var fi strings.Builder
	fi.WriteString("commit refs/heads/main\nmark :1\ncommitter " + stageTestWho + "\ndata 0\n\n")
	fi.WriteString("commit refs/heads/side\nmark :2\ncommitter " + stageTestWho + "\ndata 0\nfrom :1\n\n")
	for _, tag := range stageTestItems(c.tags) {
		fi.WriteString("reset refs/tags/" + tag + "\nfrom :1\n\n")
	}
	for _, tag := range stageTestItems(c.side) {
		fi.WriteString("reset refs/tags/" + tag + "\nfrom :2\n\n")
	}
	base := c.base
	if base == stageTestNone {
		base = "main"
	}
	fi.WriteString("reset refs/remotes/origin/" + base + "\nfrom :1\n\n")
	stageTestGit(t, root, fi.String(), "fast-import", "--quiet")
	if c.base != stageTestNone {
		stageTestGit(t, root, "", "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+c.base)
	}
	// The tags go to an origin of their own, which the stage step reads, as record.sh's local tags were
	// what bash's stage_due read.
	origin := root + stageTestOrigin
	stageTestGit(t, root, "", "init", "-q", "--bare", "--template=", origin)
	stageTestGit(t, root, "", "remote", "add", "origin", origin)
	stageTestGit(t, root, "", "push", "-q", "origin", "refs/tags/*:refs/tags/*")
	for _, w := range stageTestItems(c.worktrees) {
		if err := os.MkdirAll(root+"-wt/"+w, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range stageTestItems(c.drop) {
		if err := os.Remove(filepath.Join(board, stageEpics, e+stageSuffix)); err != nil {
			t.Fatal(err)
		}
	}
	repo := &stageTestRepo{Repo: git.Repo{}}
	return StageDeps{
		Reader:      frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root},
		Repo:        repo,
		InRepo:      c.inRepo == stageTestIn,
		WorktreeFor: func(src, slug string) string { return path.Dir(src) + "/" + path.Base(src) + "-wt/" + slug },
		Tags:        &release.OriginTagRead{Repo: repo, Store: store.Files{}, Clock: time.Now, ProjectDir: root},
	}
}

// stageTestAnswer is the Go's answer for one row, as record.sh prints it.
func stageTestAnswer(t *testing.T, d StageDeps, c stageTestRow) string {
	t.Helper()
	var out string
	var err error
	switch c.fn {
	case stageFnStaged:
		files, gerr := graph.BoardFiles(d.Reader.Store, d.Reader.Board, stageEpics)
		if gerr != nil {
			t.Fatal(gerr)
		}
		var rows []StageDraft
		rows, err = d.StagedDraft(files)
		lines := make([]string, 0, len(rows))
		for _, r := range rows {
			lines = append(lines, r.String())
		}
		out = strings.Join(lines, "\n")
	case stageFnDue:
		var open StageOpen
		open, err = d.StageDue()
		out = open.Line()
	case stageFnStep:
		var open StageOpen
		open, err = d.StageDue()
		if step, why := open.Step(); step != "" {
			out = step + "\n" + why
		}
	case stageFnGit:
		repo := d.Repo.(*stageTestRepo)
		before := repo.calls
		_, err = d.StageDue()
		out = strconv.Itoa(repo.calls - before)
	case stageFnPROpen:
		out = stageTestFalse
		if d.StagePROpen(c.arg) {
			out = stageTestTrue
		}
	case stageFnWorktrees:
		var lines []string
		lines, err = d.StageWorktrees()
		out = strings.Join(lines, "\n")
	case stageFnBlocked:
		out, err = d.HLDBlocked(d.Reader.Board + "/" + c.arg)
	default:
		t.Fatalf("expected.tsv: no function %q", c.fn)
	}
	if err != nil {
		t.Errorf("%s %s %q: %v", c.project, c.fn, c.arg, err)
	}
	return out
}
