package trust

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// rootGitBound is how long Root's one git call may run.
const rootGitBound = 10 * time.Second

// rootRevParse asks git for the top level, the git dir and the shared git dir, each absolute, one a line.
var rootRevParse = []string{"rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir"}

// Root is the folder Claude Code keys its trust for cwd on, and whether it is a git root, as bash's
// require_trusted found it before the port. In git it is the top level, and for a linked worktree its
// main checkout: a linked worktree's git dir differs from the shared one, whose parent is that
// checkout. A submodule's two are the same (.git/modules/<name>), so it keeps its own top level.
// Outside git (git fails, or is not on PATH) it is cwd's physical path, as `cd <cwd> && pwd -P` prints
// it. It errs when git runs past its bound, or when cwd is no folder.
func Root(repo iface.Repo, st iface.Store, cwd string) (string, bool, error) {
	res, err := repo.Run(iface.GitCall{Dir: cwd, Bound: rootGitBound, Args: rootRevParse})
	if res.TimedOut {
		return "", false, fmt.Errorf("git rev-parse in %s ran past %s", cwd, rootGitBound)
	}
	lines := strings.Split(strings.TrimRight(res.Stdout, "\n"), "\n")
	if err == nil && res.Code == 0 && len(lines) == 3 {
		top, gitDir, common := lines[0], lines[1], lines[2]
		if gitDir != common {
			top = filepath.Dir(common)
		}
		return top, true, nil
	}
	phys, err := st.RealPath(cwd)
	if err != nil {
		return "", false, err
	}
	return phys, false, nil
}

// Require is require_trusted: nil when Claude Code trusts the folder it keys cwd on (Root), or when
// config, the .claude.json, cannot be read or is not JSON; otherwise the die line naming that folder and
// the trust prompt, or why Root could not find it. In an untrusted folder Claude Code opens its trust
// prompt, and the agent stalls there unseen.
func Require(repo iface.Repo, st iface.Store, cwd, config string) error {
	root, inGit, err := Root(repo, st, cwd)
	if err != nil {
		return errors.New("cannot find the folder Claude Code would trust for " + cwd + ": " + err.Error())
	}
	data, err := st.ReadFile(config)
	if Decide(data, err, root, inGit) != goAhead {
		return errors.New("Claude Code does not trust " + root + " yet, so the agent would stall on its trust prompt. Run claude in " + root + " once, accept the prompt, then try again.")
	}
	return nil
}
