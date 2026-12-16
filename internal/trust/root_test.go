package trust

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// rootSetupBound is how long one of the test's own git calls may run.
const rootSetupBound = 30 * time.Second

// rootGit runs git in dir with a fixed author and no signing, hooks or global config, and fails the
// test when it does not exit 0.
func rootGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	res, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: rootSetupBound,
		Env: []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"},
		Args: append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
			"-c", "core.hooksPath=/dev/null", "-c", "init.defaultBranch=main", "-c", "protocol.file.allow=always"}, args...)})
	if err != nil || res.Code != 0 || res.TimedOut {
		t.Fatalf("git %q in %s: %v %+v", args, dir, err, res)
	}
}

// rootTrees makes, under a new physical temp folder, a repo with a subfolder, a linked worktree of
// it, a repo holding the first as a submodule, and a folder under no git. It returns that folder.
// GIT_CEILING_DIRECTORIES stops git's search at it, so a repo above the temp folder never counts.
func rootTrees(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", base)
	for _, d := range []string{"repo/sub", "plain/sub", "super"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	rootGit(t, filepath.Join(base, "repo"), "init", "-q")
	rootGit(t, filepath.Join(base, "repo"), "commit", "-q", "--allow-empty", "-m", "init")
	rootGit(t, filepath.Join(base, "repo"), "worktree", "add", "-q", filepath.Join(base, "repo-wt"), "-b", "story")
	rootGit(t, filepath.Join(base, "super"), "init", "-q")
	rootGit(t, filepath.Join(base, "super"), "submodule", "add", "-q", filepath.Join(base, "repo"), "mod")
	return base
}

// If Root keys a linked worktree on itself, reads a submodule as a linked worktree (keying it on its
// parent's .git/modules) or as its parent, walks no git root, or stops resolving a folder outside git
// to its physical path, a row goes red.
func TestRoot(t *testing.T) {
	base := rootTrees(t)
	if err := os.Symlink(filepath.Join(base, "plain"), filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, cwd, want string
		inGit           bool
	}{
		{"a plain repo", "repo", "repo", true},
		{"a folder inside a repo: its top level", "repo/sub", "repo", true},
		{"a linked worktree: its main checkout", "repo-wt", "repo", true},
		{"a submodule: its own top level", "super/mod", "super/mod", true},
		{"the submodule's parent", "super", "super", true},
		{"a folder under no git", "plain/sub", "plain/sub", false},
		{"a symlink under no git: its physical path", "link/sub", "plain/sub", false},
	} {
		root, inGit, err := Root(git.Repo{}, store.Files{}, filepath.Join(base, c.cwd))
		want := filepath.Join(base, c.want)
		if err != nil || root != want || inGit != c.inGit {
			t.Errorf("%s: Root(%s) = %q, %v, %v; want %q, %v, nil", c.name, c.cwd, root, inGit, err, want, c.inGit)
		}
	}
}

// If Root stops failing for a folder that does not exist, and gives a root to decide on, this goes red.
func TestRootMissingFolder(t *testing.T) {
	base := rootTrees(t)
	if root, _, err := Root(git.Repo{}, store.Files{}, filepath.Join(base, "gone")); err == nil {
		t.Errorf("Root(gone) = %q, nil; want an error", root)
	}
}

// timedOutRepo is git that always runs past its bound.
type timedOutRepo struct{ git.Repo }

func (timedOutRepo) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{Code: -9, TimedOut: true}, nil
}

// If Root reads a git that ran past its bound as no git, it walks the ancestors of a folder that may
// be a git root, and a trusted ancestor would let an untrusted repo start: this goes red.
func TestRootGitTimeout(t *testing.T) {
	base := rootTrees(t)
	if root, _, err := Root(timedOutRepo{}, store.Files{}, filepath.Join(base, "plain")); err == nil {
		t.Errorf("Root with git past its bound = %q, nil; want an error", root)
	}
}
