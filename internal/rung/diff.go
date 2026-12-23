package rung

// diff.go is the handover brief's diff: the pipeline in bash's handover_brief (bin/lib/lifecycle.sh,
// v0.48.7) that pastes the first HANDOVER_DIFF_LINES lines of the diff and the fence around them. The
// step-up's rung (cmd/swarm/step_up.go's brief) and restart's fresh start (cmd/swarm/restart.go's
// brief) pass it to Brief as BriefDeps.Diff.

import (
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// diffFence is the shortest fence; Diff lengthens it past any run of backticks in the diff.
const diffFence = "```"

// diffSignalCode is bash's lowest exit for a git a signal ended (128 + N), and git's own die(): either
// ends the untracked loop, as `|| (( $? < 128 )) || break` does.
const diffSignalCode = 128

// Diff is the diff from from in the worktree wt, as bash's handover_brief gives it, and its fence. With
// tree (a merged parent's merge-tree) it is `git diff <from> <tree>` then `git diff HEAD`, else
// `git diff <from>`, then each untracked file as `git diff --no-index -- /dev/null <path>`. One budget
// of briefDiffLines lines runs over them all, as head -n does: each call gets the lines left, and no
// call runs once it is spent. git's stderr is dropped, and --no-index's exit 1 is a difference. The
// text loses its trailing newlines, as $( ) does.
func Diff(repo iface.Repo, wt, from, tree string) (text, fence string) {
	d := diffBudget{repo: repo, wt: wt, left: briefDiffLines}
	if tree != "" {
		d.git("diff", from, tree)
		d.git("diff", "HEAD")
	} else {
		d.git("diff", from)
	}
	if d.left > 0 {
		for _, p := range diffUntracked(repo, wt) {
			if code := d.git("diff", "--no-index", "--", "/dev/null", p); d.left == 0 || code < 0 || code >= diffSignalCode {
				break
			}
		}
	}
	text = strings.TrimRight(d.out.String(), "\n")
	fence = diffFence
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return text, fence
}

// diffBudget is Diff's output so far and the lines it has left.
type diffBudget struct {
	repo iface.Repo
	wt   string
	left int
	out  strings.Builder
}

// git runs one git diff with the lines left as its cut, adds its stdout and gives its exit. Once no
// line is left it runs nothing, and a git that cannot start writes nothing (bash's exit 127); both give 0.
func (d *diffBudget) git(args ...string) int {
	if d.left <= 0 {
		return 0
	}
	res, err := d.repo.Run(iface.GitCall{Dir: d.wt, Bound: briefGitSeconds * time.Second, Args: args, MaxLines: d.left})
	if err != nil {
		return 0
	}
	d.out.WriteString(res.Stdout)
	if d.left -= strings.Count(res.Stdout, "\n"); res.Cut {
		d.left = 0
	}
	return res.Code
}

// diffUntracked is `git ls-files -z --others --exclude-standard`'s paths. As bash's read -d ” does,
// it drops a last path with no NUL after it.
func diffUntracked(repo iface.Repo, wt string) []string {
	res, err := repo.Run(iface.GitCall{Dir: wt, Bound: briefGitSeconds * time.Second, Args: []string{"ls-files", "-z", "--others", "--exclude-standard"}})
	if err != nil {
		return nil
	}
	paths := strings.Split(res.Stdout, "\x00")
	return paths[:len(paths)-1]
}
