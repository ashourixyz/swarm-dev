package touchesrows

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fixtures: testdata/idle/cases.json, one board per case, each want the lines touches_rows.py
// --idle printed for it before the mode went, or, in a case added since, what the bash test of the entry
// wanted. This test checks the Go against them through a stand-in git.
const (
	idleTestCases    = "testdata/idle/cases.json"
	idleTestProject  = "proj"
	idleTestQueue    = 30
	idleTestAge      = 60            // minutes a story's files are old when its case gives no age
	idleTestNow      = 1_800_000_000 // the Go test's fixed now, in seconds since the epoch
	idleTestTimeForm = "2006-01-02T15:04:05Z"
	idleTestNoRepo   = 128 // git's exit code for a folder that is no repository
)

// idleTestKinds are bash's AGENT_KINDS, the kinds a case's Kinds stands in for when it has none.
var idleTestKinds = []string{"code", "docs", "chore"}

// idleTestFile is one story or epic of a case: its front matter's lines, its state file's lines (no
// file when none) and, for a story, how many minutes ago its files last changed.
type idleTestFile struct {
	Slug  string   `json:"slug"`
	Front []string `json:"front"`
	State []string `json:"state"`
	Age   *float64 `json:"age"`
}

// idleTestCase is one board and the lines touches_rows.py --idle printed for it. Events are
// [minutes from now, command, target, agent, outcome]; Branches are each checkout's story branches,
// by repo ("" for the project); Hang names the checkouts whose git read never ends; NoGit is a project
// that is no git repo.
type idleTestCase struct {
	Name      string              `json:"name"`
	Why       string              `json:"why"`
	Kinds     []string            `json:"kinds"`
	Queue     int                 `json:"queue"`
	Backlog   string              `json:"backlog"`
	Repos     []string            `json:"repos"`
	Stories   []idleTestFile      `json:"stories"`
	Epics     []idleTestFile      `json:"epics"`
	Events    [][]any             `json:"events"`
	Worktrees []idleTestWorktree  `json:"worktrees"`
	Reports   []string            `json:"reports"`
	Branches  map[string][]string `json:"branches"`
	Hang      []string            `json:"hang"`
	NoGit     bool                `json:"no_git"`
	Want      []string            `json:"want"`
}

// idleTestWorktree is a story's worktree folder, <checkout>-wt/<slug>, made for a case.
type idleTestWorktree struct {
	Repo string `json:"repo"`
	Slug string `json:"slug"`
}

// idleTestLoad reads the cases.
func idleTestLoad(t *testing.T) []idleTestCase {
	t.Helper()
	data, err := os.ReadFile(idleTestCases)
	if err != nil {
		t.Fatal(err)
	}
	var cs []idleTestCase
	if err := json.Unmarshal(data, &cs); err != nil {
		t.Fatalf("%s: %v", idleTestCases, err)
	}
	return cs
}

// args is the case's IdleArgs at now.
func (c idleTestCase) args(now float64) IdleArgs {
	a := IdleArgs{Kinds: c.Kinds, QueueMinutes: c.Queue, Backlog: c.Backlog, Now: now}
	if a.Kinds == nil {
		a.Kinds = idleTestKinds
	}
	if a.QueueMinutes == 0 {
		a.QueueMinutes = idleTestQueue
	}
	return a
}

// idleTestCheckout is the folder of repo r in the fixture under root: the project for "".
func idleTestCheckout(root, r string) string {
	if r == "" {
		return filepath.Join(root, idleTestProject)
	}
	return filepath.Join(root, "repos", r)
}

// idleTestBoard is the fixture's Board under root.
func idleTestBoard(root string) Board {
	proj := idleTestCheckout(root, "")
	return Board{Stories: filepath.Join(root, "board", "stories"), State: filepath.Join(proj, ".swarm", "board-state", "stories"),
		Project: proj, Repos: filepath.Join(root, "repos")}
}

// idleTestWrite writes data to path, making its folders.
func idleTestWrite(t *testing.T, path string, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// idleTestBuild lays the case's board out under a new root, its files' times and its events
// counted back from now, and gives the root. The project and each of Repos have a .git folder, so a
// story whose repo: is the project's own name reads the project; NoGit leaves the project's out.
func idleTestBuild(t *testing.T, c idleTestCase, now float64) string {
	t.Helper()
	root := t.TempDir()
	b := idleTestBoard(root)
	for _, r := range append([]string{""}, c.Repos...) {
		if r == "" && c.NoGit {
			continue
		}
		if err := os.MkdirAll(filepath.Join(idleTestCheckout(root, r), ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range c.Stories {
		age := float64(idleTestAge)
		if s.Age != nil {
			age = *s.Age
		}
		when := time.Unix(int64(now-age*60), 0)
		paths := []string{filepath.Join(b.Stories, s.Slug+".md")}
		idleTestWrite(t, paths[0], "---\n"+strings.Join(s.Front, "\n")+"\n---\n\n# "+s.Slug+"\n")
		if s.State != nil {
			paths = append(paths, filepath.Join(b.State, s.Slug))
			idleTestWrite(t, paths[1], strings.Join(s.State, "\n")+"\n")
		}
		for _, p := range paths {
			if err := os.Chtimes(p, when, when); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, e := range c.Epics {
		idleTestWrite(t, filepath.Join(root, "board", "epics", e.Slug+".md"), "---\n"+strings.Join(e.Front, "\n")+"\n---\n")
		if e.State != nil {
			idleTestWrite(t, filepath.Join(filepath.Dir(b.State), "epics", e.Slug), strings.Join(e.State, "\n")+"\n")
		}
	}
	var lines []string
	for _, e := range c.Events {
		at := time.Unix(int64(now+e[0].(float64)*60), 0).UTC().Format(idleTestTimeForm)
		lines = append(lines, strings.Join([]string{at, e[1].(string), e[2].(string), e[3].(string), e[4].(string)}, "\t"))
	}
	idleTestWrite(t, filepath.Join(b.Project, ".swarm", "events.tsv"), strings.Join(lines, "\n")+"\n")
	for _, w := range c.Worktrees {
		src := idleTestCheckout(root, w.Repo)
		if err := os.MkdirAll(filepath.Join(filepath.Dir(src), filepath.Base(src)+"-wt", w.Slug), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range c.Reports {
		idleTestWrite(t, filepath.Join(b.Project, ".swarm", "conduct-"+r+".report.md"), "# report\n")
	}
	return root
}

// idleTestRepo is a stand-in git for Idle's branch read: each checkout's story branches as the
// case gives them, a hung read for each checkout in hang, and exit 128 for a folder that is no
// checkout. It fails the test on a read of any other form, a bound other than 5 s, a second read of
// one checkout, and any read after a hung one.
type idleTestRepo struct {
	iface.Repo
	t        *testing.T
	branches map[string][]string
	hang     map[string]bool
	repos    map[string]bool
	read     map[string]bool
	cut      bool
}

func (r *idleTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.t.Helper()
	if want := []string{"for-each-ref", "--format=%(refname)", "refs/heads/story/"}; !slices.Equal(call.Args, want) {
		r.t.Errorf("git -C %s %q, want %q", call.Dir, call.Args, want)
	}
	if call.Bound != 5*time.Second {
		r.t.Errorf("git -C %s bound %v, want 5s", call.Dir, call.Bound)
	}
	if r.read[call.Dir] {
		r.t.Errorf("git -C %s read twice", call.Dir)
	}
	if r.cut {
		r.t.Errorf("git -C %s read after a read went past its bound", call.Dir)
	}
	r.read[call.Dir] = true
	if r.hang[call.Dir] {
		r.cut = true
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	if !r.repos[call.Dir] {
		return iface.GitResult{Code: idleTestNoRepo, Stderr: "fatal: not a git repository\n"}, nil
	}
	var out strings.Builder
	for _, s := range r.branches[call.Dir] {
		out.WriteString("refs/heads/story/" + s + "\n")
	}
	return iface.GitResult{Stdout: out.String()}, nil
}

// idleTestStandIn is the case's stand-in git over the fixture under root.
func idleTestStandIn(t *testing.T, c idleTestCase, root string) *idleTestRepo {
	r := &idleTestRepo{t: t, branches: map[string][]string{}, hang: map[string]bool{}, repos: map[string]bool{},
		read: map[string]bool{}}
	for _, name := range append([]string{""}, c.Repos...) {
		r.repos[idleTestCheckout(root, name)] = true
	}
	for name, bs := range c.Branches {
		r.branches[idleTestCheckout(root, name)] = bs
	}
	for _, name := range c.Hang {
		r.hang[idleTestCheckout(root, name)] = true
	}
	return r
}

// idleTestSame fails the test when got is not want, line for line.
func idleTestSame(t *testing.T, side string, c idleTestCase, got []string) {
	t.Helper()
	if !slices.Equal(got, c.Want) && (len(got) != 0 || len(c.Want) != 0) {
		t.Errorf("case %s: %s gave\n  %s\nwant\n  %s\n(%s)", c.Name, side, strings.Join(got, "\n  "),
			strings.Join(c.Want, "\n  "), c.Why)
	}
}

// TestIdle runs Idle over every case and wants the lines touches_rows.py --idle printed: a blocked
// story whose dependency is in review, shares a touches part or is in its needs; a ready story under
// and past queue_minutes, started, of a draft epic, with a running conductor, clashing with a build,
// with its branch there; and a git read cut at 5 s, after which no checkout is read. Each case's why
// names what goes red.
func TestIdle(t *testing.T) {
	for _, c := range idleTestLoad(t) {
		root := idleTestBuild(t, c, idleTestNow)
		got, err := Idle(store.Files{}, idleTestStandIn(t, c, root), idleTestBoard(root), c.args(idleTestNow))
		if err != nil {
			t.Errorf("case %s: %v", c.Name, err)
			continue
		}
		idleTestSame(t, "Idle", c, got)
	}
}

// idleTestNoStart is a git that cannot start.
type idleTestNoStart struct{ iface.Repo }

func (idleTestNoStart) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{}, os.ErrNotExist
}

// TestIdleErrors: if an unreadable story file, or a git that cannot start, stopped failing the call,
// next would print a partial list as if it were whole (the Python raises, and bash's idle_now warns).
func TestIdleErrors(t *testing.T) {
	c := idleTestCase{Name: "errors", Stories: []idleTestFile{{Slug: "a", Front: []string{"status: ready", "touches: [a.go]"}}}}
	root := idleTestBuild(t, c, idleTestNow)
	b := idleTestBoard(root)
	if _, err := Idle(store.Files{}, idleTestNoStart{}, b, c.args(idleTestNow)); err == nil {
		t.Error("Idle over a git that cannot start gave no error")
	}
	if err := os.Mkdir(filepath.Join(b.Stories, "broken.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Idle(store.Files{}, nil, b, c.args(idleTestNow)); err == nil {
		t.Error("Idle over a story file that cannot be read gave no error")
	}
}
