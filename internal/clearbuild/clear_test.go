package clearbuild

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fixtures a case clears, each under a new temp root on real git, as the recording built them:
//
//	clearPushed:     origin.git; src on main with story/s checked out in the worktree wt, which has a
//	                 commit of its own, pushed to origin
//	clearUnpushed:   clearPushed's, with story/s never pushed
//	clearCheckedOut: story/s checked out in src itself (so branch -D fails), pushed to an origin that
//	                 denies deletes (so push --delete fails), and wt a plain folder (so worktree remove
//	                 fails)
//	clearNoRepo:     src and wt plain folders, so every git step fails
const (
	clearPushed = iota
	clearUnpushed
	clearCheckedOut
	clearNoRepo
)

// clearSlug is each case's story, and clearWhy its <why>.
const (
	clearSlug = "s"
	clearWhy  = "attempt 1 at s failed"
)

// clearPRList is failed_build's list in most cases: two OPEN PRs, the second with no head, and a
// MERGED and a CLOSED one, which Clear must leave alone.
const clearPRList = `[{"number":1,"state":"OPEN","url":"https://github.com/o/r/pull/1","headRefOid":"HEAD1"},` +
	`{"number":2,"state":"OPEN","url":"https://github.com/o/r/pull/2"},` +
	`{"number":3,"state":"MERGED","url":"https://github.com/o/r/pull/3","headRefOid":"HEAD3"},` +
	`{"number":4,"state":"CLOSED","url":"https://github.com/o/r/pull/4","headRefOid":"HEAD4"}]`

// clearPROne is a list of PR 1 alone.
const clearPROne = `[{"number":1,"state":"OPEN","url":"https://github.com/o/r/pull/1","headRefOid":"HEAD1"}]`

// The PRs gh is asked to close, and what is left after a clear: the worktree, story/s in src and
// story/s on origin.
const (
	clearPR1          = "https://github.com/o/r/pull/1"
	clearPR2          = "https://github.com/o/r/pull/2"
	clearLeftWorktree = "worktree"
	clearLeftBranch   = "branch"
	clearLeftOrigin   = "origin branch"
)

// Each dropped: line a clear of clearPushed with Drop prints, {T} for the temp root and {sha} for
// story/s's head. <sha> is bash's own text for a PR with no head.
const (
	clearDropWorktree = "dropped: the worktree {T}/wt\n"
	clearDropBranch   = "dropped: story/s in {T}/src, head {sha}\n"
	clearDropPR1      = "dropped: https://github.com/o/r/pull/1, closed unmerged, head HEAD1 (git push origin HEAD1:refs/heads/story/s and reopen it to restore)\n"
	clearDropPR2      = "dropped: https://github.com/o/r/pull/2, closed unmerged, head unknown (git push origin <sha>:refs/heads/story/s and reopen it to restore)\n"
	clearDropOrigin   = "dropped: story/s on origin, head {sha}\n"
)

// The lines a failed step prints on stderr.
const (
	clearNoRemove  = "swarm: s: could not remove {T}/wt\n"
	clearNoPrune   = "swarm: s: could not prune {T}/src's worktrees\n"
	clearNoBranch  = "swarm: s: could not delete story/s in {T}/src\n"
	clearNoOrigin  = "swarm: s: could not delete story/s on origin\n"
	clearNoClose   = "swarm: s: gh could not close https://github.com/o/r/pull/1\n"
	clearNoRepoGit = "fatal: not a git repository (or any of the parent directories): .git\n"
)

// What gh does in a case: close the PR, fail as the recording's stub did, or run past its bound.
var (
	clearGHClosed = iface.GhResult{Stdout: []byte("closed\n")}
	clearGHFails  = iface.GhResult{Stderr: []byte("gh: boom\n"), Exit: 1}
	clearGHCut    = iface.GhResult{Exit: -1, CutShort: true}
)

// clearHeld is a held child's front matter, and clearHeldState its state file once Clear took the
// hold off: held_by: and prs: in one Set, kept: in another.
const (
	clearHeld      = "status: blocked\nheld_by: parent\nprs: https://github.com/o/r/pull/1\nkept: yes"
	clearHeldState = "held_by:\nheld_by@base: parent\nprs:\nprs@base: https://github.com/o/r/pull/1\nkept:\nkept@base: yes\n"
)

// clearCase is one clear_build: its fixture, story front matter, list, Drop, what gh does and which
// git step is cut at its bound (clearStep's name, "" for none); then what it printed (out and err,
// normalized), the PRs gh was asked to close, what is left, how many Sets took the item's lock and the
// state file after.
type clearCase struct {
	name     string
	fixture  int
	fm       string
	prs      string
	drop     bool
	gh       iface.GhResult
	cut      string
	out, err string
	closed   []string
	left     []string
	sets     int
	state    string
}

// clearCases' out and err, but the cuts', are what bash's clear_build printed over the same fixture
// (bin/lib/lifecycle.sh at 2b2251a4, sourced with stubs for repo_dir, worktree_for and state_set, and
// a gh on PATH that logs its call and prints closed, or gh: boom on stderr and exits 1). A cut prints
// what bash printed with a git on PATH that failed that step, but for rev-parse and ls-remote, whose
// failure bash reads as no branch: their cut says the branch is kept. If a MERGED or CLOSED PR were
// closed, origin's branch deleted when ls-remote did not find it, a dropped: line printed without
// Drop, a step's failure stopped the rest, or held_by: and prs: were cleared in two Sets, a case goes
// red.
var clearCases = []clearCase{
	{name: "a clear with drop prints every dropped: line", fixture: clearPushed, prs: clearPRList, drop: true, gh: clearGHClosed,
		out:    clearDropWorktree + clearDropBranch + clearDropPR1 + clearDropPR2 + clearDropOrigin,
		closed: []string{clearPR1, clearPR2}},
	{name: "a clear without drop prints nothing", fixture: clearPushed, prs: clearPRList, gh: clearGHClosed,
		closed: []string{clearPR1, clearPR2}},
	{name: "origin's branch is left alone when ls-remote does not find it", fixture: clearUnpushed, prs: clearPRList, drop: true, gh: clearGHClosed,
		out:    clearDropWorktree + clearDropBranch + clearDropPR1 + clearDropPR2,
		closed: []string{clearPR1, clearPR2}},
	{name: "each step fails on stderr while the rest run", fixture: clearCheckedOut, prs: clearPROne, drop: true, gh: clearGHFails,
		err: "fatal: '{T}/wt' is not a working tree\n" + clearNoRemove +
			"error: cannot delete branch 'story/s' used by worktree at '{T}/src'\n" + clearNoBranch +
			"gh: boom\n" + clearNoClose +
			"remote: error: denying ref deletion for refs/heads/story/s        \n" +
			"To {T}/origin.git\n ! [remote rejected] story/s (deletion prohibited)\n" +
			"error: failed to push some refs to '{T}/origin.git'\n" + clearNoOrigin,
		closed: []string{clearPR1}, left: []string{clearLeftWorktree, clearLeftBranch, clearLeftOrigin}},
	{name: "a src that is no repo fails each git step, rev-parse's stderr kept and ls-remote's dropped", fixture: clearNoRepo, drop: true, gh: clearGHClosed,
		err:  clearNoRepoGit + clearNoRemove + clearNoRepoGit + clearNoPrune + clearNoRepoGit,
		left: []string{clearLeftWorktree}},
	{name: "a held child loses its hold, and kept: goes in a Set of its own", fixture: clearPushed, fm: clearHeld, prs: clearPRList, gh: clearGHClosed,
		closed: []string{clearPR1, clearPR2}, sets: 2, state: clearHeldState},
	{name: "worktree remove cut at its bound", fixture: clearPushed, prs: clearPRList, drop: true, gh: clearGHClosed, cut: "worktree-remove",
		out:    clearDropPR1 + clearDropPR2 + clearDropOrigin,
		err:    clearNoRemove + "error: cannot delete branch 'story/s' used by worktree at '{T}/wt'\n" + clearNoBranch,
		closed: []string{clearPR1, clearPR2}, left: []string{clearLeftWorktree, clearLeftBranch}},
	{name: "worktree prune cut at its bound", fixture: clearPushed, prs: clearPRList, drop: true, gh: clearGHClosed, cut: "worktree-prune",
		out:    clearDropWorktree + clearDropBranch + clearDropPR1 + clearDropPR2 + clearDropOrigin,
		err:    clearNoPrune,
		closed: []string{clearPR1, clearPR2}},
	{name: "rev-parse cut at its bound keeps the branch and says so", fixture: clearPushed, prs: clearPRList, drop: true, gh: clearGHClosed, cut: "rev-parse",
		out:    clearDropWorktree + clearDropPR1 + clearDropPR2 + clearDropOrigin,
		err:    clearNoBranch,
		closed: []string{clearPR1, clearPR2}, left: []string{clearLeftBranch}},
	{name: "branch -D cut at its bound", fixture: clearPushed, prs: clearPRList, drop: true, gh: clearGHClosed, cut: "branch",
		out:    clearDropWorktree + clearDropPR1 + clearDropPR2 + clearDropOrigin,
		err:    clearNoBranch,
		closed: []string{clearPR1, clearPR2}, left: []string{clearLeftBranch}},
	{name: "ls-remote cut at its bound keeps origin's branch and says so", fixture: clearPushed, prs: clearPRList, drop: true, gh: clearGHClosed, cut: "ls-remote",
		out:    clearDropWorktree + clearDropBranch + clearDropPR1 + clearDropPR2,
		err:    clearNoOrigin,
		closed: []string{clearPR1, clearPR2}, left: []string{clearLeftOrigin}},
	{name: "push --delete cut at its bound", fixture: clearPushed, prs: clearPRList, drop: true, gh: clearGHClosed, cut: "push",
		out:    clearDropWorktree + clearDropBranch + clearDropPR1 + clearDropPR2,
		err:    clearNoOrigin,
		closed: []string{clearPR1, clearPR2}, left: []string{clearLeftOrigin}},
	{name: "a gh close cut at its bound is a close that failed", fixture: clearPushed, prs: clearPROne, drop: true, gh: clearGHCut,
		out:    clearDropWorktree + clearDropBranch + clearDropOrigin,
		err:    clearNoClose,
		closed: []string{clearPR1}},
	{name: "a list that is not JSON closes no PR and says so", fixture: clearPushed, prs: "{", drop: true, gh: clearGHClosed,
		out: clearDropWorktree + clearDropBranch + clearDropOrigin,
		err: "swarm: s: could not read the PR list, so no PR was closed: unexpected end of JSON input\n"},
}

func TestClear(t *testing.T) {
	for _, tc := range clearCases {
		t.Run(tc.name, func(t *testing.T) {
			p := clearFixture(t, tc.fixture, tc.fm)
			repo := &clearCutRepo{Repo: git.Repo{}, cut: tc.cut}
			host := &clearHost{res: tc.gh}
			sets := 0
			lock := func(string, time.Duration) (func() error, error) {
				sets++
				return func() error { return nil }, nil
			}
			var out, errs strings.Builder
			d := Deps{
				Repo: repo, Host: host, Out: &out, Err: &errs,
				Writer: frontmatter.Writer{Reader: frontmatter.Reader{Store: store.Files{}, Board: p.board, ProjectDir: p.project}, Lock: lock},
			}
			b := Build{Slug: clearSlug, Why: clearWhy, PRs: tc.prs, Src: p.src, Worktree: p.wt, Drop: tc.drop}
			if err := Clear(d, b); err != nil {
				t.Fatalf("Clear: %v", err)
			}
			if got := p.norm(out.String()); got != tc.out {
				t.Errorf("stdout:\n%s\nwant:\n%s", got, tc.out)
			}
			if got := p.norm(errs.String()); got != tc.err {
				t.Errorf("stderr:\n%s\nwant:\n%s", got, tc.err)
			}
			var closed []string
			for _, c := range host.calls {
				closed = append(closed, c[2])
				want := []string{"pr", "close", c[2], "--comment", "swarm.sh close: " + clearWhy + ", so this PR is closed unmerged and the next build starts fresh."}
				if !slices.Equal(c, want) {
					t.Errorf("gh %q, want %q", c, want)
				}
			}
			if !slices.Equal(closed, tc.closed) {
				t.Errorf("gh closed %q, want %q", closed, tc.closed)
			}
			if host.unbound != "" {
				t.Errorf("gh ran %s", host.unbound)
			}
			for _, bound := range repo.bounds {
				if bound != ClearGitSeconds*time.Second {
					t.Errorf("a git run's bound is %v, want %ds", bound, ClearGitSeconds)
				}
			}
			if got := p.left(t); !slices.Equal(got, tc.left) {
				t.Errorf("left %q, want %q", got, tc.left)
			}
			if sets != tc.sets {
				t.Errorf("%d Sets took the item's lock, want %d", sets, tc.sets)
			}
			if got := p.state(t); got != tc.state {
				t.Errorf("state file:\n%s\nwant:\n%s", got, tc.state)
			}
		})
	}
}

// clearPaths are one fixture's folders and story/s's head ("" with no repo).
type clearPaths struct {
	root, src, wt, origin, board, project, sha string
}

// clearFixture builds kind's fixture under a new temp root, with git's config and identity pinned and
// the story's file on the board holding fm (status: ready when empty).
func clearFixture(t *testing.T, kind int, fm string) clearPaths {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CEILING_DIRECTORIES": root,
		"GIT_AUTHOR_NAME": "A", "GIT_AUTHOR_EMAIL": "a@example.com",
		"GIT_COMMITTER_NAME": "C", "GIT_COMMITTER_EMAIL": "c@example.com",
	} {
		t.Setenv(k, v)
	}
	p := clearPaths{root: root, src: root + "/src", wt: root + "/wt", origin: root + "/origin.git",
		project: root + "/proj", board: root + "/proj/docs"}
	if fm == "" {
		fm = "status: ready"
	}
	clearWrite(t, p.board+clearStories+clearSlug+clearItem, "---\n"+fm+"\n---\n\n# s\n")
	if kind == clearNoRepo {
		clearMkdir(t, p.src)
		clearMkdir(t, p.wt)
		return p
	}
	clearGit(t, root, "init", "-q", "--bare", p.origin)
	clearGit(t, root, "init", "-q", "-b", "main", p.src)
	clearGit(t, p.src, "commit", "-q", "--allow-empty", "-m", "base")
	clearGit(t, p.src, "remote", "add", "origin", p.origin)
	clearGit(t, p.src, "push", "-q", "origin", "main")
	if kind == clearCheckedOut {
		clearGit(t, p.src, "checkout", "-q", "-b", "story/s")
		clearGit(t, p.src, "commit", "-q", "--allow-empty", "-m", "work")
		clearGit(t, p.src, "push", "-q", "origin", "story/s")
		clearGit(t, p.origin, "config", "receive.denyDeletes", "true")
		clearMkdir(t, p.wt)
	} else {
		clearGit(t, p.src, "worktree", "add", "-q", "-b", "story/s", p.wt)
		clearGit(t, p.wt, "commit", "-q", "--allow-empty", "-m", "work")
		if kind == clearPushed {
			clearGit(t, p.wt, "push", "-q", "origin", "story/s")
		}
	}
	p.sha = strings.TrimSpace(clearGit(t, p.src, "rev-parse", "refs/heads/story/s"))
	return p
}

// norm is s with the temp root as {T} and story/s's head as {sha}.
func (p clearPaths) norm(s string) string {
	s = strings.ReplaceAll(s, p.root, "{T}")
	if p.sha != "" {
		s = strings.ReplaceAll(s, p.sha, "{sha}")
	}
	return s
}

// left is what the clear left: the worktree, story/s in src and story/s on origin, in that order.
func (p clearPaths) left(t *testing.T) []string {
	t.Helper()
	var left []string
	if _, err := os.Stat(p.wt); err == nil {
		left = append(left, clearLeftWorktree)
	}
	if clearHas(p.src, "story/s") {
		left = append(left, clearLeftBranch)
	}
	if clearHas(p.origin, "story/s") {
		left = append(left, clearLeftOrigin)
	}
	return left
}

// state is the story's state file, "" when there is none.
func (p clearPaths) state(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(p.project + "/.swarm/board-state/stories/" + clearSlug)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// clearHas reports whether the repo at dir has the branch.
func clearHas(dir, branch string) bool {
	if _, err := os.Stat(dir); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), clearGitBound)
	defer cancel()
	return exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "-q", "--verify", clearHeads+branch).Run() == nil
}

// clearGitBound bounds each git the test runs itself.
const clearGitBound = 30 * time.Second

// clearGit runs git -C dir args, failing the test when it fails, and gives its stdout.
func clearGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), clearGitBound)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// clearWrite writes text to path, making its folder.
func clearWrite(t *testing.T, path, text string) {
	t.Helper()
	clearMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// clearMkdir makes dir and its parents.
func clearMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

// clearCutRepo is real git, but a run of the step cut names gives what a run cut at its bound gives,
// without running. It keeps each run's bound.
type clearCutRepo struct {
	iface.Repo
	cut    string
	bounds []time.Duration
}

func (r *clearCutRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.bounds = append(r.bounds, call.Bound)
	if clearStep(call.Args) == r.cut {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	return r.Repo.Run(call)
}

// clearStep names a git run by its subcommand, worktree's by its own too (worktree-remove).
func clearStep(args []string) string {
	if args[0] == "worktree" {
		return "worktree-" + args[1]
	}
	return args[0]
}

// clearHost is gh: each run gives res, and its args are kept. unbound says how a run was not bound
// as Clear must bind it: with no deadline, or one past ClearGHSeconds.
type clearHost struct {
	res     iface.GhResult
	calls   [][]string
	unbound string
}

func (h *clearHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, args)
	deadline, ok := ctx.Deadline()
	switch {
	case !ok:
		h.unbound = "with no deadline"
	case time.Until(deadline) > ClearGHSeconds*time.Second:
		h.unbound = "with a deadline past ClearGHSeconds"
	}
	return h.res
}
