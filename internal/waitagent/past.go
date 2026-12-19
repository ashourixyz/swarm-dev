package waitagent

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// PastGhWait is PAST_GH_WAIT: the most Pushed's gh read of the PR's head may take before that poll
// counts as not pushed. PastGhMin is PAST_GH_MIN: the least it is given, however little the wait has
// left, the time a gh call needs to answer on a busy machine.
const (
	PastGhWait = 30 * time.Second
	PastGhMin  = 5 * time.Second
)

// pastForm is the form each of Target's refusals names.
const pastForm = "wait [--stall] --past <sha> <slug>"

var (
	pastSha     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	pastDone    = regexp.MustCompile(`-done[0-9]*$`)
	pastReview  = regexp.MustCompile(`^review-[a-z0-9-]+$`)
	pastSlugRun = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// PastDeps is what Target reads, and the git Pushed runs.
type PastDeps struct {
	Board       string                            // BOARD: the board's folder
	Agents      string                            // agents.tsv's text, empty when it cannot be read
	IsFile      func(path string) bool            // [[ -f <path> ]]
	StoryRepo   func(file string) string          // fm <file> repo
	RepoDir     func(name string) (string, error) // repo_dir; the error is its line saying why
	WorktreeFor func(repoDir, slug string) string // worktree_for
	IsDir       func(path string) bool            // [[ -d <path> ]]
	Repo        iface.Repo                        // git
	GitBound    time.Duration                     // WAIT_GIT_SECONDS: each git call's bound
	Host        iface.CodeHost                    // gh, for Pushed
	Now         func() time.Time                  // for Pushed's gh bound
}

// PastTarget is what Target set for Pushed: bash's PAST_SHA, PAST_WT, PAST_BRANCH and PAST_ORIGIN.
type PastTarget struct {
	Sha, Worktree, Branch, Origin string
}

// pastConductor is waits_conductor <name>: whether name is a live conductor's, conduct-* and not
// retired (-done<n>), with role, the one agents.tsv last records for it, conduct or "" (no line). A
// story's slug may start with conduct- too, and its builder then has that name.
func pastConductor(name string, role func(name string) string) bool {
	if !strings.HasPrefix(name, "conduct-") || pastDone.MatchString(name) {
		return false
	}
	r := role(name)
	return r == "" || r == "conduct"
}

// Target is past_target <slug> <sha> <name>: wait --past's refusals, each an error naming the form,
// which the entry dies with, waiting on nothing. It refuses a sha that is not 40 hex characters, a
// conductor (pastConductor), a review agent (a review-* slug whose newest agents.tsv line for name has
// role review), a slug with no story file on the board, a story whose repo is bad, one with no
// worktree (WorktreeFor), and a repo with no origin. Otherwise it gives the worktree, branch
// story/<slug>, origin and sha.
func Target(slug, sha, name string, d PastDeps) (PastTarget, error) {
	if !pastSha.MatchString(sha) {
		return PastTarget{}, errors.New(pastForm + ": <sha> is a full 40-character commit sha, not '" + sha + "'")
	}
	if pastConductor(name, func(n string) string { return builderRole(d.Agents, n) }) {
		return PastTarget{}, errors.New(pastForm + " waits on a builder, not the conductor " + name)
	}
	if pastReview.MatchString(slug) && IsBuilder(d.Agents, name, "review") {
		return PastTarget{}, errors.New(pastForm + " waits on a builder, not the review agent " + name)
	}
	f := d.Board + "/stories/" + slug + ".md"
	if !pastSlugRun.MatchString(slug) || !d.IsFile(f) {
		return PastTarget{}, errors.New(pastForm + " waits on a story's builder: no story file " + f)
	}
	src, err := d.RepoDir(d.StoryRepo(f))
	if err != nil {
		return PastTarget{}, errors.New(pastForm + ": " + slug + ": " + err.Error())
	}
	wt := d.WorktreeFor(src, slug)
	if !d.IsDir(wt) {
		return PastTarget{}, errors.New(pastForm + " waits on a story's builder: " + slug + " has no worktree at " + wt)
	}
	origin, ok := pastGit(d, src, "remote", "get-url", "origin")
	if !ok {
		return PastTarget{}, errors.New(pastForm + ": " + slug + ": " + src + " has no origin to read the PR's head from")
	}
	return PastTarget{Sha: sha, Worktree: wt, Branch: "story/" + slug, Origin: origin}, nil
}

// Pushed is past_pushed <end>: the worktree's HEAD, and true, once the builder pushed past t.Sha:
// HEAD is another 40-hex commit, the worktree is clean (git status --porcelain prints nothing) and
// the PR's head (gh pr view --json headRefOid) is HEAD, with HEAD and the clean worktree read again
// once gh has answered. gh is asked only once HEAD has moved and the worktree is clean, so a poll
// with nothing new costs no GitHub call. That call may take PastGhWait, or what is left until end
// (the wait's deadline) in whole seconds rounded up when that is less, but never under PastGhMin.
// Every git call is cut at d.GitBound, and a cut or failed one reads as not pushed. With no t.Sha
// (not a wait --past) it is false.
func Pushed(t PastTarget, end time.Time, d PastDeps) (string, bool) {
	if t.Sha == "" {
		return "", false
	}
	at, ok := pastGit(d, t.Worktree, "rev-parse", "HEAD")
	if !ok || !pastSha.MatchString(at) || at == t.Sha || !pastClean(d, t.Worktree) {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), pastGhBound(end.Sub(d.Now())))
	defer cancel()
	r := d.Host.Run(ctx, "pr", "view", t.Branch, "-R", t.Origin, "--json", "headRefOid", "--jq", ".headRefOid")
	if r.Exit != 0 || strings.TrimRight(string(r.Stdout), "\n") != at {
		return "", false
	}
	// The builder may have committed or edited while gh answered: HEAD and a clean worktree are read again.
	if again, ok := pastGit(d, t.Worktree, "rev-parse", "HEAD"); !ok || again != at || !pastClean(d, t.Worktree) {
		return "", false
	}
	return at, true
}

// pastGhBound is the gh read's bound for left until the deadline: whole milliseconds, as now_ms counts,
// rounded up to whole seconds, at most
// PastGhWait and at least PastGhMin.
func pastGhBound(left time.Duration) time.Duration {
	secs := (left.Truncate(time.Millisecond) + time.Second - time.Millisecond).Truncate(time.Second)
	return max(min(secs, PastGhWait), PastGhMin)
}

// pastClean is whether git status --porcelain in wt exits 0 within the bound and prints nothing.
func pastClean(d PastDeps, wt string) bool {
	st, ok := pastGit(d, wt, "status", "--porcelain")
	return ok && st == ""
}

// pastGit runs git -C dir args under d.GitBound, and gives its stdout without its trailing newlines,
// as $( ) does, and whether it exited 0 within the bound.
func pastGit(d PastDeps, dir string, args ...string) (string, bool) {
	r, err := d.Repo.Run(iface.GitCall{Dir: dir, Bound: d.GitBound, Args: args})
	if err != nil || r.TimedOut || r.Code != 0 {
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}
