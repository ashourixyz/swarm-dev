package unpushed

// The Go runs each case over real git in the case's temp dir: a bare origin, the story's repo cloned
// from it with story/s pushed, and the story's worktree where the case adds one. Each want is what
// bash's unpushed_work printed and whether it succeeded, recorded once over the same fixtures by
// sourcing it from bin/lib/lifecycle.sh with repo_dir and worktree_for giving the case's paths. The
// cut case's want is the Go's own, as bash's git calls had no bound. Each case's git calls are checked
// too, by their subcommand, so a fetch that runs or is skipped shows, and so is its stderr: git's own
// lines where bash let them through, none where it sent them to /dev/null.

import (
	"cmp"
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

const (
	unpushedTestSlug   = "s"
	unpushedTestBranch = "story/s"
	unpushedTestBase   = "main"
	unpushedTestDate   = "2026-01-01T00:00:00Z"
	unpushedTestCut    = 3 * time.Second // the cut case's bound, past every call but the hung ls-remote
	// unpushedTestHang is the hung upload-pack's sleep before it serves: an uncut ls-remote then reads
	// origin, and the case gives nothing unpushed.
	unpushedTestHang = "30"
)

// The lines bash's unpushed_work printed in the cases.
const (
	unpushedTestNone     = ""
	unpushedTestOne      = "1 commit(s) origin does not have, 0 tracked file(s) changed and not committed, 0 new file(s) not added"
	unpushedTestFiles    = "0 commit(s) origin does not have, 2 tracked file(s) changed and not committed, 2 new file(s) not added"
	unpushedTestWorktree = "its worktree could not be read by git"
	unpushedTestCount    = "git could not count its commits against origin's"
	unpushedTestHeads    = "origin's branches could not be read, so whether its commits are pushed is not known"
	unpushedTestFetch    = "origin's branches this clone lacks could not be fetched, so whether its commits are pushed is not known"
)

// unpushedTestFatal starts the line git's die prints, whatever its git's wording after it.
const unpushedTestFatal = "fatal: "

// unpushedFx is one case's fixture: the temp dir, the bare origin, the story's repo and its worktree's
// path, which holds nothing until a case adds the worktree.
type unpushedFx struct{ root, origin, src, wt string }

// unpushedCase is one case: its steps over the fixture, its bound (0 is GitBound), what Unpushed gives
// and the subcommand of each git call it makes, in order. stderr is what its stderr holds, or "" when it
// must be empty.
type unpushedCase struct {
	name   string
	setup  func(t *testing.T, f unpushedFx)
	bound  time.Duration
	lost   string
	kept   bool
	calls  []string
	stderr string
}

var unpushedCases = []unpushedCase{
	{name: "nothing unpushed", setup: func(t *testing.T, f unpushedFx) {
		unpushedFxGit(t, f.src, "worktree", "add", "-q", f.wt, unpushedTestBranch)
	}, lost: unpushedTestNone, calls: []string{"rev-parse", "rev-parse", "status", "ls-remote", "cat-file", "rev-list"}},
	{name: "a commit on story/<slug> only", setup: func(t *testing.T, f unpushedFx) {
		unpushedBranchCommit(t, f.src, "only on the branch")
	}, lost: unpushedTestOne, kept: true, calls: []string{"rev-parse", "ls-remote", "cat-file", "rev-list", "cat-file"}},
	{name: "a commit on the worktree's detached HEAD only", setup: func(t *testing.T, f unpushedFx) {
		unpushedFxGit(t, f.src, "worktree", "add", "-q", "--detach", f.wt, unpushedTestBranch)
		unpushedFxGit(t, f.wt, "commit", "-q", "--allow-empty", "-m", "only on HEAD")
	}, lost: unpushedTestOne, kept: true,
		calls: []string{"rev-parse", "rev-parse", "status", "ls-remote", "cat-file", "rev-list", "cat-file"}},
	{name: "uncommitted and untracked files, an ignored file not counted", setup: func(t *testing.T, f unpushedFx) {
		unpushedFxGit(t, f.src, "worktree", "add", "-q", f.wt, unpushedTestBranch)
		unpushedWrite(t, f.wt, map[string]string{"a.txt": "changed\n", "b.txt": "staged\n", "c.txt": "new\n",
			"d/e.txt": "new in a folder\n", "x.log": "ignored\n"})
		unpushedFxGit(t, f.wt, "add", "b.txt")
	}, lost: unpushedTestFiles, kept: true, calls: []string{"rev-parse", "rev-parse", "status", "ls-remote", "cat-file", "rev-list"}},
	{name: "a commit reached by a branch the clone lacks, fetched, then 0", setup: unpushedLacked,
		lost:  unpushedTestNone,
		calls: []string{"rev-parse", "ls-remote", "cat-file", "rev-list", "cat-file", "fetch", "cat-file", "rev-list"}},
	{name: "a stale remote-tracking ref for a branch origin deleted", setup: func(t *testing.T, f unpushedFx) {
		unpushedBranchCommit(t, f.src, "pushed, then deleted on origin")
		unpushedFxGit(t, f.src, "push", "-q", "origin", unpushedTestBranch)
		unpushedFxGit(t, f.origin, "update-ref", "-d", "refs/heads/"+unpushedTestBranch)
	}, lost: unpushedTestOne, kept: true, calls: []string{"rev-parse", "ls-remote", "cat-file", "rev-list", "cat-file"}},
	{name: "a current clone with nothing unpushed fetches nothing", setup: func(*testing.T, unpushedFx) {},
		lost: unpushedTestNone, calls: []string{"rev-parse", "ls-remote", "cat-file", "rev-list"}},
	{name: "a branch the clone lacks, with nothing counted, is not fetched", setup: func(t *testing.T, f unpushedFx) {
		up := unpushedClone(t, f, "up")
		unpushedFxGit(t, up, "commit", "-q", "--allow-empty", "-m", "elsewhere")
		unpushedFxGit(t, up, "push", "-q", "origin", "HEAD:refs/heads/other")
	}, lost: unpushedTestNone, calls: []string{"rev-parse", "ls-remote", "cat-file", "rev-list"}},
	{name: "a worktree git cannot read", setup: func(t *testing.T, f unpushedFx) {
		unpushedWrite(t, f.wt, map[string]string{".git": "gitdir: " + filepath.Join(f.root, "gone") + "\n"})
	}, lost: unpushedTestWorktree, kept: true, calls: []string{"rev-parse", "rev-parse"}, stderr: unpushedTestFatal},
	{name: "rev-list failing", setup: func(t *testing.T, f unpushedFx) {
		parent := unpushedBranchCommit(t, f.src, "its object removed")
		unpushedBranchCommit(t, f.src, "on top")
		if err := os.Remove(filepath.Join(f.src, ".git", "objects", parent[:2], parent[2:])); err != nil {
			t.Fatal(err)
		}
	}, lost: unpushedTestCount, kept: true, calls: []string{"rev-parse", "ls-remote", "cat-file", "rev-list"},
		stderr: unpushedTestFatal},
	{name: "ls-remote failing", setup: func(t *testing.T, f unpushedFx) {
		unpushedFxGit(t, f.src, "remote", "set-url", "origin", filepath.Join(f.root, "gone.git"))
	}, lost: unpushedTestHeads, kept: true, calls: []string{"rev-parse", "ls-remote"}},
	{name: "the fetch failing", setup: func(t *testing.T, f unpushedFx) {
		unpushedLacked(t, f)
		// The first upload-pack serves ls-remote; the second, the fetch's, fails.
		once := filepath.Join(f.root, "served")
		unpushedUploadPack(t, f, `if [ -e '`+once+`' ]; then exit 1; fi; : > '`+once+`'; exec git-upload-pack "$@"`)
	}, lost: unpushedTestFetch, kept: true,
		calls: []string{"rev-parse", "ls-remote", "cat-file", "rev-list", "cat-file", "fetch"}},
	{name: "a call cut at its bound", setup: func(t *testing.T, f unpushedFx) {
		unpushedUploadPack(t, f, `sleep `+unpushedTestHang+`; exec git-upload-pack "$@"`)
	}, bound: unpushedTestCut, lost: unpushedTestHeads, kept: true, calls: []string{"rev-parse", "ls-remote"}},
}

func TestUnpushed(t *testing.T) {
	for _, c := range unpushedCases {
		t.Run(c.name, func(t *testing.T) {
			f := unpushedNewFx(t)
			c.setup(t, f)
			bound := cmp.Or(c.bound, GitBound)
			log := &unpushedLog{t: t, bound: bound}
			var stderr strings.Builder
			d := Deps{Repo: log, Store: store.Files{}, Bound: bound, Stderr: &stderr}
			lost, kept := d.Unpushed(f.src, f.wt, unpushedTestSlug)
			if lost != c.lost || kept != c.kept {
				t.Errorf("Unpushed = %q, %v; want %q, %v", lost, kept, c.lost, c.kept)
			}
			if !slices.Equal(log.calls, c.calls) {
				t.Errorf("git calls = %v; want %v", log.calls, c.calls)
			}
			if got := stderr.String(); (c.stderr == "") != (got == "") || !strings.Contains(got, c.stderr) {
				t.Errorf("stderr = %q; want it to hold %q, and to be empty when that is", got, c.stderr)
			}
		})
	}
}

func TestUnpushedHeadsLeavesOutARefNoBranchHas(t *testing.T) {
	got := Heads("a1\trefs/heads/x:refs/heads/main\na2\trefs/heads/*\na3\trefs/tags/v1\na4\trefs/heads/ok\n\n")
	if want := []Head{{SHA: "a4", Ref: "refs/heads/ok"}}; !slices.Equal(got, want) {
		t.Errorf("Heads = %v; want %v", got, want)
	}
}

// unpushedLog is the git adapter, in a group of its own as the wiring runs it, logging each call's
// subcommand and failing the test for a call under any bound but the case's.
type unpushedLog struct {
	git.Repo
	t     *testing.T
	bound time.Duration
	calls []string
}

func (l *unpushedLog) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Bound != l.bound {
		l.t.Errorf("git %v ran under bound %v; want %v", call.Args, call.Bound, l.bound)
	}
	l.calls = append(l.calls, call.Args[0])
	return git.Repo{Group: true}.Run(call)
}

// unpushedNewFx makes origin, and the story's repo cloned from it with main and story/s pushed: main
// has a.txt and a .gitignore that leaves out *.log, and story/s is main.
func unpushedNewFx(t *testing.T) unpushedFx {
	unpushedEnv(t)
	root := t.TempDir()
	f := unpushedFx{root: root, origin: filepath.Join(root, "o.git"), src: filepath.Join(root, "src"), wt: filepath.Join(root, "wt")}
	unpushedFxGit(t, root, "init", "-q", "--bare", f.origin)
	unpushedFxGit(t, root, "clone", "-q", f.origin, f.src)
	unpushedWrite(t, f.src, map[string]string{"a.txt": "a\n", ".gitignore": "*.log\n"})
	unpushedFxGit(t, f.src, "add", "-A")
	unpushedFxGit(t, f.src, "commit", "-q", "-m", "base")
	unpushedFxGit(t, f.src, "branch", unpushedTestBranch)
	unpushedFxGit(t, f.src, "push", "-q", "origin", unpushedTestBase, unpushedTestBranch)
	return f
}

// unpushedLacked commits on story/s, unpushed, and has another clone push a branch that reaches that
// commit: the clone lacks its tip, as after a merge GitHub made, or a stacked child pushed elsewhere.
func unpushedLacked(t *testing.T, f unpushedFx) {
	unpushedBranchCommit(t, f.src, "reached by other")
	unpushedFxGit(t, f.src, "push", "-q", "origin", unpushedTestBranch+":refs/heads/carry")
	up := unpushedClone(t, f, "up")
	unpushedFxGit(t, up, "checkout", "-q", "carry")
	unpushedFxGit(t, up, "commit", "-q", "--allow-empty", "-m", "other's own")
	unpushedFxGit(t, up, "push", "-q", "origin", "HEAD:refs/heads/other", ":refs/heads/carry")
}

// unpushedBranchCommit adds an empty commit to story/s in dir, with no checkout, and gives its SHA.
func unpushedBranchCommit(t *testing.T, dir, msg string) string {
	sha := strings.TrimSpace(unpushedFxGit(t, dir, "commit-tree", unpushedTestBranch+"^{tree}", "-p", unpushedTestBranch, "-m", msg))
	unpushedFxGit(t, dir, "update-ref", "refs/heads/"+unpushedTestBranch, sha)
	return sha
}

// unpushedClone clones origin into the temp dir's name.
func unpushedClone(t *testing.T, f unpushedFx, name string) string {
	dir := filepath.Join(f.root, name)
	unpushedFxGit(t, f.root, "clone", "-q", f.origin, dir)
	return dir
}

// unpushedUploadPack has the story's repo reach origin through a shell script of body in place of
// git-upload-pack, which ls-remote and the fetch both run.
func unpushedUploadPack(t *testing.T, f unpushedFx, body string) {
	script := filepath.Join(f.root, "upload-pack.sh")
	unpushedWrite(t, f.root, map[string]string{"upload-pack.sh": "#!/bin/sh\n" + body + "\n"})
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	unpushedFxGit(t, f.src, "config", "remote.origin.uploadpack", script)
}

// unpushedEnv runs git with no config of the machine's, no GIT_ variable from the caller, and a fixed
// author and date.
func unpushedEnv(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	unpushedWrite(t, filepath.Dir(cfg), map[string]string{"gitconfig": "[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = " +
		unpushedTestBase + "\n[core]\n\tautocrlf = false\n"})
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": cfg, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
		"GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t", "GIT_AUTHOR_DATE": unpushedTestDate,
		"GIT_COMMITTER_DATE": unpushedTestDate, "LC_ALL": "C"} {
		t.Setenv(k, v)
	}
}

// unpushedFxGit runs git -C dir args for a fixture step and gives its stdout, failing the test when
// git fails.
func unpushedFxGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return string(out)
}

// unpushedWrite writes each file, a path under dir to its text, making its folders.
func unpushedWrite(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, text := range files {
		path := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
