package oldbuild

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// oldbuildNameMax is bin/swarm.sh's AGENT_NAME_MAX.
const oldbuildNameMax = 32

// oldbuildFail is a herdr list that fails.
const oldbuildFail = "fail"

// herdr's lists when a case gives none: no agent, no pane.
const (
	oldbuildNoAgents = `{"result":{"agents":[]}}`
	oldbuildNoPanes  = `{"result":{"panes":[]}}`
)

// oldbuildPR is the PR gh lists in the cases that have one.
const oldbuildPR = "https://github.com/o/r/pull/7"

// The lines Clear gives, {T} for the temp root.
const (
	oldbuildCleared       = "s: cleared its old build (its worktree {T}/src-wt/s and its branch story/s): nothing uncommitted, every commit on origin, no open PR; starting it afresh"
	oldbuildClearedLink   = "s: cleared its old build (its worktree {T}/link/src-wt/s and its branch story/s): nothing uncommitted, every commit on origin, no open PR; starting it afresh"
	oldbuildClearedBranch = "s: cleared its old build (its branch story/s): nothing uncommitted, every commit on origin, no open PR; starting it afresh"
	oldbuildClearedNone   = "s: cleared its old build (none here, only origin/story/s): nothing uncommitted, every commit on origin, no open PR; starting it afresh"
	oldbuildUntracked     = "s: could not remove its old worktree {T}/src-wt/s: fatal: '{T}/src-wt/s' contains modified or untracked files, use --force to delete it; nothing was started"
)

// oldbuildCase is one old build: what mod does to the pushed fixture, herdr's agent and pane lists
// ("" for none, oldbuildFail for a herdr that fails), what gh gives, and which git run is cut at its
// bound (its first two arguments, "" for none). Then the phrase Why gives, and what Clear gives after
// it: its line, or its refusal. {T} is the temp root and {sha} story/s's tip, cut to 7.
type oldbuildCase struct {
	name          string
	mod           func(t *testing.T, f *oldbuildFix)
	agents, panes string
	gh            iface.GhResult
	cut           string
	why           string
	clear, refuse string
}

// oldbuildCases' why, clear and refuse are what bash's old_build_hold and clear_old_build printed over
// the same fixtures (bin/lib/build.sh at 72397d14, the two functions sourced with bin/swarm.sh's
// worktree_for, agent_name, json and AGENT_NAME_MAX, list_field running the binary's _agent-field of then, and
// a herdr and gh on PATH that print the case's lists, or exit 1), die's "swarm: " left off. The cases
// marked Go's own have no bash run: bash bounded nothing, and read an agent list that is not one as no
// agent.
var oldbuildCases = []oldbuildCase{
	{name: "nothing holds a clean build pushed to its story branch alone", clear: oldbuildCleared},
	{name: "herdr gives no agent list", agents: oldbuildFail,
		why: "herdr gave no agent list, so whether its builder still runs is unknown", clear: oldbuildCleared},
	{name: "an agent list that is not one keeps it (Go's own)", agents: "{",
		why: "herdr gave no agent list, so whether its builder still runs is unknown", clear: oldbuildCleared},
	{name: "herdr lists the builder", agents: `{"result":{"agents":[{"name":"s","pane_id":"%1"}]}}`,
		why: "agent s is still in herdr (swarm.sh close s once it is done)", clear: oldbuildCleared},
	{name: "herdr lists the review agent", agents: `{"result":{"agents":[{"name":"review-s","pane_id":"%2"}]}}`,
		why: "agent review-s is still in herdr (swarm.sh close review-s once it is done)", clear: oldbuildCleared},
	{name: "herdr gives no pane list", panes: oldbuildFail,
		why: "herdr gave no pane list, so whether a pane is open in {T}/src-wt/s is unknown", clear: oldbuildCleared},
	{name: "a pane is open in a folder under the worktree", panes: `{"result":{"panes":[{"pane_id":"%3","cwd":"{T}/src-wt/s/sub/"}]}}`,
		why: "pane %3 is open in {T}/src-wt/s", clear: oldbuildCleared},
	{name: "git does not know the folder", mod: oldbuildUnknown,
		why:    "{T}/src-wt/s is no worktree git knows (remove it by hand)",
		refuse: "s: could not remove its old worktree {T}/src-wt/s: fatal: '{T}/src-wt/s' is not a working tree; nothing was started"},
	{name: "git has it locked", mod: oldbuildGit("worktree", "lock", "{T}/src-wt/s"),
		why:    "{T}/src-wt/s is locked (git worktree unlock it first)",
		refuse: "s: could not remove its old worktree {T}/src-wt/s: fatal: cannot remove a locked working tree;; nothing was started"},
	{name: "git status fails in it", mod: oldbuildWrite("src/.git/worktrees/s/index", "x"),
		why:    "git status fails in {T}/src-wt/s",
		refuse: "s: could not remove its old worktree {T}/src-wt/s: fatal: .git/worktrees/s/index: index file smaller than expected; nothing was started"},
	{name: "git status prints a file not added, and git refuses to remove it", mod: oldbuildWrite("src-wt/s/new.txt", ""),
		why: "{T}/src-wt/s has uncommitted work", refuse: oldbuildUntracked},
	{name: "its HEAD is on no origin branch", mod: oldbuildCommit,
		why: "its worktree has commits not on origin ({sha} is on neither origin/story/s nor origin/main)", clear: oldbuildCleared},
	{name: "a folder removed by hand leaves a branch on no origin branch", mod: oldbuildMods(oldbuildCommit, oldbuildRemoveFolder),
		why: "its branch has commits not on origin ({sha} is on neither origin/story/s nor origin/main)", clear: oldbuildClearedBranch},
	{name: "src has no origin", mod: oldbuildGit("config", "--remove-section", "remote.origin"),
		why: "{T}/src has no origin", clear: oldbuildCleared},
	{name: "gh cannot list the open PRs", gh: iface.GhResult{Stderr: []byte("gh: boom\n"), Exit: 1},
		why: "gh could not list the open PRs, so whether story/s has one is unknown", clear: oldbuildCleared},
	{name: "gh lists an open PR", gh: iface.GhResult{Stdout: []byte(oldbuildPR + "\n")},
		why: "story/s has an open PR, " + oldbuildPR, clear: oldbuildCleared},
	{name: "uncommitted work and an open PR: the work is named, as it is checked first",
		mod: oldbuildWrite("src-wt/s/new.txt", ""), gh: iface.GhResult{Stdout: []byte(oldbuildPR + "\n")},
		why: "{T}/src-wt/s has uncommitted work", refuse: oldbuildUntracked},
	{name: "a clean folder removed by hand leaves only the branch, which prune frees", mod: oldbuildRemoveFolder,
		clear: oldbuildClearedBranch},
	{name: "a src through a symlink finds its worktree by the resolved path", mod: oldbuildLink,
		clear: oldbuildClearedLink},
	{name: "a src through a symlink: a pane at the resolved path", mod: oldbuildLink,
		panes: `{"result":{"panes":[{"pane_id":"%4","cwd":"{T}/src-wt/s"}]}}`,
		why:   "pane %4 is open in {T}/link/src-wt/s", clear: oldbuildClearedLink},
	{name: "a src through a symlink: a pane at the path as named", mod: oldbuildLink,
		panes: `{"result":{"panes":[{"pane_id":"%5","cwd":"{T}/link/src-wt/s"}]}}`,
		why:   "pane %5 is open in {T}/link/src-wt/s", clear: oldbuildClearedLink},
	{name: "no worktree and no branch here", mod: oldbuildMods(oldbuildGit("worktree", "remove", "{T}/src-wt/s"), oldbuildGit("branch", "-q", "-D", "story/s")),
		clear: oldbuildClearedNone},
	{name: "git refuses to delete a branch src has checked out", mod: oldbuildMods(oldbuildGit("worktree", "remove", "{T}/src-wt/s"), oldbuildGit("symbolic-ref", "HEAD", "refs/heads/story/s")),
		refuse: "s: could not delete its old branch story/s: error: cannot delete branch 'story/s' used by worktree at '{T}/src'; nothing was started"},
	{name: "git status cut at its bound keeps it (Go's own)", cut: "status --porcelain",
		why: "git status fails in {T}/src-wt/s", clear: oldbuildCleared},
	{name: "the branch's read cut at its bound keeps it (Go's own)", mod: oldbuildRemoveFolder, cut: "rev-parse -q",
		why: "its branch has commits not on origin ( is on neither origin/story/s nor origin/main)", clear: oldbuildClearedBranch},
	{name: "gh cut at its bound keeps it (Go's own)", gh: iface.GhResult{Exit: -1, CutShort: true},
		why: "gh could not list the open PRs, so whether story/s has one is unknown", clear: oldbuildCleared},
	{name: "show-ref cut at its bound refuses the clear (Go's own)", cut: "show-ref -q",
		refuse: "s: could not delete its old branch story/s: git ran past its 2m0s bound; nothing was started"},
}

func TestWhyAndClear(t *testing.T) {
	for _, tc := range oldbuildCases {
		t.Run(tc.name, func(t *testing.T) {
			f := oldbuildFixture(t)
			if tc.mod != nil {
				tc.mod(t, f)
			}
			f.sha = f.tip(t)
			herdr := &oldbuildHerdr{agents: f.expand(tc.agents, oldbuildNoAgents), panes: f.expand(tc.panes, oldbuildNoPanes)}
			host := &oldbuildHost{res: tc.gh}
			repo := &oldbuildRepo{cut: tc.cut}
			d := Deps{Herdr: herdr, Host: host, Repo: repo, Store: store.Files{}}
			b := Build{Slug: "s", Src: f.src, Base: "main", NameMax: oldbuildNameMax}
			if got := f.norm(Why(d, b)); got != tc.why {
				t.Errorf("Why: %q\nwant: %q", got, tc.why)
			}
			line, err := Clear(d, b)
			refuse := ""
			if err != nil {
				refuse = err.Error()
			}
			if got := f.norm(line); got != tc.clear {
				t.Errorf("Clear: %q\nwant: %q", got, tc.clear)
			}
			if got := f.norm(refuse); got != tc.refuse {
				t.Errorf("Clear's refusal: %q\nwant: %q", got, tc.refuse)
			}
			f.checkCalls(t, herdr, host, repo)
		})
	}
}

// oldbuildFix is one case's fixture: the temp root, the src Why and Clear are given, and story/s's tip
// cut to 7 ("" with no branch).
type oldbuildFix struct {
	root, src, sha string
}

// oldbuildFixture is a pushed old build under a new temp root, git's config and identity pinned:
// origin.git, src on main pushed to it, and the worktree src-wt/s on story/s with one commit of its
// own, pushed to origin's story/s. Its tip is on origin/story/s alone, not on origin/main.
func oldbuildFixture(t *testing.T) *oldbuildFix {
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
	f := &oldbuildFix{root: root, src: root + "/src"}
	wt := root + "/src-wt/s"
	oldbuildRun(t, root, "init", "-q", "--bare", "-b", "main", root+"/origin.git")
	oldbuildRun(t, root, "init", "-q", "-b", "main", f.src)
	oldbuildRun(t, f.src, "commit", "-q", "--allow-empty", "-m", "init")
	oldbuildRun(t, f.src, "remote", "add", "origin", root+"/origin.git")
	oldbuildRun(t, f.src, "push", "-q", "origin", "main")
	oldbuildRun(t, f.src, "worktree", "add", "-q", "-b", "story/s", wt, "origin/main")
	oldbuildRun(t, wt, "commit", "-q", "--allow-empty", "-m", "work")
	oldbuildRun(t, wt, "push", "-q", "origin", "story/s")
	return f
}

// tip is story/s's tip in src cut to 7, "" when there is none.
func (f *oldbuildFix) tip(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "-C", f.root+"/src", "rev-parse", "-q", "--verify", "refs/heads/story/s").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))[:oldbuildShortSHA]
}

// expand is s, or or when s is "", with {T} as the temp root.
func (f *oldbuildFix) expand(s, or string) string {
	if s == "" {
		s = or
	}
	return strings.ReplaceAll(s, "{T}", f.root)
}

// norm is s with the temp root as {T} and story/s's tip as {sha}.
func (f *oldbuildFix) norm(s string) string {
	s = strings.ReplaceAll(s, f.root, "{T}")
	if f.sha != "" {
		s = strings.ReplaceAll(s, f.sha, "{sha}")
	}
	return s
}

// checkCalls checks that every herdr, git and gh run had its bound, and that gh was asked bash's
// question.
func (f *oldbuildFix) checkCalls(t *testing.T, herdr *oldbuildHerdr, host *oldbuildHost, repo *oldbuildRepo) {
	t.Helper()
	for _, b := range herdr.bounds {
		if b != oldbuildHerdrBound {
			t.Errorf("a herdr run's bound is %v, want %v", b, oldbuildHerdrBound)
		}
	}
	for _, b := range repo.bounds {
		if b != oldbuildGitBound {
			t.Errorf("a git run's bound is %v, want %v", b, oldbuildGitBound)
		}
	}
	want := []string{"pr", "list", "-R", f.root + "/origin.git", "--head", "story/s", "--state", "open", "--json", "url", "--jq", ".[0].url // empty"}
	for _, c := range host.calls {
		if !slices.Equal(c, want) {
			t.Errorf("gh %q, want %q", c, want)
		}
	}
	if host.unbound {
		t.Error("a gh run had no deadline")
	}
}

// oldbuildRun runs git -C dir args for a fixture, failing the test when it fails.
func oldbuildRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
}

// oldbuildGit is a mod that runs git args in src, {T} in them as the temp root.
func oldbuildGit(args ...string) func(*testing.T, *oldbuildFix) {
	return func(t *testing.T, f *oldbuildFix) {
		t.Helper()
		var a []string
		for _, s := range args {
			a = append(a, f.expand(s, ""))
		}
		oldbuildRun(t, f.root+"/src", a...)
	}
}

// oldbuildWrite is a mod that writes data to rel under the temp root.
func oldbuildWrite(rel, data string) func(*testing.T, *oldbuildFix) {
	return func(t *testing.T, f *oldbuildFix) {
		t.Helper()
		if err := os.WriteFile(f.root+"/"+rel, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// oldbuildMods is a mod that runs each of mods in turn.
func oldbuildMods(mods ...func(*testing.T, *oldbuildFix)) func(*testing.T, *oldbuildFix) {
	return func(t *testing.T, f *oldbuildFix) {
		t.Helper()
		for _, m := range mods {
			m(t, f)
		}
	}
}

// oldbuildCommit adds a commit to the worktree that is pushed nowhere.
func oldbuildCommit(t *testing.T, f *oldbuildFix) {
	t.Helper()
	oldbuildRun(t, f.root+"/src-wt/s", "commit", "-q", "--allow-empty", "-m", "more")
}

// oldbuildRemoveFolder removes the worktree's folder by hand, leaving git's record of it.
func oldbuildRemoveFolder(t *testing.T, f *oldbuildFix) {
	t.Helper()
	if err := os.RemoveAll(f.root + "/src-wt/s"); err != nil {
		t.Fatal(err)
	}
}

// oldbuildUnknown puts a plain folder where the worktree was.
func oldbuildUnknown(t *testing.T, f *oldbuildFix) {
	t.Helper()
	oldbuildGit("worktree", "remove", "{T}/src-wt/s")(t, f)
	if err := os.Mkdir(f.root+"/src-wt/s", 0o755); err != nil {
		t.Fatal(err)
	}
}

// oldbuildLink gives src through link, a symlink to the temp root, so the worktree's path as named
// is not the one git holds.
func oldbuildLink(t *testing.T, f *oldbuildFix) {
	t.Helper()
	if err := os.Symlink(f.root, f.root+"/link"); err != nil {
		t.Fatal(err)
	}
	f.src = f.root + "/link/src"
}

// oldbuildHerdr is herdr giving its agent and pane lists, or failing for oldbuildFail; any other
// method panics. It keeps each bound.
type oldbuildHerdr struct {
	iface.AgentRunner
	agents, panes string
	bounds        []time.Duration
}

func (h *oldbuildHerdr) Agents(bound time.Duration) ([]byte, error) { return h.list(h.agents, bound) }

func (h *oldbuildHerdr) Panes(bound time.Duration) ([]byte, error) { return h.list(h.panes, bound) }

func (h *oldbuildHerdr) list(s string, bound time.Duration) ([]byte, error) {
	h.bounds = append(h.bounds, bound)
	if s == oldbuildFail {
		return nil, errors.New("herdr: exit status 1")
	}
	return []byte(s + "\n"), nil
}

// oldbuildHost is gh giving res, keeping each call and whether one had no deadline.
type oldbuildHost struct {
	res     iface.GhResult
	calls   [][]string
	unbound bool
}

func (h *oldbuildHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if _, ok := ctx.Deadline(); !ok {
		h.unbound = true
	}
	h.calls = append(h.calls, args)
	return h.res
}

// oldbuildRepo is real git, but for the run whose first two arguments are cut, which it gives as cut
// at its bound. It keeps each bound.
type oldbuildRepo struct {
	iface.Repo
	cut    string
	bounds []time.Duration
}

func (r *oldbuildRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	r.bounds = append(r.bounds, c.Bound)
	if r.cut != "" && len(c.Args) > 1 && c.Args[0]+" "+c.Args[1] == r.cut {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	return git.Repo{}.Run(c)
}
