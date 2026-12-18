package merge

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// PullForward on a local origin and a builder's worktree, each case as bash's pull_forward ran it
// (the PR body's record.sh): its lines and message are bash's, with this run's commits. The one
// exception is a status past its bound, which bash cannot meet, as its status has none.

// pullForwardWait is the fetch's wait in every case but the one that runs past it.
const pullForwardWait = 30 * time.Second

// pullForwardRig is origin, the lead's clone src with story s's worktree wt on story/s at old, and
// GitHub's merge of main into story/s (new), made in clone gh and pushed to origin.
type pullForwardRig struct {
	root           string
	repo           iface.Repo // runs PullForward's git
	wt, gh         *droppedRepo
	old, new       string
	resolved       string        // the head BaseResolved names, if any
	wait           time.Duration // the fetch's wait
	worktree       string        // the folder PullForward is given
	wantWorktreeAt string        // where the worktree must be after the run
}

func pullForwardFresh(t *testing.T) *pullForwardRig {
	t.Helper()
	src := droppedNewRepo(t)
	r := &pullForwardRig{root: t.TempDir(), wait: pullForwardWait, repo: git.Repo{Group: true}}
	origin := filepath.Join(r.root, "origin.git")
	src.git("init", "-q", "--bare", "-b", "main", origin)
	src.git("remote", "add", "origin", origin)
	src.commit("base")
	src.git("push", "-q", "origin", "HEAD:refs/heads/main")
	src.git("branch", "-q", "story/s")
	r.worktree = filepath.Join(r.root, "wt")
	src.git("worktree", "add", "-q", r.worktree, "story/s")
	r.wt = &droppedRepo{t: t, dir: r.worktree}
	r.old = r.wt.commit("pr", "pr.txt", "pr\n")
	r.wt.git("push", "-q", "origin", "story/s")
	r.gh = &droppedRepo{t: t, dir: filepath.Join(r.root, "gh")}
	src.git("clone", "-q", "--branch", "main", origin, r.gh.dir)
	r.gh.commit("main", "x.txt", "x\n")
	r.gh.git("checkout", "-q", "story/s")
	r.gh.git("merge", "-q", "--no-edit", "main")
	r.new = r.gh.git("rev-parse", "HEAD")
	r.gh.git("push", "-q", "origin", "main", "story/s")
	r.wantWorktreeAt = r.old
	return r
}

func (r *pullForwardRig) run() PullForwardResult {
	return PullForward(
		PullForwardDeps{Repo: r.repo, Store: store.Files{}, BaseResolved: func(h string) bool { return h == r.resolved }},
		PullForwardArgs{Slug: "s", Worktree: r.worktree, Old: r.old, New: r.new, Branch: "story/s", Base: "main", Wait: r.wait})
}

// tell is the result bash's message gives for why, with did the first sentence's verb.
func (r *pullForwardRig) tell(why, did string) PullForwardResult {
	return PullForwardResult{Why: why, Tell: []string{
		"swarm.sh merge " + did + " your PR's branch story/s: its head is now " + r.new + " (" + r.old[:7] +
			" with main merged in), which your worktree lacks, and merge left your worktree as it is: " + why + ".",
		"Before your next push, run git pull --ff-only origin story/s; a push without it is refused. Commit your changes first" +
			" if git refuses to pull over them, and if your branch has commits of its own since " + r.old[:7] +
			", run git pull --no-rebase origin story/s instead.",
	}}
}

const (
	pullForwardByGitHub = "GitHub's merge of main"
	pullForwardByMerge  = "merge's own merge of main, keeping both sides of a list-file conflict"
	pullForwardDidGH    = "had GitHub merge main into"
	pullForwardDidMerge = "merged main itself, keeping both sides of a list-file conflict, into"
)

// edit changes pr.txt in the worktree and commits nothing.
func (r *pullForwardRig) edit() {
	if err := os.WriteFile(filepath.Join(r.worktree, "pr.txt"), []byte("pr\nedit\n"), 0o644); err != nil {
		r.wt.t.Fatal(err)
	}
}

// pulled is the pulled: line bash gives, with by what made the new head; the worktree must be at it.
func (r *pullForwardRig) pulled(by string) PullForwardResult {
	r.wantWorktreeAt = r.new
	return PullForwardResult{Pulled: "pulled: s's worktree " + r.worktree + " is now at " + r.new[:7] +
		", fast-forwarded from " + r.old[:7] + " to " + by}
}

// pullForwardSlowStatus is git, but for a git status that runs past its bound and leaves no output.
type pullForwardSlowStatus struct{ git.Repo }

func (s pullForwardSlowStatus) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Args[0] == "status" {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	return s.Repo.Run(call)
}

func TestPullForward(t *testing.T) {
	cases := []struct {
		name string
		want func(r *pullForwardRig) PullForwardResult // sets the case up, then gives what it must give
	}{
		{"pulled", func(r *pullForwardRig) PullForwardResult { return r.pulled(pullForwardByGitHub) }},
		{"pulled, base resolved", func(r *pullForwardRig) PullForwardResult {
			r.resolved = r.new
			return r.pulled(pullForwardByMerge)
		}},
		{"already at new", func(r *pullForwardRig) PullForwardResult {
			r.wt.git("fetch", "-q", "origin", "story/s")
			r.wt.git("merge", "-q", "--ff-only", r.new)
			r.wantWorktreeAt = r.new
			return PullForwardResult{}
		}},
		{"no worktree", func(r *pullForwardRig) PullForwardResult {
			r.worktree = filepath.Join(r.root, "gone")
			r.wantWorktreeAt = ""
			return PullForwardResult{}
		}},
		{"uncommitted changes", func(r *pullForwardRig) PullForwardResult {
			r.edit()
			return r.tell("it has uncommitted changes", pullForwardDidGH)
		}},
		{"uncommitted changes, base resolved", func(r *pullForwardRig) PullForwardResult {
			r.edit()
			r.resolved = r.new
			return r.tell("it has uncommitted changes", pullForwardDidMerge)
		}},
		{"a status past its bound", func(r *pullForwardRig) PullForwardResult {
			r.repo = pullForwardSlowStatus{git.Repo{Group: true}}
			return r.tell("git status --porcelain failed: ", pullForwardDidGH)
		}},
		{"at another commit", func(r *pullForwardRig) PullForwardResult {
			local := r.wt.commit("local", "pr.txt", "pr\nmore\n")
			r.wantWorktreeAt = local
			return r.tell("it is at "+local[:7]+", not "+r.old[:7], pullForwardDidGH)
		}},
		{"a fetch that fails", func(r *pullForwardRig) PullForwardResult {
			r.wt.git("remote", "set-url", "origin", filepath.Join(r.root, "missing.git"))
			return r.tell("git fetch origin story/s failed: and the repository exists.", pullForwardDidGH)
		}},
		{"a fetch past its wait", func(r *pullForwardRig) PullForwardResult {
			r.wt.git("config", "remote.origin.uploadpack", "sleep 30; git-upload-pack")
			r.wait = time.Second
			return r.tell("git fetch origin story/s failed: ", pullForwardDidGH)
		}},
		{"a fast-forward that fails", func(r *pullForwardRig) PullForwardResult {
			r.gh.git("checkout", "-q", "-B", "story/s", "main")
			r.new = r.gh.commit("y", "y.txt", "y\n")
			r.gh.git("push", "-q", "-f", "origin", "story/s")
			return r.tell("git merge --ff-only "+r.new[:7]+" failed: fatal: Not possible to fast-forward, aborting.", pullForwardDidGH)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := pullForwardFresh(t)
			want := c.want(r)
			start := time.Now()
			if got := r.run(); !reflect.DeepEqual(got, want) {
				t.Errorf("got:\n%#v\nwant:\n%#v", got, want)
			}
			if took := time.Since(start); took >= pullForwardWait {
				t.Errorf("took %s: a fetch past its wait is cut there", took)
			}
			if r.wantWorktreeAt == "" {
				return
			}
			if at := r.wt.git("rev-parse", "HEAD"); at != r.wantWorktreeAt {
				t.Errorf("the worktree is at %s, want %s", at, r.wantWorktreeAt)
			}
		})
	}
}
