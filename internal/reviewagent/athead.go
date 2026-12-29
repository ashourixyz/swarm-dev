package reviewagent

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// Mode is the form a refusal speaks for: review-agent's start, --next or --recheck.
type Mode string

// The three forms, as WordsFor takes them.
const (
	ModeStart   Mode = ""
	ModeNext    Mode = "next"
	ModeRecheck Mode = "recheck"
)

// FetchBound is how long a git run that reaches origin may take: the fast-forward's fetch of the PR's
// head, and the start's ls-remote of the story's branch.
const FetchBound = 60 * time.Second

// AheadReads is how many more times the plain start reads the PR's head when the worktree is past it
// on a commit origin's story branch already holds, and AheadSeconds the scaled nap before each read:
// a read right after a push or a PR open can still report the head before the push.
const (
	AheadReads   = 3
	AheadSeconds = 2
)

// HeadReadBound bounds each gh read of the PR's head. The bash AtHead and Moved port gave it
// none, so a hung gh held the review agent for good.
const HeadReadBound = 60 * time.Second

// GitBound bounds each git run in the worktree but the fetch, which reach no network.
const GitBound = 60 * time.Second

// atheadSHA is a full commit SHA, as gh's headRefOid gives it.
var atheadSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Words is the command a refusal names, what it left undone and how to try again.
type Words struct{ Cmd, Undone, Again string }

// WordsFor is the Words of a refusal for slug in mode m.
func WordsFor(slug string, m Mode) Words {
	switch m {
	case ModeNext:
		return Words{"review-agent --next", "no round was started", "run swarm.sh review-agent --next " + slug + " <PR URL> again"}
	case ModeRecheck:
		return Words{"review-agent --recheck", "nothing was written",
			"run swarm.sh review-agent --recheck " + slug + " <PR URL> <old head> <file:line>... again"}
	}
	return Words{"review-agent", "nothing was started", "start the review again"}
}

// Head is what AtHead found: the story's repo, its worktree and the PR's head (REVIEW_SRC,
// REVIEW_WT and REVIEW_HEAD).
type Head struct{ Src, Worktree, Head string }

// AtHead gives, for slug's pr in mode m, the story's repo, worktree and PR head, once the
// worktree is at the PR's head with nothing uncommitted, else a Refusal in mode's words. A PR in
// another repo than the worktree's origin is refused through d.Record, which records it. A clean
// worktree behind a head that adds only merges to it is fast-forwarded to it first; a dirty one
// behind the head is refused, naming its uncommitted changes. The start's refusal of a worktree behind
// a head GitHub made by merging the base in (d.BaseMerged) says so. The plain start alone reads the
// head again (atheadCaughtUp) for a clean worktree past it on a commit origin holds. A PR that changes
// more files than swarm.sh merge can read (atheadTooBig) is refused in every mode, before a review is
// spent on it.
func AtHead(d Deps, slug, pr string, m Mode) (Head, error) {
	w := WordsFor(slug, m)
	src, ok := d.RepoDir(slug)
	src = atheadTrim(src)
	if !ok {
		return Head{}, refuse(slug + ": " + src)
	}
	wt := boardstate.WorktreeFor(src, slug)
	if fi, err := d.Store.Stat(wt); err != nil || !fi.IsDir() {
		return Head{}, refuse(slug + ": no worktree at " + wt + ": review-agent reviews a story built here")
	}
	head, changed := atheadPRHead(d.Host, pr)
	if !atheadSHA.MatchString(head) {
		return Head{}, refuse(w.Cmd + ": could not read " + pr + "'s head (gh pr view --json headRefOid)")
	}
	if err := atheadOtherRepo(d, w, slug, pr, wt); err != nil {
		return Head{}, err
	}
	r := atheadGit(d, wt, true, GitBound, "rev-parse", "HEAD")
	if r.Code != 0 {
		// bash runs it bare under set -e, which ends the command with git's exit.
		return Head{}, fmt.Errorf("git -C %s rev-parse HEAD failed (exit %d)", wt, r.Code)
	}
	at := atheadTrim(r.Stdout)
	if at != head {
		var err error
		if head, changed, err = atheadBehind(d, w, slug, pr, wt, at, head, changed, m); err != nil {
			return Head{}, err
		}
	}
	if err := atheadTooBig(w, pr, changed); err != nil {
		return Head{}, err
	}
	if atheadDirty(d, wt) {
		return Head{}, refuse(w.Cmd + ": " + slug + "'s worktree has uncommitted changes, so it is not the PR's head " + head + "; " +
			w.Undone + ": wait for its builder to commit and push, then " + w.Again)
	}
	return Head{Src: src, Worktree: wt, Head: head}, nil
}

// atheadTooBig refuses a PR of more than merge.CompareFiles changed files, whose files swarm.sh merge
// cannot read, so it would hold the PR once reviewed. A count gh did not give refuses nothing here, as
// merge reads the count again.
func atheadTooBig(w Words, pr, changed string) error {
	n, err := strconv.Atoi(changed)
	if err != nil || n <= merge.CompareFiles {
		return nil
	}
	return refuse(fmt.Sprintf("%s: %s changes %d files, and swarm.sh merge can read at most %d, so it would hold the PR after its review; %s: split it into PRs of %d files or fewer",
		w.Cmd, pr, n, merge.CompareFiles, w.Undone, merge.CompareFiles))
}

// atheadOtherRepo runs d.Record on the worktree's origin: a PR in another repo is no review agent's
// here, even at the same commit (a fork or a mirror), and a record that fails leaves the repo
// unchecked, so nothing starts on it.
func atheadOtherRepo(d Deps, w Words, slug, pr, wt string) error {
	origin := atheadTrim(atheadGit(d, wt, false, GitBound, "remote", "get-url", "origin").Stdout)
	line, rc := d.Record(slug, origin, pr, w.Undone)
	switch rc {
	case 0:
		return nil
	case 1:
		return refuse(w.Cmd + ": " + atheadTrim(line))
	}
	return refuse(fmt.Sprintf("%s: the binary's _unreviewed record failed (exit %d), so whether %s is in %s's worktree's repo is unknown; %s: %s",
		w.Cmd, rc, pr, slug, w.Undone, w.Again))
}

// atheadBehind is the refusal of a worktree at at, not at the PR's head, or the head AtHead goes on
// with and the PR's changed file count there: head and changed once the worktree was fast-forwarded
// there, at and the count read with it once gh caught up with it.
func atheadBehind(d Deps, w Words, slug, pr, wt, at, head, changed string, m Mode) (string, string, error) {
	// A head GitHub made by merging the base in is the merge's to wait on, never the builder's to push.
	if m == ModeStart && d.BaseMerged(slug, head) {
		return "", "", refuse(w.Cmd + ": " + slug + "'s worktree is at " + at + ", not the PR's head " + head +
			", which is GitHub's merge of the base into the PR (events.tsv's base-merged " + head + "); " + w.Undone +
			": the swarm.sh merge that made it waits on it and merges it, so start no review for it")
	}
	if atheadFastForward(d, w, wt, at, head) {
		return head, changed, nil
	}
	// A fast-forward over uncommitted work would lose it, so the refusal names that work.
	if atheadDirty(d, wt) {
		return "", "", refuse(w.Cmd + ": " + slug + "'s worktree is at " + at + ", not the PR's head " + head +
			", and has uncommitted changes, so it was not fast-forwarded; " + w.Undone +
			": wait for its builder to commit and push, then " + w.Again)
	}
	if m == ModeStart {
		if changed, ok := atheadCaughtUp(d, slug, pr, wt, at, head); ok {
			return at, changed, nil
		}
	}
	return "", "", refuse(w.Cmd + ": " + slug + "'s worktree is at " + at + ", not the PR's head " + head + "; " + w.Undone +
		": wait for its builder, then " + w.Again)
}

// atheadCaughtUp is the plain start's wait for gh to catch up with a push: true once a read of pr's
// head, of AheadReads more, each after an AheadSeconds nap, gives at, with the changed file count that
// read gave. It reads nothing more, and is false, unless the clean worktree's at descends from gh's head and origin's story/<slug> is at at,
// so an unpushed commit, a worktree behind gh's head or diverged from it is refused after one read.
func atheadCaughtUp(d Deps, slug, pr, wt, at, head string) (string, bool) {
	if !atheadOK(atheadGit(d, wt, false, GitBound, "merge-base", "--is-ancestor", head, at)) {
		return "", false
	}
	ls := atheadGit(d, wt, false, FetchBound, "ls-remote", "origin", "refs/heads/story/"+slug)
	if tip, _, _ := strings.Cut(ls.Stdout, "\t"); !atheadOK(ls) || tip != at {
		return "", false
	}
	for range AheadReads {
		if clock.Nap(AheadSeconds) != nil {
			return "", false
		}
		if now, changed := atheadPRHead(d.Host, pr); now == at {
			return changed, true
		}
	}
	return "", false
}

// atheadFastForward is AtHead's fast-forward: true once wt, clean and behind head by merges alone
// (GitHub's merge of the base into the PR, which the builder never pulled), is fast-forwarded to it,
// saying so on d.Stderr. The head is fetched from origin first, within FetchBound, when wt lacks it.
// False, changing nothing, for a dirty worktree, one not an ancestor of the head, a head whose
// first-parent line back to it holds a commit that is no merge, or a fetch or fast-forward that fails.
func atheadFastForward(d Deps, w Words, wt, at, head string) bool {
	if atheadDirty(d, wt) {
		return false
	}
	if atheadGit(d, wt, false, GitBound, "cat-file", "-e", head+"^{commit}").Code != 0 &&
		!atheadOK(atheadGit(d, wt, false, FetchBound, "fetch", "-q", "origin", head)) {
		return false
	}
	if !atheadOK(atheadGit(d, wt, false, GitBound, "merge-base", "--is-ancestor", at, head)) {
		return false
	}
	if atheadTrim(atheadGit(d, wt, false, GitBound, "rev-list", "--first-parent", "--no-merges", at+".."+head).Stdout) != "" {
		return false
	}
	if !atheadOK(atheadGit(d, wt, false, GitBound, "merge", "-q", "--ff-only", head)) {
		return false
	}
	_, _ = fmt.Fprintf(d.Stderr, "%s: fast-forwarded %s from %s to the PR's head %s, which adds only merges to it\n", w.Cmd, wt, at, head)
	return true
}

// atheadDirty is a worktree with uncommitted changes: `git status --porcelain` printed something.
// A git that fails prints nothing, which reads as clean, as bash's [[ -z "$(...)" ]] reads it.
func atheadDirty(d Deps, wt string) bool {
	return atheadTrim(atheadGit(d, wt, true, GitBound, "status", "--porcelain").Stdout) != ""
}

// atheadGit runs git -C wt with args within bound. With loud, git's stderr goes on to d.Stderr, as
// bash left it on the terminal. A git that could not start gives exit -1 and no output.
func atheadGit(d Deps, wt string, loud bool, bound time.Duration, args ...string) iface.GitResult {
	r, err := d.Repo.Run(iface.GitCall{Dir: wt, Bound: bound, Args: args})
	if err != nil {
		return iface.GitResult{Code: -1}
	}
	if loud && d.Stderr != nil {
		_, _ = io.WriteString(d.Stderr, r.Stderr)
	}
	return r
}

// atheadOK is a git run that exited 0 within its bound.
func atheadOK(r iface.GitResult) bool { return r.Code == 0 && !r.TimedOut }

// atheadPRHead is the PR's head and its changed file count, from one gh pr view within HeadReadBound, or
// "" for each when gh failed.
func atheadPRHead(host iface.CodeHost, pr string) (head, changed string) {
	ctx, cancel := context.WithTimeout(context.Background(), HeadReadBound)
	defer cancel()
	r := host.Run(ctx, "pr", "view", pr, "--json", "headRefOid,changedFiles", "--jq", `.headRefOid + " " + (.changedFiles | tostring)`)
	if r.NoStart != nil || r.CutShort || r.Exit != 0 {
		return "", ""
	}
	head, changed, _ = strings.Cut(atheadTrim(string(r.Stdout)), " ")
	return head, changed
}

// atheadTrim drops every trailing newline, as a command substitution does.
func atheadTrim(s string) string { return strings.TrimRight(s, "\n") }
