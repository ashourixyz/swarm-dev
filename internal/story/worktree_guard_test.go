package story

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
)

// worktreeGuardGit runs git in dir for the fixture, failing the test on an error.
func worktreeGuardGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "init.defaultBranch=main", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(cmd.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// If WorktreeGuard let a _board-* worktree pass, refused the main checkout, a story worktree or a main
// checkout that happens to be named _board-*, or named no main checkout, a row goes red.
func TestWorktreeGuard(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(root, "proj")
	worktreeGuardGit(t, root, "init", "-q", proj)
	worktreeGuardGit(t, proj, "commit", "-q", "--allow-empty", "-m", "init")
	board := filepath.Join(root, "proj-wt", "_board-x")
	storyTree := filepath.Join(root, "proj-wt", "s")
	worktreeGuardGit(t, proj, "worktree", "add", "-q", "-b", "board/x", board)
	worktreeGuardGit(t, proj, "worktree", "add", "-q", "-b", "story/s", storyTree)
	ownMain := filepath.Join(root, "own-wt", "_board-y")
	worktreeGuardGit(t, root, "init", "-q", ownMain)
	for _, tc := range []struct {
		name, project, want string
	}{
		{"board worktree", board, "run it from the main checkout " + proj + " (SWARM_PROJECT=" + proj + ")"},
		{"not a git repo", filepath.Join(root, "none-wt", "_board-z"), "git cannot say whether it is one"},
		{"main checkout", proj, ""},
		{"story worktree", storyTree, ""},
		{"a main checkout named _board-*", ownMain, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := WorktreeGuard(git.Repo{}, tc.project)
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("refused: %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("got %v, want an error holding %q", err, tc.want)
			}
		})
	}
}
