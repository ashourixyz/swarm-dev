package story

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// GitSeconds bounds each git run Path and Unpushed make. Bash's story_path and story_unpushed ran git
// with no bound.
const GitSeconds = 30

// pathGitBound is GitSeconds as a duration.
const pathGitBound = GitSeconds * time.Second

// Board is the board and project as bash holds them, for Path and Unpushed: BOARD, PROJECT_DIR,
// board_rel's output (BoardRel: the board's path from the project root with a trailing /, empty for a
// board at the root) and BOARD_IN_REPO = 1 (InRepo), with the store and the repo they read through.
// Tmp is the folder Unpushed makes its copies' folder in, as mktemp -d takes TMPDIR; empty is
// <ProjectDir>/.swarm.
type Board struct {
	Store      iface.Store
	Repo       iface.Repo
	Board      string
	ProjectDir string
	BoardRel   string
	InRepo     bool
	Tmp        string
}

// Path is story_path <slug> <src>: the story file as its builder names it. When the board is in the
// repo src is (InRepo, and src is ProjectDir as given) and git tracks the story there, it is
// BoardRel + stories/<slug>.md, relative to the worktree, the copy the builder reads and its PR
// deletes; else the board's own <Board>/stories/<slug>.md, as an untracked story (fix_main's) is not
// in the worktree. A git that fails, cannot start or runs past GitSeconds reads as untracked.
func Path(b Board, slug, src string) string {
	file := b.Board + "/stories/" + slug + ".md"
	if b.InRepo && src == b.ProjectDir && pathTracked(b, file) {
		return b.BoardRel + "stories/" + slug + ".md"
	}
	return file
}

// pathTracked says whether git ls-files --error-unmatch names file in ProjectDir's repo.
func pathTracked(b Board, file string) bool {
	_, ok := pathGit(b, "ls-files", "--error-unmatch", "--", file)
	return ok
}

// pathGit runs git -C ProjectDir with args under pathGitBound, and gives its stdout and whether it
// exited 0 in time.
func pathGit(b Board, args ...string) (string, bool) {
	got, err := b.Repo.Run(iface.GitCall{Dir: b.ProjectDir, Bound: pathGitBound, Args: args})
	if err != nil || got.TimedOut || got.Code != 0 {
		return "", false
	}
	return got.Stdout, true
}
