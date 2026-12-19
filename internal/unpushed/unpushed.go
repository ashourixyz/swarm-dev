// Package unpushed is unpushed_work (bin/lib/lifecycle.sh), the check that keeps a close from
// clearing a build whose work origin does not have, with its helpers unpushed_count and missing_heads.
// Its caller resolves the story's repo and worktree, so it reads no front matter. Nothing here runs
// yet: close-clear-wire wires Unpushed to the adapters and the frame.
package unpushed

import (
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// GitBound is UNPUSHED_GIT_SECONDS: how long each of the check's git calls may run. bash's
// unpushed_work had no bound.
const GitBound = 120 * time.Second

// What Unpushed gives as lost when it cannot tell what is pushed: each says why, and reports work kept.
// unpushedBranchUnread is the Go's own, for a read of story/<slug> that fails or is cut; the rest are
// bash's.
const (
	unpushedBranchUnread   = "its branch story/%s could not be read by git, so whether its commits are pushed is not known"
	unpushedWorktreeUnread = "its worktree could not be read by git"
	unpushedHeadsUnread    = "origin's branches could not be read, so whether its commits are pushed is not known"
	unpushedCountFailed    = "git could not count its commits against origin's"
	unpushedFetchFailed    = "origin's branches this clone lacks could not be fetched, so whether its commits are pushed is not known"
	unpushedLost           = "%d commit(s) origin does not have, %d tracked file(s) changed and not committed, %d new file(s) not added"
)

// The words git's output and arguments share with the check.
const (
	unpushedBranchRef   = "refs/heads/story/"
	unpushedHeadsPrefix = "refs/heads/"
	unpushedRefspec     = ":*?[\\^~" // characters git refuses in a ref name; : and * make a refspec
	unpushedNew         = "??"       // status --porcelain's start of an untracked file's line
	unpushedNotNew      = '?'        // a line that does not start with it is a tracked file's change
	unpushedCommit      = "commit"
	unpushedMissing     = "missing"
	unpushedNoRef       = 1 // rev-parse -q --verify's exit for a ref that does not exist
)

// Deps are what the check reads through. Repo should start git in a group of its own (the git
// adapter's Group), so a cut ls-remote or fetch ends what it started too.
type Deps struct {
	Repo  iface.Repo
	Store iface.Store   // for whether the worktree is a folder, as bash's [[ -d ]] tests it
	Bound time.Duration // every git call's bound: GitBound
	// Stderr gets git's stderr from each call but ls-remote and the fetch, which bash sent to
	// /dev/null; nil drops it.
	Stderr io.Writer
}

// Head is one line of git ls-remote --heads: the tip's SHA and the ref, refs/heads/<branch>.
type Head struct{ SHA, Ref string }

// Unpushed is unpushed_work, with src the story's repo and wt its worktree's path. It reports kept,
// with lost saying what would be lost, when clearing the build would delete work origin does not have:
// commits on story/<slug>, or on the worktree's HEAD, that no branch on origin reaches, tracked files
// changed in the worktree, staged or not, and new files not added, each counted, with what .gitignore
// covers left out. Origin's branches are read from origin (ls-remote), never the clone's
// remote-tracking refs, which can name a branch origin no longer has. When the count is not 0, every
// branch whose tip the clone lacks is fetched and the count runs again; a clone that is current with
// nothing counted fetches nothing. A git call that fails or is cut at Bound, or a worktree git cannot
// read, fails closed: lost says why, and it reports kept. With nothing to lose it gives "" and false.
func (d Deps) Unpushed(src, wt, slug string) (lost string, kept bool) {
	tips, ok := d.unpushedBranch(src, slug)
	if !ok {
		return fmt.Sprintf(unpushedBranchUnread, slug), true
	}
	dirty, added := 0, 0
	if d.unpushedIsDir(wt) {
		head, st, ok := d.unpushedWorktree(wt)
		if !ok {
			return unpushedWorktreeUnread, true
		}
		tips = append(tips, head)
		dirty, added = unpushedStatus(st)
	}
	n := 0
	if len(tips) > 0 {
		var why string
		if n, why = d.unpushedCommits(src, tips); why != "" {
			return why, true
		}
	}
	if n == 0 && dirty == 0 && added == 0 {
		return "", false
	}
	return fmt.Sprintf(unpushedLost, n, dirty, added), true
}

// unpushedBranch gives story/<slug>'s tip in src, or none when the branch does not exist. ok is false
// when git failed some other way or was cut, where bash took any failure as no branch.
func (d Deps) unpushedBranch(src, slug string) (tips []string, ok bool) {
	res, err := d.unpushedRun(src, "", "rev-parse", "-q", "--verify", unpushedBranchRef+slug)
	switch {
	case err != nil || res.TimedOut:
		return nil, false
	case res.Code == unpushedNoRef:
		return nil, true
	case res.Code != 0:
		return nil, false
	}
	return []string{strings.TrimSpace(res.Stdout)}, true
}

// unpushedIsDir is bash's [[ -d <wt> ]]: wt, its symlinks followed, is a folder.
func (d Deps) unpushedIsDir(wt string) bool {
	info, err := d.Store.Stat(wt)
	return err == nil && info.Mode()&fs.ModeType == fs.ModeDir
}

// unpushedWorktree gives the worktree's HEAD and its status --porcelain lines, untracked files listed
// one by one; ok is false when either read fails.
func (d Deps) unpushedWorktree(wt string) (head, status string, ok bool) {
	if head, ok = d.unpushedGit(wt, "", "rev-parse", "-q", "--verify", "HEAD"); !ok {
		return "", "", false
	}
	status, ok = d.unpushedGit(wt, "", "status", "--porcelain", "--untracked-files=all")
	return strings.TrimSpace(head), status, ok
}

// unpushedStatus counts status --porcelain's lines as bash's grep -c '^[^?]' and grep -c '^??' did:
// tracked files changed, and new files. An ignored file has no line, as status runs without --ignored.
func unpushedStatus(status string) (dirty, added int) {
	for line := range strings.SplitSeq(status, "\n") {
		switch {
		case strings.HasPrefix(line, unpushedNew):
			added++
		case line != "" && line[0] != unpushedNotNew:
			dirty++
		}
	}
	return dirty, added
}

// unpushedCommits counts the commits tips reach that no branch on origin does, fetching the branches
// the clone lacks and counting again when the first count is not 0. why is the line for a read that
// failed, else "". A failed read of which heads src lacks fails closed too, where bash's missing_heads
// gave none and so fetched nothing.
func (d Deps) unpushedCommits(src string, tips []string) (n int, why string) {
	out, ok := d.unpushedOrigin(src, "ls-remote", "--heads", "origin")
	if !ok {
		return 0, unpushedHeadsUnread
	}
	heads := Heads(out)
	n, err := d.UnpushedCount(src, tips, heads)
	if err != nil {
		return 0, unpushedCountFailed
	}
	if n == 0 {
		return 0, ""
	}
	refs, err := d.MissingHeads(src, heads)
	if err != nil {
		return 0, unpushedCountFailed
	}
	if len(refs) == 0 {
		return n, ""
	}
	if _, ok := d.unpushedOrigin(src, append([]string{"fetch", "-q", "origin"}, refs...)...); !ok {
		return 0, unpushedFetchFailed
	}
	if n, err = d.UnpushedCount(src, tips, heads); err != nil {
		return 0, unpushedCountFailed
	}
	return n, ""
}

// Heads reads git ls-remote --heads' lines. A line whose ref is not under refs/heads/, or holds a
// character no branch name may (one that would make it a refspec on the fetch), is left out: ls-remote
// --heads gives none, and leaving a head out can only count more commits, never fewer.
func Heads(lsRemote string) []Head {
	var heads []Head
	for line := range strings.SplitSeq(lsRemote, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && strings.HasPrefix(f[1], unpushedHeadsPrefix) && !strings.ContainsAny(f[1], unpushedRefspec) {
			heads = append(heads, Head{SHA: f[0], Ref: f[1]})
		}
	}
	return heads
}

// UnpushedCount is unpushed_count: how many commits tips (SHAs) reach that none of heads does, over
// the heads src has, as rev-list cannot name a commit it lacks. A failed or cut read is an error, where
// bash's ignored a failed cat-file and so counted every commit.
func (d Deps) UnpushedCount(src string, tips []string, heads []Head) (int, error) {
	types, err := d.unpushedTypes(src, heads)
	if err != nil {
		return 0, err
	}
	revs := append([]string(nil), tips...)
	for _, h := range heads {
		if types[h.SHA] == unpushedCommit {
			revs = append(revs, "^"+h.SHA)
		}
	}
	out, ok := d.unpushedGit(src, strings.Join(revs, "\n")+"\n", "rev-list", "--count", "--stdin")
	if !ok {
		return 0, fmt.Errorf("rev-list --count failed in %s", src)
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

// MissingHeads is missing_heads: the refs of heads whose tip src lacks, in heads' order.
func (d Deps) MissingHeads(src string, heads []Head) ([]string, error) {
	types, err := d.unpushedTypes(src, heads)
	if err != nil {
		return nil, err
	}
	var refs []string
	for _, h := range heads {
		if types[h.SHA] == unpushedMissing {
			refs = append(refs, h.Ref)
		}
	}
	return refs, nil
}

// unpushedTypes is cat-file --batch-check over heads' SHAs in src: each SHA's type, or "missing" for
// one src lacks.
func (d Deps) unpushedTypes(src string, heads []Head) (map[string]string, error) {
	types := map[string]string{}
	if len(heads) == 0 {
		return types, nil
	}
	var in strings.Builder
	for _, h := range heads {
		in.WriteString(h.SHA + "\n")
	}
	out, ok := d.unpushedGit(src, in.String(), "cat-file", "--batch-check")
	if !ok {
		return nil, fmt.Errorf("cat-file --batch-check failed in %s", src)
	}
	for line := range strings.SplitSeq(out, "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			types[f[0]] = f[1]
		}
	}
	return types, nil
}

// unpushedGit runs git -C dir args with stdin and gives its stdout; ok is false when git could not
// start, exited non-zero or was cut at Bound.
func (d Deps) unpushedGit(dir, stdin string, args ...string) (string, bool) {
	res, err := d.unpushedRun(dir, stdin, args...)
	return res.Stdout, unpushedOK(res, err)
}

// unpushedOrigin is unpushedGit for a call that reads origin, with no stdin and its stderr dropped.
func (d Deps) unpushedOrigin(dir string, args ...string) (string, bool) {
	res, err := d.Repo.Run(iface.GitCall{Dir: dir, Bound: d.Bound, Args: args})
	return res.Stdout, unpushedOK(res, err)
}

// unpushedRun runs one git call under Bound, passing its stderr on to Stderr.
func (d Deps) unpushedRun(dir, stdin string, args ...string) (iface.GitResult, error) {
	res, err := d.Repo.Run(iface.GitCall{Dir: dir, Bound: d.Bound, Args: args, Stdin: stdin})
	if d.Stderr != nil && res.Stderr != "" {
		_, _ = io.WriteString(d.Stderr, res.Stderr) // a lost stderr line changes no answer
	}
	return res, err
}

// unpushedOK reports whether a run started, ended within its bound and exited 0.
func unpushedOK(res iface.GitResult, err error) bool {
	return err == nil && !res.TimedOut && res.Code == 0
}
