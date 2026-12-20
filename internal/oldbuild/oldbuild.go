// Package oldbuild is old_build_hold and clear_old_build (bin/lib/build.sh), once bash's: what keeps a
// story's old build (its worktree, its story/<slug> branch, or both) from being cleared for a new
// start, and the clear. Nothing runs it yet: story-port wires it into the story command.
//
// internal/tidy's Worktrees makes near-equal checks, in its own words and order, so the two share no
// code.
package oldbuild

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The bounds on each run. Bash ran these with none; a run cut at its bound reads as one that failed,
// which keeps the build.
const (
	oldbuildGitBound   = 2 * time.Minute
	oldbuildHerdrBound = 10 * time.Second
	oldbuildGHBound    = 60 * time.Second
)

// The git names the checks read.
const (
	oldbuildBranch     = "story/"
	oldbuildReview     = "review-"
	oldbuildHeads      = "refs/heads/"
	oldbuildOrigin     = "refs/remotes/origin/"
	oldbuildPorcTree   = "worktree "
	oldbuildPorcLocked = "locked"
	oldbuildNoPane     = "-"
	oldbuildShortSHA   = 7
	oldbuildNoRef      = 1 // rev-parse -q --verify's exit for a ref that does not exist
)

// Deps is what Why and Clear run through: herdr, gh, git and the files.
type Deps struct {
	Herdr iface.AgentRunner
	Host  iface.CodeHost
	Repo  iface.Repo
	Store iface.Store
}

// Build is one story's old build: its slug, its repo, the base branch base_for fetched, and
// AGENT_NAME_MAX, which agent_name cuts a name to. Its worktree is worktree_for <src> <slug>.
type Build struct {
	Slug, Src, Base string
	NameMax         int
}

// Why is old_build_hold <slug> <src> <base>: what keeps b's old build from being cleared, as one
// phrase, or "" when nothing does. Checked in this order: herdr gives no agent list, or lists b's
// builder or review agent, in any project; herdr gives no pane list, or a pane is open in the worktree
// or a folder under it, by the path as named or resolved; git does not know the folder, or has it
// locked; git status fails in it or prints anything; its HEAD, or the branch's tip, is on neither
// origin/story/<slug> nor origin/<base>; src has no origin; gh cannot list the open PRs, or lists one.
// A read that fails or is cut at its bound keeps the build. An agent list that is not one, which bash
// read as no agent, keeps it too.
func Why(d Deps, b Build) string {
	wt := boardstate.WorktreeFor(b.Src, b.Slug)
	if why := d.agents(b); why != "" {
		return why
	}
	there := d.exists(wt)
	if there {
		if why := d.folder(b.Src, wt); why != "" {
			return why
		}
	}
	if why := d.tips(b, wt, there); why != "" {
		return why
	}
	return d.openPR(b)
}

// agents is why an agent of b's keeps it: herdr gave no agent list, or holds its builder or review
// agent with a pane.
func (d Deps) agents(b Build) string {
	const unread = "herdr gave no agent list, so whether its builder still runs is unknown"
	list, err := d.Herdr.Agents(oldbuildHerdrBound)
	if err != nil {
		return unread
	}
	for _, n := range []string{b.Slug, oldbuildReview + b.Slug} {
		n = agentnames.Cut(n, b.NameMax)
		pane, err := agentnames.Field(list, nil, agentnames.Query{Name: n, Field: agentnames.FieldPane, Any: true})
		if err != nil {
			return unread
		}
		if pane != "" {
			return "agent " + n + " is still in herdr (swarm.sh close " + n + " once it is done)"
		}
	}
	return ""
}

// folder is why the worktree folder wt, which is there, keeps the build: a pane open in it, git not
// knowing it or having it locked, or git status failing or printing anything.
func (d Deps) folder(src, wt string) string {
	real := wt
	if p, err := d.Store.RealPath(wt); err == nil {
		real = p
	}
	out, err := d.Herdr.Panes(oldbuildHerdrBound)
	var panes [][2]string
	if err == nil {
		panes, err = oldbuildPanes(out)
	}
	if err != nil {
		return "herdr gave no pane list, so whether a pane is open in " + wt + " is unknown"
	}
	for _, p := range panes {
		if oldbuildUnder(p[1], wt) || oldbuildUnder(p[1], real) {
			return "pane " + p[0] + " is open in " + wt
		}
	}
	switch locked, known := d.locked(src, wt, real); {
	case !known:
		return wt + " is no worktree git knows (remove it by hand)"
	case locked:
		return wt + " is locked (git worktree unlock it first)"
	}
	got, err := d.git(wt, "status", "--porcelain")
	switch {
	case !oldbuildOK(got, err):
		return "git status fails in " + wt
	case strings.TrimRight(got.Stdout, "\n") != "":
		return wt + " has uncommitted work"
	}
	return ""
}

// locked reads git worktree list --porcelain in src: known is whether it lists wt, as named (a) or
// resolved (b), and locked whether that entry is locked. A list git fails to give knows nothing.
func (d Deps) locked(src, a, b string) (locked, known bool) {
	got, err := d.git(src, "worktree", "list", "--porcelain")
	if !oldbuildOK(got, err) {
		return false, false
	}
	on := false
	for line := range strings.SplitSeq(got.Stdout, "\n") {
		if p, ok := strings.CutPrefix(line, oldbuildPorcTree); ok {
			on = p == a || p == b
			known = known || on
		}
		if on && strings.HasPrefix(line, oldbuildPorcLocked) {
			locked = true
		}
	}
	return locked, known
}

// tips is why a commit keeps the build: the worktree's HEAD (when it is there) or the local branch's
// tip is on neither origin's story branch nor its base. No local branch is no tip to check; a read of
// it that fails other than that, or is cut, checks an empty tip, which keeps it.
func (d Deps) tips(b Build, wt string, there bool) string {
	if there {
		if why := d.onOrigin(b, "worktree", d.tip(d.git(wt, "rev-parse", "-q", "--verify", "HEAD"))); why != "" {
			return why
		}
	}
	got, err := d.git(b.Src, "rev-parse", "-q", "--verify", oldbuildHeads+oldbuildBranch+b.Slug)
	if err == nil && !got.TimedOut && got.Code == oldbuildNoRef {
		return ""
	}
	return d.onOrigin(b, "branch", d.tip(got, err))
}

// tip is what rev-parse printed, or "" when it failed.
func (d Deps) tip(got iface.GitResult, err error) string {
	if !oldbuildOK(got, err) {
		return ""
	}
	return strings.TrimRight(got.Stdout, "\n")
}

// onOrigin is why tip, the tip of b's what (its worktree or branch), keeps it: it is empty, or on
// neither origin/story/<slug> nor origin/<base>.
func (d Deps) onOrigin(b Build, what, tip string) string {
	branch := oldbuildBranch + b.Slug
	if tip != "" && (d.ok(b.Src, "merge-base", "--is-ancestor", tip, oldbuildOrigin+branch) ||
		d.ok(b.Src, "merge-base", "--is-ancestor", tip, oldbuildOrigin+b.Base)) {
		return ""
	}
	return "its " + what + " has commits not on origin (" + tip[:min(len(tip), oldbuildShortSHA)] +
		" is on neither origin/" + branch + " nor origin/" + b.Base + ")"
}

// openPR is why b's branch keeps it on GitHub: src has no origin, or gh cannot list the open PRs on
// it, or lists one.
func (d Deps) openPR(b Build) string {
	branch := oldbuildBranch + b.Slug
	got, err := d.git(b.Src, "remote", "get-url", "origin")
	if !oldbuildOK(got, err) {
		return b.Src + " has no origin"
	}
	ctx, cancel := context.WithTimeout(context.Background(), oldbuildGHBound)
	defer cancel()
	res := d.Host.Run(ctx, "pr", "list", "-R", strings.TrimRight(got.Stdout, "\n"), "--head", branch,
		"--state", "open", "--json", "url", "--jq", ".[0].url // empty")
	if res.Exit != 0 || res.CutShort {
		return "gh could not list the open PRs, so whether " + branch + " has one is unknown"
	}
	if pr := strings.TrimRight(string(res.Stdout), "\n"); pr != "" {
		return branch + " has an open PR, " + pr
	}
	return ""
}

// Clear is clear_old_build <slug> <src>, for a build Why found nothing keeping: git worktree remove
// (never --force, so git refuses a worktree that gained changes since), git worktree prune, then the
// local story/<slug>. It gives the line saying what it removed. When git refuses a step, or a step is
// cut at its bound, the error is the refusal and nothing more is removed; the start must not go on.
// origin's story/<slug>, if GitHub kept it, stays.
func Clear(d Deps, b Build) (string, error) {
	wt := boardstate.WorktreeFor(b.Src, b.Slug)
	branch := oldbuildBranch + b.Slug
	var gone []string
	if d.exists(wt) {
		if got, err := d.git(b.Src, "worktree", "remove", wt); !oldbuildOK(got, err) {
			return "", errors.New(b.Slug + ": could not remove its old worktree " + wt + ": " + oldbuildFirst(got, err) + "; nothing was started")
		}
		gone = append(gone, "its worktree "+wt)
	}
	// A worktree folder removed by hand leaves git's record of it, which keeps the branch from deletion.
	_, _ = d.git(b.Src, "worktree", "prune")
	there, err := d.dropBranch(b.Src, branch)
	if err != nil {
		return "", errors.New(b.Slug + ": could not delete its old branch " + branch + ": " + err.Error() + "; nothing was started")
	}
	if there {
		gone = append(gone, "its branch "+branch)
	}
	what := strings.Join(gone, " and ")
	if what == "" {
		what = "none here, only origin/" + branch
	}
	return b.Slug + ": cleared its old build (" + what + "): nothing uncommitted, every commit on origin, no open PR; starting it afresh", nil
}

// dropBranch deletes the local branch in src when it is there, and says whether it was. A show-ref
// that exits non-zero within its bound finds none; one cut at it, and a branch -D that fails, give
// why as the error.
func (d Deps) dropBranch(src, branch string) (bool, error) {
	got, err := d.git(src, "show-ref", "-q", "--verify", oldbuildHeads+branch)
	if err == nil && !got.TimedOut && got.Code != 0 {
		return false, nil
	}
	if oldbuildOK(got, err) {
		got, err = d.git(src, "branch", "-q", "-D", branch)
	}
	if !oldbuildOK(got, err) {
		return false, errors.New(oldbuildFirst(got, err))
	}
	return true, nil
}

// exists is bash's [[ -e p ]]: p, its symlinks followed, is there.
func (d Deps) exists(p string) bool {
	_, err := d.Store.Stat(p)
	return err == nil
}

// git runs git -C dir args under oldbuildGitBound.
func (d Deps) git(dir string, args ...string) (iface.GitResult, error) {
	return d.Repo.Run(iface.GitCall{Dir: dir, Bound: oldbuildGitBound, Args: args})
}

// ok is whether git -C dir args exited 0 within its bound.
func (d Deps) ok(dir string, args ...string) bool {
	return oldbuildOK(d.git(dir, args...))
}

// oldbuildOK is whether a git run started and exited 0 within its bound.
func oldbuildOK(got iface.GitResult, err error) bool {
	return err == nil && !got.TimedOut && got.Code == 0
}

// oldbuildFirst is why a git run failed, as bash's ${err%%$'\n'*} of its 2>&1 gives it: the first line
// of what it printed. A git that could not start, or was cut at its bound, says that.
func oldbuildFirst(got iface.GitResult, err error) string {
	switch {
	case err != nil:
		return err.Error()
	case got.TimedOut:
		return "git ran past its " + oldbuildGitBound.String() + " bound"
	}
	first, _, _ := strings.Cut(strings.TrimRight(got.Stdout+got.Stderr, "\n"), "\n")
	return first
}

// oldbuildUnder is whether the folder cwd is p or under it; an empty cwd is in none.
func oldbuildUnder(cwd, p string) bool {
	return cwd != "" && (cwd == p || strings.HasPrefix(cwd, p+"/"))
}

// oldbuildPanes is each pane in herdr's pane list: its id (- for none) and its cwd less trailing
// slashes, as old_build_hold's json read them. The error is for a list with no result.panes, or one
// whose pane is no object or holds a pane_id or cwd that is no string, which bash's json raised on or
// read in a way it was never written for.
func oldbuildPanes(out []byte) ([][2]string, error) {
	var list struct {
		Result struct {
			Panes *[]*struct {
				Pane *string `json:"pane_id"`
				Cwd  *string `json:"cwd"`
			} `json:"panes"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	if list.Result.Panes == nil {
		return nil, errors.New("herdr's pane list has no result.panes")
	}
	var got [][2]string
	for _, p := range *list.Result.Panes {
		if p == nil {
			return nil, errors.New("herdr's pane list holds a pane that is no object")
		}
		id, cwd := oldbuildNoPane, ""
		if p.Pane != nil && *p.Pane != "" {
			id = *p.Pane
		}
		if p.Cwd != nil {
			cwd = strings.TrimRight(*p.Cwd, "/")
		}
		got = append(got, [2]string{id, cwd})
	}
	return got, nil
}
