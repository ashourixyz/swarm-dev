package story

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// worktreeGuardPrefix starts the name of a board PR's worktree, <repo>-wt/_board-<name>
// (internal/boardpr's Start), and worktreeGuardWt ends the name of the folder it sits in.
const (
	worktreeGuardPrefix = "_board-"
	worktreeGuardWt     = "-wt"
)

// WorktreeGuard refuses a project that is a board PR's worktree: a linked worktree named _board-* in a
// <repo>-wt/ folder, which SWARM_PROJECT can name, as find_project takes it as given. Its board is the
// board PR's copy, not the board the swarm runs on, so a story read there is stale (#739). The refusal
// names the main checkout, the dirname of git's common dir. Any other project is nil, with no git run.
// A git that fails, cannot start or runs past GitSeconds refuses too, as whether it is a worktree is
// unknown.
func WorktreeGuard(repo iface.Repo, project string) error {
	name := filepath.Base(project)
	if !strings.HasPrefix(name, worktreeGuardPrefix) || !strings.HasSuffix(filepath.Base(filepath.Dir(project)), worktreeGuardWt) {
		return nil
	}
	got, err := repo.Run(iface.GitCall{Dir: project, Bound: pathGitBound, Args: []string{"rev-parse", "--path-format=absolute", "--git-common-dir"}})
	if err != nil || got.TimedOut || got.Code != 0 {
		return errors.New(project + " is named like a board PR's worktree, and git cannot say whether it is one; name the main checkout in SWARM_PROJECT")
	}
	main := filepath.Dir(strings.TrimSpace(got.Stdout))
	if main == project {
		return nil
	}
	return errors.New(project + " is a board PR's worktree, whose board is a stale copy; run it from the main checkout " + main + " (SWARM_PROJECT=" + main + ")")
}
