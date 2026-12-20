// Package clearbuild is clear_build, once bash's: it clears a story's build away (a failed
// one, or one reconcile found merged or closed), so the next build starts fresh.
// cmd/swarm/close_build.go runs it.
package clearbuild

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ClearGitSeconds is CLEAR_GIT_SECONDS: the bound on each git run Clear makes. bash gave them none. A
// run cut at it fails its step, which prints that step's stderr line while the rest run.
const ClearGitSeconds = 300

// ClearGHSeconds bounds each gh pr close Clear makes. A close cut at it is a close that failed.
const ClearGHSeconds = 60

// The keys Clear clears on a held child, the PR state it closes, and the parts of its lines.
const (
	clearHeldBy  = "held_by"
	clearPRs     = "prs"
	clearKept    = "kept"
	clearOpen    = "OPEN"
	clearDie     = "swarm: "
	clearBranch  = "story/"
	clearHeads   = "refs/heads/"
	clearStories = "/stories/"
	clearItem    = ".md"
	// clearSpace is bash's [[:space:]] in the C locale, where ${sha%%[[:space:]]*} cuts ls-remote's line.
	clearSpace = " \t\n\v\f\r"
)

// Deps is what Clear runs through: git in the story's repo, gh for its PRs, and Writer for its board
// state. Writer's Reader also holds the board (Board) and answers whether a path is there (Store).
// Out and Err are bash's stdout and stderr.
type Deps struct {
	Repo     iface.Repo
	Host     iface.CodeHost
	Writer   frontmatter.Writer
	Out, Err io.Writer
}

// Build is one clear_build <slug> <why> <prs>. PRs is failed_build's gh list, JSON, "" read as [].
// Src is the story's repo and Worktree its worktree path, which the caller resolves: repo_dir of the
// repo internal/reconcile's FMGone reads, and worktree_for. Drop is CLOSE_DROP (close --drop).
type Build struct {
	Slug, Why, PRs string
	Src, Worktree  string
	Drop           bool
}

// clearPR is one PR of failed_build's list, by the fields clear_build reads.
type clearPR struct {
	URL        string `json:"url"`
	State      string `json:"state"`
	HeadRefOid string `json:"headRefOid"`
}

// clearRun is one Clear: its deps, its build and the story's branch.
type clearRun struct {
	d      Deps
	b      Build
	branch string
}

// Clear is clear_build, rule for rule, in the story's repo: its worktree (worktree remove --force),
// a prune, then story/<slug>; each OPEN PR of the list closed unmerged with a comment saying Why, in
// one gh pr close; then story/<slug> on origin when ls-remote finds it. With Drop, each step that
// succeeds prints its dropped: line on Out, with the head SHA of each branch, read before it goes, and
// each PR's. A step that fails says so on Err and the rest still run; git's and gh's own stderr pass
// to Err too, but ls-remote's. A held child (held_by:) then loses held_by: and prs: in one Set, and
// kept: goes in another. Its error is a Set's, bash's die text without "swarm: ", after which bash
// exits 1. A story that is no longer on the board has no hold left to lose.
func Clear(d Deps, b Build) error {
	c := clearRun{d: d, b: b, branch: clearBranch + b.Slug}
	c.worktree()
	// A worktree whose directory went by hand is still registered, and would keep the branch.
	if !c.step("worktree", "prune") {
		c.fail("could not prune " + b.Src + "'s worktrees")
	}
	c.localBranch()
	c.closePRs()
	c.originBranch()
	return c.hold()
}

// worktree removes the story's worktree, when it is there.
func (c clearRun) worktree() {
	wt := c.b.Worktree
	if !c.exists(wt) {
		return
	}
	if !c.step("worktree", "remove", "--force", wt) {
		c.fail("could not remove " + wt)
	}
	if c.b.Drop && !c.exists(wt) {
		c.say("dropped: the worktree " + wt)
	}
}

// localBranch deletes story/<slug> in the repo, when rev-parse finds it. A rev-parse cut at its bound
// fails the step, so the branch it may have is said to be kept.
func (c clearRun) localBranch() {
	failed := "could not delete " + c.branch + " in " + c.b.Src
	res, ok := c.git("rev-parse", "-q", "--verify", clearHeads+c.branch)
	_, _ = io.WriteString(c.d.Err, res.Stderr)
	if res.TimedOut {
		c.fail(failed)
		return
	}
	if !ok {
		return
	}
	sha := strings.TrimRight(res.Stdout, "\n")
	if !c.step("branch", "-q", "-D", c.branch) {
		c.fail(failed)
		return
	}
	if c.b.Drop {
		c.say("dropped: " + c.branch + " in " + c.b.Src + ", head " + sha)
	}
}

// closePRs closes each OPEN PR of the list. A list that is not JSON closes none, and says so, where
// bash's json printed Python's traceback.
func (c clearRun) closePRs() {
	text := c.b.PRs
	if text == "" {
		text = "[]"
	}
	var prs []clearPR
	if err := json.Unmarshal([]byte(text), &prs); err != nil {
		c.fail("could not read the PR list, so no PR was closed: " + err.Error())
		return
	}
	for _, p := range prs {
		if p.State != clearOpen || p.URL == "" {
			continue
		}
		if !c.closePR(p.URL) {
			c.fail("gh could not close " + p.URL)
			continue
		}
		if c.b.Drop {
			shown, restore := p.HeadRefOid, p.HeadRefOid
			if shown == "" {
				shown, restore = "unknown", "<sha>"
			}
			c.say("dropped: " + p.URL + ", closed unmerged, head " + shown + " (git push origin " + restore + ":" +
				clearHeads + c.branch + " and reopen it to restore)")
		}
	}
}

// closePR is gh pr close <url> --comment <why's sentence>, its stdout dropped and its stderr on Err,
// within ClearGHSeconds. It reports whether gh exited 0 in time: a gh cut short, killed or not started
// has Exit -1 (iface.GhResult).
func (c clearRun) closePR(url string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), ClearGHSeconds*time.Second)
	defer cancel()
	res := c.d.Host.Run(ctx, "pr", "close", url, "--comment",
		"swarm.sh close: "+c.b.Why+", so this PR is closed unmerged and the next build starts fresh.")
	_, _ = c.d.Err.Write(res.Stderr)
	return res.Exit == 0
}

// originBranch deletes story/<slug> on origin, when ls-remote finds it there. ls-remote's stderr is
// dropped, as bash's 2>/dev/null drops it. An ls-remote cut at its bound fails the step, so the branch
// origin may have is said to be kept.
func (c clearRun) originBranch() {
	failed := "could not delete " + c.branch + " on origin"
	res, ok := c.git("ls-remote", "--exit-code", "origin", clearHeads+c.branch)
	if res.TimedOut {
		c.fail(failed)
		return
	}
	if !ok {
		return
	}
	sha := res.Stdout
	if i := strings.IndexAny(sha, clearSpace); i >= 0 {
		sha = sha[:i]
	}
	if !c.step("push", "-q", "origin", "--delete", c.branch) {
		c.fail(failed)
		return
	}
	if c.b.Drop {
		c.say("dropped: " + c.branch + " on origin, head " + sha)
	}
}

// hold takes a held child's hold off with the build: held_by: and the prs: line the hold kept, in one
// Set, then kept: in another.
func (c clearRun) hold() error {
	r := c.d.Writer.Reader
	item := r.Board + clearStories + c.b.Slug + clearItem
	if !r.Store.IsFile(item) {
		return nil
	}
	if c.has(item, clearHeldBy) {
		if err := c.d.Writer.Set(item, []frontmatter.Pair{{Key: clearHeldBy}, {Key: clearPRs}}); err != nil {
			return err
		}
	}
	if !c.has(item, clearKept) {
		return nil
	}
	return c.d.Writer.Set(item, []frontmatter.Pair{{Key: clearKept}})
}

// has is [[ -n "$(get_fm <item> <key>)" ]]: whether get_fm gives a value past its newlines. A read
// that fails prints its die on Err and reads as no value, as a die inside $( ) ends only the $( ).
func (c clearRun) has(item, key string) bool {
	out, _, err := c.d.Writer.GetFM(item, key)
	if err != nil {
		_, _ = io.WriteString(c.d.Err, clearDie+err.Error()+"\n")
		return false
	}
	return len(bytes.TrimRight(out, "\n")) > 0
}

// git runs git -C Src args within ClearGitSeconds, and reports whether it exited 0 in time. A git that
// could not start gives an empty result, as a bash git not found prints nothing on stdout.
func (c clearRun) git(args ...string) (iface.GitResult, bool) {
	res, err := c.d.Repo.Run(iface.GitCall{Dir: c.b.Src, Bound: ClearGitSeconds * time.Second, Args: args})
	if err != nil {
		return iface.GitResult{}, false
	}
	return res, !res.TimedOut && res.Code == 0
}

// step is git args with its stdout on Out and its stderr on Err, as bash left them on the terminal. It
// reports whether git exited 0 in time.
func (c clearRun) step(args ...string) bool {
	res, ok := c.git(args...)
	_, _ = io.WriteString(c.d.Out, res.Stdout)
	_, _ = io.WriteString(c.d.Err, res.Stderr)
	return ok
}

// exists is [[ -e <path> ]]: whether path, its symlinks followed, is there.
func (c clearRun) exists(path string) bool {
	_, err := c.d.Writer.Store.Stat(path)
	return err == nil
}

// say prints line on Out.
func (c clearRun) say(line string) {
	_, _ = io.WriteString(c.d.Out, line+"\n")
}

// fail prints `swarm: <slug>: <text>` on Err, the line of a step that failed.
func (c clearRun) fail(text string) {
	_, _ = io.WriteString(c.d.Err, clearDie+c.b.Slug+": "+text+"\n")
}
