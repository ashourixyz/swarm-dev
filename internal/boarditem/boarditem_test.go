package boarditem

// The Go runs each case below over a fixture of its own: a project cloned from a local bare origin,
// its board in the repo (docs/) or outside it, and real git. Its output, the calls it made to the
// caller's steps and what git holds after are checked against testdata/recorded.json, which
// TestBoardItemRecord wrote from bash's finish_item and drop_story over the same fixtures, with the
// caller's steps stubbed as the doubles here act them.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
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
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// boardItemRecordFile holds what bash did in each case, recorded with -boarditem-record.
const boardItemRecordFile = "testdata/recorded.json"

// boardItemRecordFrom, when set, names the repo root of a tree whose bin/swarm.sh still has
// finish_item and drop_story: TestBoardItemRecord then runs them over each case's fixture and writes
// boardItemRecordFile. It is how that file was recorded while the bash was there.
var boardItemRecordFrom = flag.String("boarditem-record", "", "record "+boardItemRecordFile+" from this repo root's bin/swarm.sh")

// The fixture's names and bounds.
const (
	boardItemInRepo   = "docs"
	boardItemURL      = "https://github.com/o/r/pull/7"
	boardItemRootTag  = "<root>"
	boardItemBase     = "main"
	boardItemBound    = time.Minute
	boardItemBashWait = 2 * time.Minute
	boardItemGoBuild  = 5 * time.Minute
	boardItemLastLine = `main "$@"; exit`
)

// The board files the cases hold.
const (
	boardItemStory      = "---\nstatus: ready\nkind: code\nepic: e\n---\n# S\n"
	boardItemEscalated  = "---\nstatus: ready\nkind: lead\nescalated_from: code\nepic: e\n---\n# S\n"
	boardItemEpic       = "---\nstatus: active\n---\n# E\n"
	boardItemEpicOfH    = "---\nstatus: active\nhld: h\n---\n# E\n"
	boardItemEpicOther  = "---\nstatus: active\nhld: [other]\n---\n# E\n"
	boardItemHLD        = "---\nstatus: agreed\nplanned: [e-old]\n---\n# H\n"
	boardItemDraft      = "---\nstatus: draft\n---\n# H\n"
	boardItemSuperseded = "---\nstatus: superseded\nplanned: [e-old]\n---\n# H\n"
	boardItemUnplanned  = "---\nstatus: agreed\n---\n# H\n"
	boardItemOpenPR     = "finish: epic e still has an open story PR: https://github.com/o/r/pull/3"
)

// boardItemCase is one run of finish or drop, and the fixture it runs over.
type boardItemCase struct {
	name      string
	op        string // finish or drop
	slug      string
	reason    string
	outside   bool              // the board is outside the project's repo
	base      map[string]string // board files on origin's main, or on a board outside the repo
	local     map[string]string // board files written in the project and never pushed
	tree      bool              // an earlier run's board PR worktree, started from origin/main
	pushed    bool              // and its branch is on origin
	later     map[string]string // board files changed on origin's main after that start, then fetched; "" removes one
	openPRs   string            // finish_open_prs's refusal; "" passes
	lock      bool              // the board PR's start leaves its index locked, so git rm fails
	openFails bool              // the board PR's open fails
	fix       bool              // the fix-main story is one no build started
	repo      iface.Repo        // the git the Go runs; nil is the real one
}

var boardItemCases = []boardItemCase{
	{name: "finish a story on a board outside the repo", op: verbFinish, slug: "s", outside: true,
		base: map[string]string{"stories/s.md": boardItemStory}},
	{name: "finish an epic on a board outside the repo", op: verbFinish, slug: "e", outside: true,
		base: map[string]string{"epics/e.md": boardItemEpic}},
	{name: "an epic outside the repo with an open story PR", op: verbFinish, slug: "e", outside: true,
		base: map[string]string{"epics/e.md": boardItemEpic}, openPRs: boardItemOpenPR},
	{name: "finish a finished HLD on a board outside the repo", op: verbFinish, slug: "h", outside: true,
		base: map[string]string{"hld/h.md": boardItemHLD}},
	{name: "an HLD that is a draft", op: verbFinish, slug: "h", base: map[string]string{"hld/h.md": boardItemDraft}},
	{name: "an HLD that is superseded", op: verbFinish, slug: "h", base: map[string]string{"hld/h.md": boardItemSuperseded}},
	{name: "an HLD never planned", op: verbFinish, slug: "h", base: map[string]string{"hld/h.md": boardItemUnplanned}},
	{name: "an HLD with epics left", op: verbFinish, slug: "h",
		base: map[string]string{"hld/h.md": boardItemHLD, "epics/e.md": boardItemEpicOfH, "epics/f.md": boardItemEpicOther}},
	{name: "an earlier run's finish worktree unstarted", op: verbFinish, slug: "h", tree: true, pushed: true,
		base: map[string]string{"hld/h.md": boardItemDraft}},
	{name: "a file not on origin's base", op: verbFinish, slug: "s", local: map[string]string{"stories/s.md": boardItemStory}},
	{name: "an HLD gone from origin's base", op: verbFinish, slug: "h", tree: true, pushed: true,
		base: map[string]string{"hld/h.md": boardItemHLD}, later: map[string]string{"hld/h.md": ""}},
	{name: "an HLD unfinished on origin's base", op: verbFinish, slug: "h", tree: true,
		base:  map[string]string{"hld/h.md": boardItemHLD, "epics/f.md": boardItemEpicOther, "epics/README.md": boardItemEpicOfH},
		later: map[string]string{"epics/e.md": boardItemEpicOfH}},
	{name: "git rm failing", op: verbFinish, slug: "s", lock: true, base: map[string]string{"stories/s.md": boardItemStory}},
	{name: "Open failing", op: verbFinish, slug: "s", openFails: true, base: map[string]string{"stories/s.md": boardItemStory}},
	{name: "finish a story through a board PR", op: verbFinish, slug: "s", base: map[string]string{"stories/s.md": boardItemStory}},
	{name: "finish a finished HLD through a board PR", op: verbFinish, slug: "h",
		base: map[string]string{"hld/h.md": boardItemHLD, "epics/f.md": boardItemEpicOther, "epics/README.md": boardItemEpicOfH}},
	{name: "an earlier run's worktree goes on to its PR", op: verbFinish, slug: "s", tree: true,
		base: map[string]string{"stories/s.md": boardItemStory}},
	{name: "an epic in the repo with an open story PR", op: verbFinish, slug: "e",
		base: map[string]string{"epics/e.md": boardItemEpic}, openPRs: boardItemOpenPR},
	{name: "drop an escalated story", op: verbDrop, slug: "s", reason: "too big to build",
		base: map[string]string{"stories/s.md": boardItemEscalated}},
	{name: "drop a plain story refused", op: verbDrop, slug: "s", reason: "too big",
		base: map[string]string{"stories/s.md": boardItemStory}},
	{name: "drop an unbuilt fix-main story", op: verbDrop, slug: "fix-main-abc1234", reason: "a second fix", fix: true,
		base: map[string]string{"stories/fix-main-abc1234.md": boardItemStory}},
	{name: "drop with no reason", op: verbDrop, slug: "s", reason: " ", base: map[string]string{"stories/s.md": boardItemEscalated}},
}

// boardItemRun is what one case's run did: its exit, what it printed with the fixture's root as
// <root>, the caller's steps it called in order, and what git and the temp folder hold after.
type boardItemRun struct {
	Name   string   `json:"name"`
	RC     int      `json:"rc"`
	Stdout string   `json:"stdout"`
	Stderr string   `json:"stderr"`
	Calls  []string `json:"calls"`
	After  []string `json:"after"`
}

// boardItemRecorded is the recording: which bash made it, and each case's run.
type boardItemRecorded struct {
	Recorded string         `json:"recorded"`
	Cases    []boardItemRun `json:"cases"`
}

// boardItemFx is one case's fixture.
type boardItemFx struct {
	root, project, board, origin, tmp string
}

// boardItemGitEnv points git at a config of the test's own, with no system config and no GIT_ setting
// from the caller (a hook's GIT_DIR would reach the caller's repo), for the rest of t: the fixture's
// git, the git adapter the Go runs and the recording's bash all read the process's environment.
func boardItemGitEnv(t *testing.T) {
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
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	boardItemWrite(t, cfg, "[commit]\n\tgpgsign = false\n[tag]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n")
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": cfg, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
		"GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
}

// boardItemBuild makes c's fixture: origin.git, the project cloned from it with its config and, for a
// board in the repo, c.base pushed; an earlier run's worktree; c.later pushed from a second clone and
// fetched; then c.local written.
func boardItemBuild(t *testing.T, c boardItemCase) boardItemFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := boardItemFx{root: root, project: root + "/project", board: root + "/project/" + boardItemInRepo,
		origin: root + "/origin.git", tmp: root + "/tmp"}
	config := "board_dir = " + boardItemInRepo + "\n"
	if c.outside {
		f.board, config = root+"/board", "board_dir = "+root+"/board\n"
	}
	boardItemMkdir(t, f.tmp)
	boardItemGit(t, root, "init", "-q", "--bare", f.origin)
	boardItemGit(t, root, "init", "-q", f.project)
	boardItemWrite(t, f.project+"/.claude/swarm/config", config)
	boardItemFiles(t, f.board, c.base)
	boardItemGit(t, f.project, "add", "-A")
	boardItemGit(t, f.project, "commit", "-q", "-m", "base")
	boardItemGit(t, f.project, "remote", "add", "origin", f.origin)
	boardItemGit(t, f.project, "push", "-q", "-u", "origin", boardItemBase)
	name := boardPRBranch + c.op + "-" + c.slug
	if c.tree {
		wt := boardstate.WorktreeFor(f.project, boardPRTree+c.op+"-"+c.slug)
		boardItemGit(t, f.project, "worktree", "add", "-q", "-b", name, wt, originRef+boardItemBase)
		if c.pushed {
			boardItemGit(t, wt, "push", "-q", "origin", name)
		}
	}
	if c.later != nil {
		other := root + "/other"
		boardItemGit(t, root, "clone", "-q", f.origin, other)
		boardItemFiles(t, other+"/"+boardItemInRepo, c.later)
		boardItemGit(t, other, "add", "-A")
		boardItemGit(t, other, "commit", "-q", "-m", "later")
		boardItemGit(t, other, "push", "-q", "origin", boardItemBase)
		boardItemGit(t, f.project, "fetch", "-q", "origin")
	}
	boardItemFiles(t, f.board, c.local)
	return f
}

// boardItemFiles writes each file under dir, or removes it where its text is "".
func boardItemFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, text := range files {
		if text == "" {
			if err := os.Remove(dir + "/" + p); err != nil {
				t.Fatal(err)
			}
			continue
		}
		boardItemWrite(t, dir+"/"+p, text)
	}
}

// boardItemAfter is what the fixture holds once c ran: whether its board PR's worktree, its branch
// here and its branch on origin are there, what the worktree has staged, and how many body files are
// left in the temp folder.
func (f boardItemFx) boardItemAfter(t *testing.T, c boardItemCase) []string {
	t.Helper()
	name := c.op + "-" + c.slug
	wt := boardstate.WorktreeFor(f.project, boardPRTree+name)
	_, err := os.Lstat(wt)
	out := []string{
		"worktree: " + strconv.FormatBool(err == nil),
		"branch: " + strconv.FormatBool(boardItemGitOK(f.project, "show-ref", "--verify", "--quiet", headsRef+boardPRBranch+name)),
		"origin: " + strconv.FormatBool(boardItemGitOK(f.origin, "show-ref", "--verify", "--quiet", headsRef+boardPRBranch+name)),
	}
	if err == nil {
		out = append(out, "staged: "+strings.TrimSpace(boardItemGit(t, wt, "status", "--porcelain", "--untracked-files=no")))
	}
	bodies, err := filepath.Glob(f.tmp + "/" + bodyPrefix + c.op + ".*")
	if err != nil {
		t.Fatal(err)
	}
	return append(out, "bodies: "+strconv.Itoa(len(bodies)))
}

// boardItemBodyWhere is where a body file is, past its random part: its folder and its name up to its
// last dot, as mktemp's swarm-<verb>.XXXXXX and the Go's swarm-<verb>.<n> both give.
func boardItemBodyWhere(p string) string {
	dir, base := filepath.Split(p)
	if i := strings.LastIndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	return strings.TrimSuffix(dir, "/") + " " + base
}

// boardItemGo runs c through the Go over f, with each caller's step a double that acts as the bash
// stub does (boardItemStubs).
func boardItemGo(t *testing.T, f boardItemFx, c boardItemCase) boardItemRun {
	t.Helper()
	var out, errs bytes.Buffer
	var calls []string
	if c.repo == nil {
		c.repo = git.Repo{}
	}
	b := Board{
		Reader: frontmatter.Reader{Store: store.Files{}, Board: f.board, ProjectDir: f.project},
		InRepo: !c.outside, Repo: c.repo, Bound: boardItemBound, TmpDir: f.tmp, Out: &out, Err: &errs,
		DeleteItem: func(file string) (string, error) {
			calls = append(calls, "delete_item "+file)
			return "deleted: " + file, nil
		},
		Start: func(name string) (string, error) {
			calls = append(calls, "board_pr start "+name)
			wt := boardstate.WorktreeFor(f.project, boardPRTree+name)
			boardItemGit(t, f.project, "worktree", "add", "-q", "-b", boardPRBranch+name, wt, originRef+boardItemBase)
			if c.lock {
				boardItemWrite(t, strings.TrimSpace(boardItemGit(t, wt, "rev-parse", "--absolute-git-dir"))+"/index.lock", "")
			}
			return wt, nil
		},
		Open: func(name, title, body string) (string, error) {
			text, err := os.ReadFile(body)
			if err != nil {
				t.Errorf("Open: the body file %s cannot be read: %v", body, err)
			}
			calls = append(calls, "board_pr open "+name+" | "+title+" | "+strings.TrimRight(string(text), "\n")+" | "+boardItemBodyWhere(body))
			if c.openFails {
				return "", errors.New("board-pr: gh pr create failed for " + boardPRBranch + name)
			}
			return boardItemURL, nil
		},
		Base: func() (string, error) {
			calls = append(calls, "base_for")
			return boardItemBase, nil
		},
		OpenPRs: func(epic, stories string) error {
			call := "finish_open_prs " + epic
			if stories != "" {
				call += " " + stories
			}
			calls = append(calls, call)
			if c.openPRs != "" {
				return errors.New(c.openPRs)
			}
			return nil
		},
		FixUnbuilt: func(slug string) bool {
			calls = append(calls, "fix_unbuilt "+slug)
			return c.fix
		},
	}
	var err error
	if c.op == verbFinish {
		err = b.Finish(c.slug)
	} else {
		err = b.Drop(c.slug, c.reason)
	}
	rc := 0
	if err != nil {
		errs.WriteString(dieMark + err.Error() + "\n")
		rc = 1
	}
	return f.boardItemRun(t, c, rc, out.String(), errs.String(), calls)
}

// boardItemRun is c's run as the recording holds it, f's root written <root>.
func (f boardItemFx) boardItemRun(t *testing.T, c boardItemCase, rc int, stdout, stderr string, calls []string) boardItemRun {
	t.Helper()
	tag := func(s string) string { return strings.ReplaceAll(s, f.root, boardItemRootTag) }
	run := boardItemRun{Name: c.name, RC: rc, Stdout: tag(stdout), Stderr: tag(stderr), Calls: []string{}, After: f.boardItemAfter(t, c)}
	for _, call := range calls {
		run.Calls = append(run.Calls, tag(call))
	}
	return run
}

// TestBoardItem runs each case through the Go and checks it against what bash did in it. It goes red
// when the Go prints, calls or leaves behind anything bash did not: a die's text, a step called out of
// turn, a worktree or branch an unstart should have removed, or a body file left in the temp folder.
func TestBoardItem(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	rec := boardItemLoad(t)
	boardItemGitEnv(t)
	for i, c := range boardItemCases {
		t.Run(c.name, func(t *testing.T) {
			got := boardItemGo(t, boardItemBuild(t, c), c)
			want := rec.Cases[i]
			if got.RC != want.RC || got.Stdout != want.Stdout || got.Stderr != want.Stderr ||
				!slices.Equal(got.Calls, want.Calls) || !slices.Equal(got.After, want.After) {
				g, _ := json.MarshalIndent(got, "", " ")
				w, _ := json.MarshalIndent(want, "", " ")
				t.Errorf("the Go did\n%s\nbash did\n%s", g, w)
			}
		})
	}
}

// boardItemFailing is the real git, but for the one read whose arguments are args, which gives res and err.
type boardItemFailing struct {
	git.Repo
	args string
	res  iface.GitResult
	err  error
}

func (r boardItemFailing) Run(c iface.GitCall) (iface.GitResult, error) {
	if strings.Join(c.Args, " ") == r.args {
		return r.res, r.err
	}
	return r.Repo.Run(c)
}

// If a git read of the HLD or its epics on origin's base that failed, was cut short or could not start
// read as no epics, finish would open a PR that deletes an HLD with an epic still on the base: this goes
// red. Each refuses with its own line and opens no PR. A worktree this run started is gone after, and an
// earlier run's worktree and branch are left, since the read says nothing of its PR.
func TestHLDOnBaseUnread(t *testing.T) {
	boardItemGitEnv(t)
	c := boardItemCase{op: verbFinish, slug: "h", base: map[string]string{"hld/h.md": boardItemHLD, "epics/f.md": boardItemEpicOther}}
	const (
		hldThere  = "ls-tree --name-only origin/main -- docs/hld/h.md"
		hldShow   = "show origin/main:docs/hld/h.md"
		epicsList = "ls-tree --name-only origin/main -- docs/epics/"
		epicShow  = "show origin/main:docs/epics/f.md"
	)
	exit128 := iface.GitResult{Code: 128}
	for _, tc := range []struct {
		name string
		fail boardItemFailing
		tree bool // an earlier run's worktree and pushed branch are there
	}{
		{"the HLD's ls-tree fails", boardItemFailing{args: hldThere, res: exit128}, false},
		{"the HLD's ls-tree fails after an earlier run", boardItemFailing{args: hldThere, res: exit128}, true},
		{"the HLD's show fails", boardItemFailing{args: hldShow, res: exit128}, false},
		{"the epics' ls-tree fails", boardItemFailing{args: epicsList, res: exit128}, false},
		{"the epics' ls-tree is cut short", boardItemFailing{args: epicsList, res: iface.GitResult{TimedOut: true}}, false},
		{"the epics' ls-tree cannot start", boardItemFailing{args: epicsList, err: errors.New("no git")}, false},
		{"an epic's show fails", boardItemFailing{args: epicShow, res: exit128}, false},
		{"an epic's show is cut short after an earlier run", boardItemFailing{args: epicShow, res: iface.GitResult{TimedOut: true}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := c
			c.repo, c.tree, c.pushed = tc.fail, tc.tree, tc.tree
			got := boardItemGo(t, boardItemBuild(t, c), c)
			want := "swarm: finish: cannot tell whether the HLD h is finished on origin/main, so it stays: git " + tc.fail.args + " failed or timed out\n"
			if got.RC != 1 || got.Stdout != "" || got.Stderr != want {
				t.Errorf("exit %d, stdout %q, stderr %q; want 1, none and %q", got.RC, got.Stdout, got.Stderr, want)
			}
			if slices.ContainsFunc(got.Calls, func(s string) bool { return strings.HasPrefix(s, "board_pr open") }) {
				t.Errorf("calls %q; want no board PR opened", got.Calls)
			}
			kept := strconv.FormatBool(tc.tree)
			if after := got.After[:3]; !slices.Equal(after, []string{"worktree: " + kept, "branch: " + kept, "origin: " + kept}) {
				t.Errorf("after: %q; want each %s", after, kept)
			}
		})
	}
}

// boardItemBounds is the real git, keeping each call's first word and failing the test on one whose bound
// is not the Board's.
type boardItemBounds struct {
	git.Repo
	t   *testing.T
	ran map[string]bool
}

func (r boardItemBounds) Run(c iface.GitCall) (iface.GitResult, error) {
	r.ran[c.Args[0]] = true
	if c.Bound != boardItemBound {
		r.t.Errorf("git %q has the bound %s; want %s", c.Args, c.Bound, boardItemBound)
	}
	return r.Repo.Run(c)
}

// If a git call of a finish or a drop runs with no bound, or with one of its own, a git that hangs holds
// the command: this goes red. The runs between them make every git call the rules have.
func TestEachGitCallIsBounded(t *testing.T) {
	boardItemGitEnv(t)
	repo := boardItemBounds{t: t, ran: map[string]bool{}}
	for _, c := range []boardItemCase{
		{name: "finish an HLD", op: verbFinish, slug: "h", base: map[string]string{"hld/h.md": boardItemHLD, "epics/f.md": boardItemEpicOther}},
		{name: "finish unstarts an earlier run", op: verbFinish, slug: "h", tree: true, pushed: true, base: map[string]string{"hld/h.md": boardItemDraft}},
		{name: "drop whose PR does not open", op: verbDrop, slug: "s", reason: "too big", openFails: true, base: map[string]string{"stories/s.md": boardItemEscalated}},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.repo = repo
			boardItemGo(t, boardItemBuild(t, c), c)
		})
	}
	for _, word := range []string{"ls-tree", "show", "rm", "worktree", "branch", "ls-remote", "push"} {
		if !repo.ran[word] {
			t.Errorf("no run made a git %s; want one, so its bound is checked", word)
		}
	}
}

// If an epic file that cannot be read counted as no epic of the HLD's, finish would take an HLD with
// epics left off a board outside the repo at once: this goes red. A folder by an epic's name is one.
func TestFinishHLDEpicUnread(t *testing.T) {
	boardItemGitEnv(t)
	c := boardItemCase{op: verbFinish, slug: "h", outside: true, base: map[string]string{"hld/h.md": boardItemHLD}}
	f := boardItemBuild(t, c)
	boardItemMkdir(t, f.board+"/epics/e.md")
	got := boardItemGo(t, f, c)
	want := "swarm: finish: cannot tell whether the HLD h still has epics on the board, so it stays: "
	if got.RC != 1 || !strings.HasPrefix(got.Stderr, want) || len(got.Calls) != 0 {
		t.Errorf("exit %d, stderr %q, calls %q; want 1, %q and no delete", got.RC, got.Stderr, got.Calls, want)
	}
}

// boardItemLoad reads the recording, failing when it lacks a case above or holds one they no longer
// have.
func boardItemLoad(t *testing.T) boardItemRecorded {
	t.Helper()
	data, err := os.ReadFile(boardItemRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec boardItemRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, c := range boardItemCases {
		want = append(want, c.name)
	}
	for _, c := range rec.Cases {
		got = append(got, c.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s holds cases %q; want %q: record it again", boardItemRecordFile, got, want)
	}
	return rec
}

// boardItemStubs stands in for the caller's steps in bash, as boardItemGo's doubles act them: each
// logs its call to FX_CALLS, base_for gives main, board_pr start adds the worktree from origin/main
// (locking its index under FX_LOCK) and open gives a PR URL or fails under FX_OPEN_FAILS, and
// finish_open_prs refuses with FX_OPEN_PRS. fix_main_wrote logs the one fix_unbuilt call and says yes
// under FX_FIX; fix_unstarted then says yes. Then it runs its arguments, under the set -e of main's
// dispatch.
const boardItemStubs = `source "$1" || exit 9
shift
base_for() { echo base_for >> "${FX_CALLS}"; echo main; }
delete_item() { echo "delete_item $1" >> "${FX_CALLS}"; echo "deleted: $1"; }
finish_open_prs() {
  echo "finish_open_prs $*" >> "${FX_CALLS}"
  [[ -z "${FX_OPEN_PRS:-}" ]] || { echo "swarm: ${FX_OPEN_PRS}" >&2; return 1; }
}
fix_main_wrote() { echo "fix_unbuilt $1" >> "${FX_CALLS}"; [[ -n "${FX_FIX:-}" ]]; }
fix_unstarted() { return 0; }
board_pr() {
  local wt b
  case "$1" in
    start)
      echo "board_pr start $2" >> "${FX_CALLS}"
      wt="$(worktree_for "${PROJECT_DIR}" "_board-$2")"
      git -C "${PROJECT_DIR}" worktree add -q -b "board/$2" "${wt}" origin/main >&2 || return 1
      [[ -z "${FX_LOCK:-}" ]] || : > "$(git -C "${wt}" rev-parse --absolute-git-dir)/index.lock"
      echo "${wt}" ;;
    open)
      b="${4##*/}"
      echo "board_pr open $2 | $3 | $(cat "$4") | ${4%/*} ${b%.*}" >> "${FX_CALLS}"
      [[ -z "${FX_OPEN_FAILS:-}" ]] || { echo "swarm: board-pr: gh pr create failed for board/$2" >&2; return 1; }
      echo "` + boardItemURL + `" ;;
  esac
}
set -e
"$@"`

// TestBoardItemRecord records boardItemRecordFile from the bash at -boarditem-record: each case's
// fixture, built as TestBoardItem builds it, with bash's finish_item or drop_story run over it in a
// bash of its own, with boardItemStubs for the caller's steps.
func TestBoardItemRecord(t *testing.T) {
	if *boardItemRecordFrom == "" {
		t.Skip("set -boarditem-record <repo root> to record " + boardItemRecordFile)
	}
	from, err := filepath.Abs(*boardItemRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	boardItemGitEnv(t)
	tmp := t.TempDir()
	bin := boardItemBinary(t, from, tmp)
	loader := boardItemLoader(t, from, tmp+"/loader")
	rec := boardItemRecorded{}
	for _, c := range boardItemCases {
		f := boardItemBuild(t, c)
		rec.Cases = append(rec.Cases, f.boardItemBash(t, c, loader, bin))
	}
	ctx, cancel := context.WithTimeout(context.Background(), boardItemBashWait)
	defer cancel()
	version, _ := exec.CommandContext(ctx, "bash", "-c", `echo "${BASH_VERSION}"`).Output()
	rec.Recorded = "bash " + strings.TrimSpace(string(version)) + "'s finish_item and drop_story from bin/swarm.sh, with TestBoardItemRecord's stubs for the caller's steps"
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	boardItemWrite(t, boardItemRecordFile, string(out)+"\n")
}

// boardItemBash runs c's bash function over f and gives its run.
func (f boardItemFx) boardItemBash(t *testing.T, c boardItemCase, loader, bin string) boardItemRun {
	t.Helper()
	calls := f.root + "/calls"
	boardItemWrite(t, calls, "")
	args := []string{"-c", boardItemStubs, "_", loader, "finish_item", c.slug}
	if c.op == verbDrop {
		args = []string{"-c", boardItemStubs, "_", loader, "drop_story", c.slug, c.reason}
	}
	ctx, cancel := context.WithTimeout(context.Background(), boardItemBashWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", args...)
	cmd.Dir = f.project
	cmd.Env = append(boardItemBashEnv(), "SWARM_PROJECT="+f.project, "SWARMDEV_BIN="+bin, "TMPDIR="+f.tmp, "FX_CALLS="+calls)
	for k, on := range map[string]bool{"FX_LOCK": c.lock, "FX_OPEN_FAILS": c.openFails, "FX_FIX": c.fix} {
		if on {
			cmd.Env = append(cmd.Env, k+"=1")
		}
	}
	if c.openPRs != "" {
		cmd.Env = append(cmd.Env, "FX_OPEN_PRS="+c.openPRs)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	rc := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("%s: bash: %v", c.name, err)
		}
		rc = exit.ExitCode()
	}
	text, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	if s := strings.TrimSuffix(string(text), "\n"); s != "" {
		lines = strings.Split(s, "\n")
	}
	return f.boardItemRun(t, c, rc, stdout.String(), stderr.String(), lines)
}

// boardItemBashEnv is the test's environment without any SWARM_, SWARMDEV_ or HERDR_ setting, so the
// bash reaches only the fixture's project.
func boardItemBashEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SWARM_") && !strings.HasPrefix(kv, "SWARMDEV_") && !strings.HasPrefix(kv, "HERDR_") {
			env = append(env, kv)
		}
	}
	return env
}

// boardItemBinary is a swarm binary for bash's helpers to run: SWARMDEV_BIN when set, else one built
// from the tree at from into dir.
func boardItemBinary(t *testing.T, from, dir string) string {
	t.Helper()
	if p := os.Getenv("SWARMDEV_BIN"); p != "" {
		return p
	}
	ctx, cancel := context.WithTimeout(context.Background(), boardItemGoBuild)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", dir+"/swarm", "./cmd/swarm")
	cmd.Dir = from
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	return dir + "/swarm"
}

// boardItemLoader writes from's bin/swarm.sh less its last line to dir/bin/swarm.sh, beside copies of
// the bin/ folders it sources and reads, and gives its path.
func boardItemLoader(t *testing.T, from, dir string) string {
	t.Helper()
	src, err := os.ReadFile(from + "/bin/swarm.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.TrimSuffix(string(src), "\n")
	cut := strings.LastIndexByte(text, '\n')
	if text[cut+1:] != boardItemLastLine {
		t.Fatalf("bin/swarm.sh no longer ends in %s, so the loader cannot cut it", boardItemLastLine)
	}
	boardItemWrite(t, dir+"/bin/swarm.sh", text[:cut+1])
	for _, d := range []string{"lib", "settings", "readonly", "ported"} {
		entries, err := os.ReadDir(from + "/bin/" + d)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !e.Type().IsRegular() {
				continue
			}
			b, err := os.ReadFile(from + "/bin/" + d + "/" + e.Name())
			if err != nil {
				t.Fatal(err)
			}
			boardItemWrite(t, dir+"/bin/"+d+"/"+e.Name(), string(b))
		}
	}
	return dir + "/bin/swarm.sh"
}

// boardItemGit runs git -C dir args and gives its stdout, failing the test when git fails.
func boardItemGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git -C %s %s: %v\n%s", dir, strings.Join(args, " "), err, out)
	}
	return string(out)
}

// boardItemGitOK reports whether git -C dir args exits 0.
func boardItemGitOK(dir string, args ...string) bool {
	return exec.Command("git", append([]string{"-C", dir}, args...)...).Run() == nil
}

func boardItemWrite(t *testing.T, p, text string) {
	t.Helper()
	boardItemMkdir(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func boardItemMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
}
