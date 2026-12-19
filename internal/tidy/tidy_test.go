package tidy

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants below are what bash's tidy_panes, tidy_worktrees and kb_size (bin/lib/lifecycle.sh at main 59e3310c)
// printed over the same fixtures, sourced with herdr, gh, du, base_for, binary_run and pane_closed as
// shell functions acting as the doubles here act, and git worktree list's entries sorted by path as
// tidyTestRepo sorts them. <root> stands for the fixture's folder.

const (
	tidyTestBound = 30 * time.Second
	tidyTestWhen  = "2026-06-01T12:00:00Z"
	tidyTestRoot  = "<root>"
	tidyTestKB    = 300 // what DiskKB, and the recording's du, give for every worktree
)

// tidyTestGit runs git -C dir args at a fixed author, committer and time, unsigned, and gives its
// stdout.
func tidyTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	env := []string{"GIT_AUTHOR_DATE=" + tidyTestWhen, "GIT_COMMITTER_DATE=" + tidyTestWhen, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
	res, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Env: env, Bound: tidyTestBound, Args: append([]string{"-c", "user.name=t",
		"-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "-c", "init.defaultBranch=main"}, args...)})
	if err != nil || res.Code != 0 {
		t.Fatalf("git %v: %v, %s", args, err, res.Stderr)
	}
	return res.Stdout
}

// tidyTestWrite writes text to p, making its folders.
func tidyTestWrite(t *testing.T, p, text string) {
	t.Helper()
	tidyTestNoErr(t, os.MkdirAll(filepath.Dir(p), 0o755))
	tidyTestNoErr(t, os.WriteFile(p, []byte(text), 0o644))
}

// tidyTestFixture builds, under root: origin.git; proj, its clone, with docs/stories/on-board.md; and
// proj's worktrees, one under proj-wt/ for each reason tidy keeps or removes one, one whose folder was
// removed by hand (gone) and one outside proj-wt/ (elsewhere/outside).
func tidyTestFixture(t *testing.T, root string) string {
	t.Helper()
	tidyTestGit(t, root, "init", "-q", "--bare", "origin.git")
	tidyTestGit(t, root, "clone", "-q", root+"/origin.git", "proj")
	p := root + "/proj"
	tidyTestWrite(t, p+"/docs/stories/on-board.md", "---\nstatus: ready\n---\n")
	tidyTestGit(t, p, "add", ".")
	tidyTestGit(t, p, "commit", "-q", "-m", "start")
	tidyTestGit(t, p, "push", "-q", "origin", "main")
	wt := root + "/proj-wt/"
	add := func(name, branch string) string {
		if branch == "" {
			tidyTestGit(t, p, "worktree", "add", "-q", "--detach", wt+name, "main")
		} else {
			tidyTestGit(t, p, "worktree", "add", "-q", "-b", branch, wt+name, "main")
		}
		return wt + name
	}
	commit := func(dir, file string) {
		tidyTestWrite(t, dir+"/"+file, file+"\n")
		tidyTestGit(t, dir, "add", file)
		tidyTestGit(t, dir, "commit", "-q", "-m", file)
	}
	// Where a worktree has two reasons, the first in tidy's order is the one named: on-board is
	// locked too, board-locked is locked with no origin ref, board-new has a pane open in it, pane-pr
	// has a pane and an open PR, has-pr has uncommitted work, and dirty a commit not on origin.
	tidyTestGit(t, p, "worktree", "lock", add("on-board", "story/on-board"))
	tidyTestGit(t, p, "worktree", "lock", add("locked", "story/locked"))
	tidyTestGit(t, p, "worktree", "lock", add("board-locked", "board/board-locked"))
	add("board-new", "board/board-new")
	add("board-pushed", "board/board-pushed")
	tidyTestGit(t, p, "push", "-q", "origin", "board/board-pushed")
	add("in-pane", "story/in-pane")
	add("pane-pr", "story/pane-pr")
	tidyTestWrite(t, add("has-pr", "story/has-pr")+"/new.txt", "new\n")
	dirty := add("dirty", "story/dirty")
	commit(dirty, "dirty.txt")
	tidyTestWrite(t, dirty+"/new.txt", "new\n")
	sf := add("status-fails", "story/status-fails")
	tidyTestWrite(t, strings.TrimSpace(tidyTestGit(t, sf, "rev-parse", "--path-format=absolute", "--git-path", "index")), "not an index")
	commit(add("unpushed", "story/unpushed"), "unpushed.txt")
	commit(add("detached-off", ""), "off.txt")
	add("detached-on", "")
	add("merged", "story/merged")
	commit(add("pushed", "story/pushed"), "pushed.txt")
	tidyTestGit(t, p, "push", "-q", "origin", "story/pushed")
	add("refused", "story/refused")
	tidyTestNoErr(t, os.RemoveAll(add("gone", "story/gone")))
	tidyTestGit(t, p, "worktree", "add", "-q", "-b", "story/outside", root+"/elsewhere/outside", "main")
	return p
}

// tidyTestPanes is herdr's pane list over the fixture: a pane in the project, one under in-pane/ (its
// cwd with a trailing slash), one with no id or cwd, one each in board-new and pane-pr, and one whose
// cwd starts with detached-on's path but is not under it.
const tidyTestPanes = `{"result":{"panes":[{"pane_id":"w:1","cwd":"<root>/proj"},` +
	`{"pane_id":"w:3","cwd":"<root>/proj-wt/in-pane/sub/"},{"cwd":null},{"pane_id":"w:7","cwd":"<root>/proj-wt/board-new"},` +
	`{"pane_id":"w:8","cwd":"<root>/proj-wt/pane-pr"},` +
	`{"pane_id":"w:4","cwd":"<root>/proj-wt/detached-on-x"}]}}`

// tidyTestRepo is git.Repo with two changes: git worktree list's entries after the main one sorted by
// path, as readdir's order differs by file system, and a worktree remove of refused/ refused as git
// refuses a worktree with untracked files.
type tidyTestRepo struct{ git.Repo }

func (r tidyTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	args := strings.Join(call.Args, " ")
	if strings.HasPrefix(args, "worktree remove ") && strings.HasSuffix(args, "/refused") {
		return iface.GitResult{Code: 128, Stderr: "fatal: '" + call.Args[2] + "' contains modified or untracked files, use --force to delete it\n"}, nil
	}
	got, err := r.Repo.Run(call)
	if args == "worktree list --porcelain" && err == nil {
		blocks := strings.Split(strings.TrimSuffix(got.Stdout, "\n\n"), "\n\n")
		slices.Sort(blocks[1:])
		got.Stdout = strings.Join(blocks, "\n\n") + "\n\n"
	}
	return got, err
}

// tidyTestRun is one Worktrees or Panes run's doubles and what they saw.
type tidyTestRun struct {
	root      string
	out, err  bytes.Buffer
	heads     HeadsEnd
	paneList  error // PaneList's error; nil gives tidyTestPanes
	closeFail map[string]bool
	closed    []string // each PaneClosed call, "<pane>|<name>|<recorded>"
	headsRead int
}

// deps is Deps over the fixture at root/proj, with base_branches br.
func (r *tidyTestRun) deps(br string) Deps {
	st := store.Files{}
	return Deps{
		Closers: Closers{
			OpenHeads: func(dir string) ([]string, HeadsEnd) {
				r.headsRead++
				return []string{"story/has-pr", "story/pane-pr", "story/other"}, r.heads
			},
			PaneClosed: func(pane, name, rec string) { r.closed = append(r.closed, pane+"|"+name+"|"+rec) },
		},
		Repo: tidyTestRepo{}, Store: st, Out: &r.out, Err: &r.err,
		Project: r.root + "/proj", IsGit: true, Board: r.root + "/proj/docs", StateDir: r.root + "/state", Branches: br, Me: "w:0",
		PaneList: func(time.Duration) ([]byte, error) {
			return []byte(strings.ReplaceAll(tidyTestPanes, tidyTestRoot, r.root)), r.paneList
		},
		PaneClose: func(pane string, _ time.Duration) (string, string, error) {
			if r.closeFail[pane] {
				return "", "pane_not_found", errors.New("exit status 1")
			}
			return "", "", nil
		},
		DiskKB: func(string) (int64, error) { return tidyTestKB, nil },
	}
}

// tidyTestNew is a run over a new fixture; its root is the physical path, as git names it.
func tidyTestNew(t *testing.T) *tidyTestRun {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	tidyTestNoErr(t, err)
	tidyTestFixture(t, root)
	return &tidyTestRun{root: root}
}

// text is the run's stdout with the fixture's folder as <root>.
func (r *tidyTestRun) text() string { return strings.ReplaceAll(r.out.String(), r.root, tidyTestRoot) }

// tidyTestList is the list both the plain run and --yes print first.
const tidyTestList = `worktrees under <root>/proj-wt:
  remove  board-pushed  (board/board-pushed: nothing uncommitted, HEAD on origin)
  remove  detached-on  (detached HEAD: nothing uncommitted, HEAD on origin)
  remove  merged  (story/merged: nothing uncommitted, HEAD on origin)
  remove  pushed  (story/pushed: nothing uncommitted, HEAD on origin)
  remove  refused  (story/refused: nothing uncommitted, HEAD on origin)
  keep    board-locked  it is locked (git worktree unlock it first)
  keep    board-new  its board PR is not opened yet
  keep    detached-off  it has commits not on origin (its detached HEAD cde257b is not on origin/main)
  keep    dirty  it has uncommitted work
  keep    has-pr  its branch story/has-pr has an open PR
  keep    in-pane  pane w:3 is open in it
  keep    locked  it is locked (git worktree unlock it first)
  keep    on-board  its story is on the board
  keep    pane-pr  pane w:8 is open in it
  keep    status-fails  git status fails in it
  keep    unpushed  it has commits not on origin (its HEAD ad11d34 is on neither origin/story/unpushed nor origin/main)
`

func TestWorktreesList(t *testing.T) {
	r := tidyTestNew(t)
	tidyTestEqual(t, 0, Worktrees(r.deps(""), false))
	tidyTestEqual(t, tidyTestList+"(swarm.sh tidy --yes removes the 5 marked remove)\n", r.text())
	tidyTestEqual(t, 1, r.headsRead, "the open PRs are read once")
	tidyTestExists(t, true, r.root+"/proj-wt/merged", "a run with no --yes removes nothing")
}

func TestWorktreesYes(t *testing.T) {
	r := tidyTestNew(t)
	tidyTestEqual(t, 0, Worktrees(r.deps(""), true))
	tidyTestEqual(t, tidyTestList+
		"could not remove refused: fatal: '<root>/proj-wt/refused' contains modified or untracked files, use --force to delete it\n"+
		"removed 4 of 5 worktrees, freed 1 MB\n", r.text())
	for _, gone := range []string{"board-pushed", "detached-on", "merged", "pushed"} {
		tidyTestExists(t, false, r.root+"/proj-wt/"+gone)
	}
	for _, kept := range []string{"refused", "dirty", "board-new", "in-pane", "locked"} {
		tidyTestExists(t, true, r.root+"/proj-wt/"+kept)
	}
	list := tidyTestGit(t, r.root+"/proj", "worktree", "list", "--porcelain")
	tidyTestContains(t, false, list, "/proj-wt/gone\n", "prune drops the record of a folder removed by hand")
}

func TestWorktreesGhUnknown(t *testing.T) {
	r := tidyTestNew(t)
	r.heads = HeadsUnknown
	tidyTestEqual(t, 0, Worktrees(r.deps(""), false))
	tidyTestEqual(t, `worktrees under <root>/proj-wt:
  remove  detached-on  (detached HEAD: nothing uncommitted, HEAD on origin)
  keep    board-locked  it is locked (git worktree unlock it first)
  keep    board-new  its board PR is not opened yet
  keep    board-pushed  gh could not list the open PRs, so whether board/board-pushed has one is unknown
  keep    detached-off  it has commits not on origin (its detached HEAD cde257b is not on origin/main)
  keep    dirty  gh could not list the open PRs, so whether story/dirty has one is unknown
  keep    has-pr  gh could not list the open PRs, so whether story/has-pr has one is unknown
  keep    in-pane  pane w:3 is open in it
  keep    locked  it is locked (git worktree unlock it first)
  keep    merged  gh could not list the open PRs, so whether story/merged has one is unknown
  keep    on-board  its story is on the board
  keep    pane-pr  pane w:8 is open in it
  keep    pushed  gh could not list the open PRs, so whether story/pushed has one is unknown
  keep    refused  gh could not list the open PRs, so whether story/refused has one is unknown
  keep    status-fails  gh could not list the open PRs, so whether story/status-fails has one is unknown
  keep    unpushed  gh could not list the open PRs, so whether story/unpushed has one is unknown
(swarm.sh tidy --yes removes the 1 marked remove)
`, r.text())
}

func TestWorktreesNoBase(t *testing.T) {
	r := tidyTestNew(t)
	r.heads = HeadsNoOrigin
	tidyTestEqual(t, 0, Worktrees(r.deps("nope"), false))
	tidyTestEqual(t, `worktrees under <root>/proj-wt:
  remove  board-pushed  (board/board-pushed: nothing uncommitted, HEAD on origin)
  remove  pushed  (story/pushed: nothing uncommitted, HEAD on origin)
  keep    board-locked  it is locked (git worktree unlock it first)
  keep    board-new  its board PR is not opened yet
  keep    detached-off  origin's base branch could not be fetched, so whether its HEAD cde257b is on origin is unknown
  keep    detached-on  origin's base branch could not be fetched, so whether its HEAD d714046 is on origin is unknown
  keep    dirty  it has uncommitted work
  keep    has-pr  it has uncommitted work
  keep    in-pane  pane w:3 is open in it
  keep    locked  it is locked (git worktree unlock it first)
  keep    merged  origin's base branch could not be fetched, so whether its HEAD d714046 is on origin is unknown
  keep    on-board  its story is on the board
  keep    pane-pr  pane w:8 is open in it
  keep    refused  origin's base branch could not be fetched, so whether its HEAD d714046 is on origin is unknown
  keep    status-fails  git status fails in it
  keep    unpushed  origin's base branch could not be fetched, so whether its HEAD ad11d34 is on origin is unknown
(swarm.sh tidy --yes removes the 2 marked remove)
`, r.text())
	tidyTestContains(t, true, r.err.String(), "swarm: "+r.root+"/proj: origin has none of base_branches (nope)\n")
}

func TestWorktreesNoPaneList(t *testing.T) {
	r := tidyTestNew(t)
	r.paneList = errors.New("herdr failed")
	tidyTestEqual(t, 1, Worktrees(r.deps(""), true))
	tidyTestEqual(t, "worktrees under <root>/proj-wt:\nworktrees: herdr gave no pane list, so none were removed\n", r.text())
	tidyTestExists(t, true, r.root+"/proj-wt/merged")
}

func TestWorktreesNone(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	tidyTestNoErr(t, err)
	tidyTestGit(t, root, "init", "-q", "proj")
	r := &tidyTestRun{root: root}
	tidyTestEqual(t, 0, Worktrees(r.deps(""), true))
	tidyTestEqual(t, "worktrees: none under <root>/proj-wt\n", r.text())

	r = &tidyTestRun{root: root}
	d := r.deps("")
	d.IsGit = false
	tidyTestEqual(t, 0, Worktrees(d, true))
	tidyTestEqual(t, "worktrees: the project is not a git repo, so none were looked at\n", r.text())

	r = &tidyTestRun{root: root}
	d = r.deps("")
	d.Project = root + "/missing"
	tidyTestEqual(t, 1, Worktrees(d, true))
	tidyTestEqual(t, "worktrees: git could not list the worktrees of <root>/missing\n", r.text())
}

// tidyTestPick is a _tidy-panes pick: a retired agent, a done agent, an empty pane, and one it keeps.
var tidyTestPick = []Pane{
	{Pane: "w:1", Name: "a-done", Reason: "retired", Tab: "t1"},
	{Pane: "w:2", Name: "b", Reason: "done; its story left the board", Tab: "t1"},
	{Pane: "w:5", Name: "-", Reason: "empty: no agent started", Tab: "t2"},
	{Pane: "w:6", Name: "c", Reason: "a live task", Tab: "t1", Keep: true},
}

const tidyTestPickList = `  a-done  retired  [t1 w:1]
  close b (done; its story left the board)  [t1 w:2]
  -  empty: no agent started  [t2 w:5]
  keep c (a live task)  [t1 w:6]
`

// panes runs Panes over pick with records t1 and t2 in StateDir.
func (r *tidyTestRun) panes(t *testing.T, pick []Pane, yes bool, edit func(*Deps)) error {
	t.Helper()
	tidyTestWrite(t, r.root+"/state/t1", "w:1 a-done\nw:9 other\nw:1 a field more\nw:2\tb\nw:6 c\n")
	tidyTestWrite(t, r.root+"/state/t2", "w:5 -\n")
	d := r.deps("")
	d.Closable = func() ([]Pane, error) { return pick, nil }
	if edit != nil {
		edit(&d)
	}
	return Panes(d, yes)
}

func TestPanesList(t *testing.T) {
	r := &tidyTestRun{root: t.TempDir()}
	tidyTestNoErr(t, r.panes(t, tidyTestPick, false, nil))
	tidyTestEqual(t, tidyTestPickList+"(swarm.sh tidy --yes closes them)\n", r.out.String())
	tidyTestEqual(t, 0, len(r.closed))

	r = &tidyTestRun{root: t.TempDir()}
	tidyTestNoErr(t, r.panes(t, tidyTestPick[3:], true, nil))
	tidyTestEqual(t, "  keep c (a live task)  [t1 w:6]\nno pane to close\n", r.out.String())

	r = &tidyTestRun{root: t.TempDir()}
	tidyTestNoErr(t, r.panes(t, nil, false, nil))
	tidyTestEqual(t, "no pane to close\n", r.out.String())
}

func TestPanesYes(t *testing.T) {
	r := &tidyTestRun{root: t.TempDir(), closeFail: map[string]bool{"w:2": true}}
	tidyTestNoErr(t, r.panes(t, tidyTestPick, true, nil))
	tidyTestEqual(t, tidyTestPickList+"could not close w:2 (b)\nclosed 2\n", r.out.String())
	tidyTestEqual(t, "w:1|a-done|a-done w:5|-|-", strings.Join(r.closed, " "), "the pane-closed calls")
	got, err := os.ReadFile(r.root + "/state/t1")
	tidyTestNoErr(t, err)
	tidyTestEqual(t, "w:9 other\nw:2\tb\nw:6 c\n", string(got), "every line of the closed pane goes, the rest stay")
	tidyTestExists(t, false, r.root+"/state/t2", "a record left empty is removed")
}

func TestPanesYesRefused(t *testing.T) {
	r := &tidyTestRun{root: t.TempDir()}
	read := false
	err := r.panes(t, tidyTestPick, true, func(d *Deps) {
		d.Me = ""
		d.Closable = func() ([]Pane, error) { read = true; return tidyTestPick, nil }
	})
	tidyTestErr(t, err, "tidy --yes: HERDR_PANE_ID is not set, so this pane could not be kept open")
	if read {
		t.Error("herdr's lists were read before the refusal")
	}
	tidyTestEqual(t, "", r.out.String())

	r = &tidyTestRun{root: t.TempDir()}
	err = r.panes(t, nil, false, func(d *Deps) {
		d.Closable = func() ([]Pane, error) { return nil, errors.New("tidy: herdr gave no agent list") }
	})
	tidyTestErr(t, err, "tidy: herdr gave no agent list")
}

func TestKBSize(t *testing.T) {
	for kb, want := range map[int64]string{
		0: "0 KB", 1023: "1023 KB", 1024: "1 MB", 1535: "1 MB", 1048575: "1023 MB",
		1048576: "1.0 GB", 1572864: "1.5 GB", 1625292: "1.5 GB", 1677722: "1.6 GB",
	} {
		tidyTestEqual(t, want, KBSize(kb), "kb_size", strconv.FormatInt(kb, 10))
	}
}

func tidyTestNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func tidyTestEqual[T comparable](t *testing.T, want, got T, what ...string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\ngot  %v\nwant %v", strings.Join(what, " "), got, want)
	}
}

func tidyTestErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Errorf("error %v; want %q", err, want)
	}
}

// tidyTestExists fails unless p's being there is want.
func tidyTestExists(t *testing.T, want bool, p string, what ...string) {
	t.Helper()
	if _, err := os.Stat(p); (err == nil) != want {
		t.Errorf("%s: %s there is %v; want %v", strings.Join(what, " "), p, err == nil, want)
	}
}

func tidyTestContains(t *testing.T, want bool, s, sub string, what ...string) {
	t.Helper()
	if strings.Contains(s, sub) != want {
		t.Errorf("%s: %q holding %q is %v; want %v", strings.Join(what, " "), s, sub, !want, want)
	}
}
