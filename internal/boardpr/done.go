package boardpr

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/base"
)

// The PR states done reads: an open PR stops it, and a closed one, with none merged, is a plan's
// that leaves its critic's answer behind.
const (
	doneOpen   = "OPEN"
	doneClosed = "CLOSED"
	doneMerged = "MERGED"
)

// doneShortLen is how much of a commit a refusal names, as ${tip:0:7}.
const doneShortLen = 7

// doneCritic is a plan's critic answer, .swarm/<hld or epic>/critic.json.
const (
	doneCriticDir  = ".swarm/"
	doneCriticFile = "/critic.json"
)

// doneLocked is the file git worktree lock makes in a worktree's git dir.
const doneLocked = "/locked"

// doneSpace is [[:space:]], which ends origin's tip in ls-remote's line.
const doneSpace = " \t\n\v\f\r"

// The lines of git worktree list --porcelain done reads: a worktree's path, then the branch it is on.
const (
	doneTreeLine   = "worktree "
	doneBranchLine = "branch refs/heads/"
)

// donePR is one PR of gh pr list --json state,headRefOid.
type donePR struct {
	State      string `json:"state"`
	HeadRefOid string `json:"headRefOid"`
}

// Done is board_pr done: once the PR on the tip of board/<name> has merged or closed, or, with no PR,
// when the branch has no commit past the base, it deletes the branch on origin, then the worktree and
// the branch here. For a plan PR that closed unmerged it also removes .swarm/<hld or epic>/critic.json
// when that is no newer, in whole seconds, than the tip's commit. It checks everything before it
// removes anything, in bash's order, and deletes origin's branch first: that delete can fail (the
// lease, a protected branch), and the local state then stays for the next run.
//
// It gives what bash printed on stdout, the removed line last, and what it had printed when it stops.
// A stop is a Refusal for each die; a Bare where bash ran a step bare under set -e: the base read, the
// worktree list, worktree prune, branch -D and the rm of critic.json.
func (d Deps) Done(name string) (string, error) {
	if err := d.checkName(name); err != nil {
		return "", err
	}
	wt, b := d.worktree(name), branchOf(name)
	got := d.git(d.LocalBound, d.Project, "remote", "get-url", "origin")
	if got.Code != 0 {
		return "", Refusal{Text: "board-pr: " + d.Project + " has no origin", Stderr: got.Stderr}
	}
	_, _ = io.WriteString(d.Stderr, got.Stderr)
	tip, rtip, err := d.doneTips(b)
	if err != nil {
		return "", err
	}
	prs, err := d.donePRs(doneTrim(got.Stdout), b, tip)
	if err != nil {
		return "", err
	}
	if prs == "" {
		if err := d.donePast(b, tip); err != nil {
			return "", err
		}
	}
	if err := d.doneTree(wt, b); err != nil {
		return "", err
	}
	if err := d.doneElsewhere(wt, b); err != nil {
		return "", err
	}
	return d.doneRemove(wt, b, rtip, d.doneCriticOf(name, wt, tip, prs))
}

// doneTips is the branch's tip here and on origin's, "" where it has none. A read that cannot say
// (rev-parse past its exit 1, ls-remote failing) refuses, as done would otherwise drop a branch it
// never compared; so do origin's tip moved past ours and no branch at all. tip falls back to origin's.
func (d Deps) doneTips(b string) (tip, rtip string, err error) {
	got := d.git(d.LocalBound, d.Project, "rev-parse", "-q", "--verify", "refs/heads/"+b)
	if got.Code > startNoRef {
		return "", "", Refusal{Text: "board-pr: cannot tell whether " + b + " is here", Stderr: got.Stderr}
	}
	_, _ = io.WriteString(d.Stderr, got.Stderr)
	tip = doneTrim(got.Stdout)
	got = d.git(d.NetBound, d.Project, "ls-remote", "origin", "refs/heads/"+b)
	if got.Code != 0 {
		return "", "", Refusal{Text: "board-pr: cannot tell whether origin has " + b, Stderr: got.Stderr}
	}
	_, _ = io.WriteString(d.Stderr, got.Stderr)
	rtip = doneTrim(got.Stdout)
	if i := strings.IndexAny(rtip, doneSpace); i >= 0 {
		rtip = rtip[:i]
	}
	if rtip != "" && tip != "" && rtip != tip {
		return "", "", Refusal{Text: "board-pr: origin's " + b + " is at " + doneShort(rtip) + ", not " + doneShort(tip) +
			" here; pull it into the worktree, or delete it there"}
	}
	if tip == "" {
		tip = rtip
	}
	if tip == "" {
		return "", "", Refusal{Text: "board-pr: there is no " + b + " here or on origin"}
	}
	return tip, rtip, nil
}

// donePRs is what bash's json read of gh pr list gave: OPEN when any PR on the branch is open, else
// the states of the PRs on tip, joined by spaces (an earlier use of the name leaves its PR behind). An
// open PR refuses; so does gh failing, or output that is no JSON list of PRs.
func (d Deps) donePRs(url, b, tip string) (string, error) {
	got := d.gh(d.NetBound, "pr", "list", "-R", url, "--head", b, "--state", "all", "--json", "state,headRefOid")
	var prs *[]donePR
	if got.Exit != 0 || json.Unmarshal(got.Stdout, &prs) != nil || prs == nil {
		return "", Refusal{Text: "board-pr: gh cannot list the PRs on " + b, Stderr: string(got.Stderr)}
	}
	_, _ = d.Stderr.Write(got.Stderr)
	var states []string
	for _, p := range *prs {
		if p.State == doneOpen {
			return "", Refusal{Text: "board-pr: the PR on " + b + " is still open"}
		}
		if p.HeadRefOid == tip {
			states = append(states, p.State)
		}
	}
	return doneTrim(strings.Join(states, " ")), nil
}

// donePast refuses a branch with no PR on its tip unless it has nothing past the base: a start that was
// abandoned. A rev-list that fails reads as commits past it. The base read stops it as set -e stopped
// bash, a Bare carrying the _base entry's die line.
func (d Deps) donePast(b, tip string) error {
	var out bytes.Buffer
	branch, err := base.Pick(base.Input{Repo: d.Repo, Dir: d.Project, Branches: d.BaseBranches, Stdout: &out, Stderr: &out})
	if err != nil {
		return Bare{Stderr: out.String() + startDiePrefix + err.Error() + "\n", Code: 1}
	}
	_, _ = io.WriteString(d.Stderr, out.String())
	got := d.git(d.LocalBound, d.Project, "rev-list", startFrom+branch+".."+tip)
	if got.Code != 0 || doneTrim(got.Stdout) != "" {
		return Refusal{Text: "board-pr: no PR on " + b + " has its tip " + doneShort(tip) + ", and it has commits past " +
			startFrom + branch + "; open it first"}
	}
	return nil
}

// doneTree refuses, when wt is there, a wt that is not on b, has uncommitted changes or is locked. A
// status or git dir git cannot read refuses too, since origin's branch goes before the worktree.
func (d Deps) doneTree(wt, b string) error {
	if _, err := d.Store.Stat(wt); err != nil {
		return nil
	}
	if doneTrim(d.git(d.LocalBound, wt, "symbolic-ref", "-q", "--short", "HEAD").Stdout) != b {
		return Refusal{Text: "board-pr: " + wt + " is not a worktree on " + b + "; it is left alone"}
	}
	got := d.git(d.LocalBound, wt, "status", "--porcelain", "--untracked-files=all")
	if got.Code != 0 {
		return Refusal{Text: "board-pr: cannot tell whether " + wt + " has uncommitted changes", Stderr: got.Stderr}
	}
	_, _ = io.WriteString(d.Stderr, got.Stderr)
	if doneTrim(got.Stdout) != "" {
		return Refusal{Text: "board-pr: " + wt + " has uncommitted changes"}
	}
	got = d.git(d.LocalBound, wt, "rev-parse", "--absolute-git-dir")
	if got.Code != 0 {
		return Refusal{Text: "board-pr: cannot tell whether " + wt + " is locked", Stderr: got.Stderr}
	}
	_, _ = io.WriteString(d.Stderr, got.Stderr)
	if _, err := d.Store.Stat(doneTrim(got.Stdout) + doneLocked); err == nil {
		return Refusal{Text: "board-pr: " + wt + " is locked; git worktree unlock it first"}
	}
	return nil
}

// doneElsewhere refuses b checked out anywhere but wt, the main checkout too, where branch -D would
// fail: the first worktree git worktree list --porcelain names on it, as bash's awk found it. A list
// that fails stops it bare, as the pipeline did under set -e and pipefail.
func (d Deps) doneElsewhere(wt, b string) error {
	got := d.git(d.LocalBound, d.Project, "worktree", "list", "--porcelain")
	if got.Code != 0 {
		return Bare{Stderr: got.Stderr, Code: got.Code}
	}
	_, _ = io.WriteString(d.Stderr, got.Stderr)
	p := ""
	for line := range strings.SplitSeq(got.Stdout, "\n") {
		if rest, ok := strings.CutPrefix(line, doneTreeLine); ok {
			p = rest
		}
		if line != doneBranchLine+b || p == wt {
			continue
		}
		if at := doneTrim(p); at != "" {
			return Refusal{Text: "board-pr: " + b + " is checked out at " + at + "; switch that checkout off it first"}
		}
		return nil
	}
	return nil
}

// doneCriticOf is the critic answer a plan PR that closed unmerged leaves, .swarm/<x>/critic.json for
// plan-<x> or scope-<x>, which lead-stop's plan check would count as a plan still waiting on the user.
// It is that plan's only when it is a file no newer, in whole seconds, than tip's commit: a re-plan
// begun since writes a newer one, which stays. The kind is read from the worktree's board when the
// worktree is there, as open read it, else the main checkout's. It is "" for any other PR, and for a
// commit time git cannot give.
func (d Deps) doneCriticOf(name, wt, tip, prs string) string {
	states := " " + prs + " "
	if !strings.Contains(states, " "+doneClosed+" ") || strings.Contains(states, " "+doneMerged+" ") {
		return ""
	}
	dir := d.Project
	if fi, err := d.Store.Stat(wt); err == nil && fi.IsDir() {
		dir = wt
	}
	if rel := strings.TrimSuffix(d.BoardRel, "/"); rel != "" {
		dir += "/" + rel
	}
	if Kind(d.Store, name, dir) != kindPlan {
		return ""
	}
	_, x, _ := strings.Cut(name, "-")
	critic := doneCriticDir + x + doneCriticFile
	got := d.git(d.LocalBound, d.Project, "log", "-1", "--format=%ct", tip)
	ct, err := strconv.ParseInt(strings.TrimSpace(got.Stdout), 10, 64)
	if got.Code != 0 || err != nil || !d.Store.IsFile(d.Project+"/"+critic) {
		return ""
	}
	if fi, err := d.Store.Stat(d.Project + "/" + critic); err != nil || fi.ModTime().Unix() > ct {
		return ""
	}
	return critic
}

// doneRemove deletes b on origin when origin has it (at rtip, under a lease), then wt when it is
// there (refusing with git's first line), prunes, deletes b here when it is here, then critic (a path
// under the project, "" for none), and gives what bash printed on stdout, the removed line last.
func (d Deps) doneRemove(wt, b, rtip, critic string) (string, error) {
	var out strings.Builder
	if rtip != "" {
		got := d.git(d.NetBound, d.Project, "push", "-q", "--force-with-lease=refs/heads/"+b+":"+rtip, "origin", "--delete", b)
		out.WriteString(got.Stdout)
		if got.Code != 0 {
			return out.String(), Refusal{Text: "board-pr: cannot delete " + b + " on origin", Stderr: got.Stderr}
		}
		_, _ = io.WriteString(d.Stderr, got.Stderr)
	}
	if _, err := d.Store.Stat(wt); err == nil {
		if got := d.git(d.LocalBound, d.Project, "worktree", "remove", wt); got.Code != 0 {
			why, _, _ := strings.Cut(doneTrim(got.Stdout+got.Stderr), "\n")
			return out.String(), Refusal{Text: "board-pr: cannot remove " + wt + ": " + why}
		}
	}
	if err := d.doneBare(&out, "worktree", "prune"); err != nil {
		return out.String(), err
	}
	has, err := d.doneHas(b)
	if err == nil && has {
		err = d.doneBare(&out, "branch", "-q", "-D", b)
	}
	if err != nil {
		return out.String(), err
	}
	if critic == "" {
		return out.String() + "removed " + wt + " and " + b + "\n", nil
	}
	if err := d.Store.Remove(d.Project + "/" + critic); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return out.String(), Bare{Stderr: "rm: " + err.Error() + "\n", Code: 1}
	}
	return out.String() + "removed " + wt + ", " + b + " and " + critic + "\n", nil
}

// doneBare runs a local git step that bash ran bare under set -e, its stdout going to out: one that
// fails stops done as a Bare with git's stderr and exit.
func (d Deps) doneBare(out *strings.Builder, args ...string) error {
	got := d.git(d.LocalBound, d.Project, args...)
	out.WriteString(got.Stdout)
	if got.Code != 0 {
		return Bare{Stderr: got.Stderr, Code: got.Code}
	}
	_, _ = io.WriteString(d.Stderr, got.Stderr)
	return nil
}

// doneHas is local_has: whether b is here, show-ref's stderr going on to Stderr. A show-ref that fails
// past "no such ref" refuses ("cannot tell").
func (d Deps) doneHas(b string) (bool, error) {
	got := d.git(d.LocalBound, d.Project, "show-ref", "-q", "--verify", "refs/heads/"+b)
	if got.Code > startNoRef {
		return false, Refusal{Text: "board-pr: cannot tell whether " + b + " is here", Stderr: got.Stderr}
	}
	_, _ = io.WriteString(d.Stderr, got.Stderr)
	return got.Code == 0, nil
}

// doneTrim is s as a command substitution leaves it: every trailing newline dropped.
func doneTrim(s string) string { return strings.TrimRight(s, "\n") }

// doneShort is commit's first doneShortLen characters.
func doneShort(commit string) string { return commit[:min(len(commit), doneShortLen)] }
