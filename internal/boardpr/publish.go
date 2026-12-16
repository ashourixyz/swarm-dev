package boardpr

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// PublishIn is what Publish is handed: board PR Name's Worktree on Branch, and Base, the base branch's
// name, which the PR opens against; the PR's Title and BodyFile, which gh reads; the brief's Trailers,
// the lines that close the commit's message, as brief_trailers' $(...) gave them (empty for none);
// SignCommits, sign_commits = true; and SplitDir, the epic's .swarm folder that Checks gave a split's
// board PR, empty for any other.
type PublishIn struct {
	Worktree, Base, Branch, Name, Title, BodyFile, Trailers string
	SignCommits                                             bool
	SplitDir                                                string
}

// publishOpen is the state gh gives a PR still open.
const publishOpen = "OPEN"

// publishFields are the fields gh pr list gives of each PR on the branch.
const publishFields = "state,url,headRefOid"

// publishAnswered is the highest exit board_ancestor takes as git's answer: past it, a kill or a cut
// at the bound, it cannot tell.
const publishAnswered = 128

// publishStaged is diff --cached --quiet's exit when the index has changes to commit; past it, git
// could not tell.
const publishStaged = 1

// publishSplitFile is the file in a split's folder that keeps its board PR's day and URL.
const publishSplitFile = "split-pr"

// publishDay is date +%F's form.
const publishDay = "2006-01-02"

// Publish is board_pr open's commit, push and PR (bin/lib/lifecycle.sh, from its remote get-url to its
// split-pr write), and gives the PR's URL. In bash's order: origin's URL, whose failure is a Bare as
// under set -e; the PRs on the branch, from gh pr list; with none open, the refusal of a PR this
// branch already had (publishGone); add -A, whose failure is a Bare; a commit when the index holds
// changes; the push; with no PR open, gh pr create, whose last stdout line is the URL; and, for a
// split, the split-pr line (publishSplit). A failed step makes no later call: a failed push opens no
// PR. Each Refusal carries the failing call's stderr; a call that went on writes its stderr to
// d.Stderr, as bash let it through. gh and the push run under NetBound, the other git calls under
// LocalBound; the body file goes to gh unread. Under -q, add, commit and push print nothing on stdout,
// and git sends a hook's stdout to stderr, so no stdout of theirs is kept.
func (d Deps) Publish(in PublishIn) (string, error) {
	remote := d.git(d.LocalBound, d.Project, "remote", "get-url", "origin")
	if remote.Code != 0 {
		return "", Bare{Stderr: remote.Stderr, Code: remote.Code}
	}
	_, _ = io.WriteString(d.Stderr, remote.Stderr)
	repo := strings.TrimRight(remote.Stdout, "\n")
	list := d.gh(d.NetBound, "pr", "list", "-R", repo, "--head", in.Branch, "--state", "all", "--json", publishFields)
	if list.Exit != 0 {
		return "", Refusal{Text: "board-pr: gh cannot list the PRs on " + in.Branch, Stderr: string(list.Stderr)}
	}
	_, _ = d.Stderr.Write(list.Stderr)
	var prs []struct{ State, URL, HeadRefOid string }
	if err := json.Unmarshal(list.Stdout, &prs); err != nil {
		// bash's json helper failed here with python's traceback, which stopped it under set -e.
		return "", Bare{Stderr: "gh pr list gave no list of PRs: " + err.Error() + "\n", Code: 1}
	}
	// The first open PR's URL, its trailing newlines dropped by url="$(...)", so one of only newlines
	// counts as none.
	url := ""
	for _, p := range prs {
		if p.State == publishOpen {
			url = strings.TrimRight(p.URL, "\n")
			break
		}
	}
	if url == "" {
		var heads []string
		for _, p := range prs {
			heads = append(heads, strings.Fields(p.HeadRefOid)...)
		}
		if err := d.publishGone(in, heads); err != nil {
			return "", err
		}
	}
	if err := d.publishCommit(in); err != nil {
		return "", err
	}
	push := d.git(d.NetBound, in.Worktree, "push", "-q", "-u", "origin", in.Branch)
	if push.Code != 0 {
		return "", Refusal{Text: "board-pr: cannot push " + in.Branch, Stderr: push.Stderr}
	}
	_, _ = io.WriteString(d.Stderr, push.Stderr)
	if url == "" {
		made := d.gh(d.NetBound, "pr", "create", "-R", repo, "--base", in.Base, "--head", in.Branch, "--title", in.Title,
			"--body-file", in.BodyFile)
		if made.Exit != 0 {
			return "", Refusal{Text: "board-pr: gh pr create failed for " + in.Branch, Stderr: string(made.Stderr)}
		}
		_, _ = d.Stderr.Write(made.Stderr)
		url = string(made.Stdout)
	}
	// url="$(...)" drops the trailing newlines, then ${url##*$'\n'} keeps the last line.
	url = strings.TrimRight(url, "\n")
	url = url[strings.LastIndexByte(url, '\n')+1:]
	return url, d.publishSplit(in.SplitDir, url)
}

// publishGone refuses once the branch's PR has merged or closed: the branch still holds its commits,
// which a new PR would apply again (squashed) or mix in. A PR is this branch's when its head, one of
// heads, is in HEAD's history and not in the branch's start: the oldest entry of its reflog, the last
// line git reflog prints, or origin/<base> when the reflog is gone or empty. An earlier use of the
// name merged before that start. A reflog read that fails stops bash under set -e and pipefail, its
// stderr sent to /dev/null: a Bare with none.
func (d Deps) publishGone(in PublishIn, heads []string) error {
	reflog := d.git(d.LocalBound, in.Worktree, "reflog", "--format=%H", "refs/heads/"+in.Branch)
	if reflog.Code != 0 {
		return Bare{Code: reflog.Code}
	}
	// tail -1 of what git printed, then $(...)'s trailing newline dropped.
	tip := strings.TrimSuffix(reflog.Stdout, "\n")
	if tip = tip[strings.LastIndexByte(tip, '\n')+1:]; tip == "" {
		tip = startFrom + in.Base
	}
	for _, head := range heads {
		ours, err := d.publishAncestor(in, head, "HEAD")
		if err != nil {
			return err
		}
		if !ours {
			continue
		}
		before, err := d.publishAncestor(in, head, tip)
		if err != nil {
			return err
		}
		if !before {
			return Refusal{Text: "board-pr: the PR on " + in.Branch + " has merged or closed; run swarm.sh board-pr done " +
				in.Name + ", then start again"}
		}
	}
	return nil
}

// publishAncestor is board_ancestor: whether commit is an ancestor of rev in the worktree. git saying
// not, or failing to read it (a PR head this clone never fetched, exit 128; one that did not start,
// within's 127), is false; a read killed or cut at its bound refuses, so the check is never decided on
// a guess. git's stderr went to /dev/null.
func (d Deps) publishAncestor(in PublishIn, commit, rev string) (bool, error) {
	got := d.git(d.LocalBound, in.Worktree, "merge-base", "--is-ancestor", commit, rev)
	if got.Code > publishAnswered {
		return false, Refusal{Text: "board-pr: cannot tell whether the PR on " + in.Branch + " has merged or closed"}
	}
	return got.Code == 0, nil
}

// publishCommit adds every change in the worktree, a failure there a Bare as under set -e, then
// commits when the index holds changes: the title, a blank line and the trailers when there are any,
// signed with -S under SignCommits.
func (d Deps) publishCommit(in PublishIn) error {
	add := d.git(d.LocalBound, in.Worktree, "add", "-A")
	if add.Code != 0 {
		return Bare{Stderr: add.Stderr, Code: add.Code}
	}
	_, _ = io.WriteString(d.Stderr, add.Stderr)
	staged := d.git(d.LocalBound, in.Worktree, "diff", "--cached", "--quiet")
	if staged.Code > publishStaged {
		return Refusal{Text: "board-pr: cannot tell whether " + in.Worktree + " has changes to commit", Stderr: staged.Stderr}
	}
	_, _ = io.WriteString(d.Stderr, staged.Stderr)
	if staged.Code != publishStaged {
		return nil
	}
	msg := in.Title
	if in.Trailers != "" {
		msg += "\n\n" + in.Trailers
	}
	args := []string{"commit", "-q"}
	if in.SignCommits {
		args = append(args, "-S")
	}
	commit := d.git(d.LocalBound, in.Worktree, append(args, "-m", msg)...)
	if commit.Code != 0 {
		return Refusal{Text: "board-pr: the commit failed in " + in.Worktree, Stderr: commit.Stderr}
	}
	_, _ = io.WriteString(d.Stderr, commit.Stderr)
	return nil
}

// publishSplit writes a split's board PR, its day and URL, to <dir>/split-pr, so flow's split block
// shows every split, a clean one too. A file that already holds the URL anywhere is kept, so a second
// open of the same PR keeps the first day: grep -qsF's match, a line holding it, which for a URL of
// one line is the file holding it, and for an empty URL a file with any line. A file that cannot be
// read matches nothing, as -s had it. The day is date +%F's, the real local date, which no test pin
// of the clock moves, so clock.Real. A write that fails stops bash under set -e: a Bare.
func (d Deps) publishSplit(dir, url string) error {
	if dir == "" {
		return nil
	}
	file := dir + "/" + publishSplitFile
	if held, err := d.Store.ReadFile(file); err == nil && len(held) > 0 && bytes.Contains(held, []byte(url)) {
		return nil
	}
	line := clock.Real().Format(publishDay) + "\t" + url + "\n"
	if err := d.Store.WriteFile(file, []byte(line)); err != nil {
		return Bare{Stderr: err.Error() + "\n", Code: 1}
	}
	return nil
}
