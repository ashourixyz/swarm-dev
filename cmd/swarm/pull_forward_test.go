package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// pullForwardTestRig is a local origin with story/s at old, the builder's worktree wt on it, and
// GitHub's merge of main into story/s (new), made in another clone and pushed, so only a fetch brings
// new to wt.
type pullForwardTestRig struct{ root, wt, old, new string }

// pullForwardTestGit runs git in dir and gives its stdout, trimmed.
func pullForwardTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	all := append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgSign=false"}, args...)
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: droppedTestBound, Args: all})
	if err != nil || got.TimedOut || got.Code != 0 {
		t.Fatalf("git %q: %v %+v", args, err, got)
	}
	return strings.TrimSpace(got.Stdout)
}

func pullForwardTestSetup(t *testing.T) pullForwardTestRig {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	r := pullForwardTestRig{root: root, wt: filepath.Join(root, "proj-wt", "s")}
	src, gh, origin := filepath.Join(root, "proj"), filepath.Join(root, "gh"), filepath.Join(root, "origin.git")
	pullForwardTestNoErr(t, os.MkdirAll(src, 0o700))
	pullForwardTestGit(t, root, "init", "-q", "--bare", "-b", "main", origin)
	pullForwardTestGit(t, src, "init", "-q", "-b", "main")
	pullForwardTestGit(t, src, "remote", "add", "origin", origin)
	pullForwardTestGit(t, src, "commit", "-q", "--allow-empty", "-m", "base")
	pullForwardTestGit(t, src, "push", "-q", "origin", "HEAD:refs/heads/main")
	pullForwardTestGit(t, src, "worktree", "add", "-q", "-b", "story/s", r.wt)
	pullForwardTestNoErr(t, os.WriteFile(filepath.Join(r.wt, "pr.txt"), []byte("pr\n"), 0o600))
	pullForwardTestGit(t, r.wt, "add", "pr.txt")
	pullForwardTestGit(t, r.wt, "commit", "-q", "-m", "pr")
	pullForwardTestGit(t, r.wt, "push", "-q", "origin", "story/s")
	r.old = pullForwardTestGit(t, r.wt, "rev-parse", "HEAD")
	pullForwardTestGit(t, root, "clone", "-q", "--branch", "main", origin, gh)
	pullForwardTestGit(t, gh, "commit", "-q", "--allow-empty", "-m", "main")
	pullForwardTestGit(t, gh, "checkout", "-q", "story/s")
	pullForwardTestGit(t, gh, "merge", "-q", "--no-edit", "main")
	pullForwardTestGit(t, gh, "push", "-q", "origin", "main", "story/s")
	r.new = pullForwardTestGit(t, gh, "rev-parse", "HEAD")
	return r
}

// run pulls s's base merge of main forward on worktree wt, its fetch within 30 s, with events as
// events.tsv (no file when it is ""), and gives what merge prints for it.
func (r pullForwardTestRig) run(t *testing.T, events, wt string) string {
	t.Helper()
	log := filepath.Join(r.root, "events.tsv")
	if events != "" {
		pullForwardTestNoErr(t, os.WriteFile(log, []byte(events), 0o600))
	}
	st := store.Files{}
	var out strings.Builder
	pullForwardTestNoErr(t, pullForwardPrint(&out, merge.PullForward(merge.PullForwardDeps{Repo: pullForwardRepo(context.Background()), Store: st,
		BaseResolved: func(head string) bool {
			found, err := eventreads.BaseResolved(st, log, head)
			return err == nil && found
		}}, merge.PullForwardArgs{Slug: "s", Worktree: wt, Old: r.old, New: r.new, Branch: "story/s", Base: "main", Wait: 30 * time.Second})))
	return out.String()
}

// pullForwardTestNoErr stops the test on err.
func pullForwardTestNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// pullForwardTestIs fails the test, naming what, when got is not want.
func pullForwardTestIs[T comparable](t *testing.T, what string, want, got T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %#v, want %#v", what, got, want)
	}
}

// A clean worktree at old is fast-forwarded to new, and prints the pulled: line with
// GitHub's wording, as no events.tsv names new; a rerun on the worktree that now holds new prints
// nothing.
func TestPullForwardPulls(t *testing.T) {
	r := pullForwardTestSetup(t)
	pullForwardTestIs(t, "stdout", "pulled: s's worktree "+r.wt+" is now at "+r.new[:7]+", fast-forwarded from "+r.old[:7]+
		" to GitHub's merge of main\n", r.run(t, "", r.wt))
	pullForwardTestIs(t, "the worktree's head", r.new, pullForwardTestGit(t, r.wt, "rev-parse", "HEAD"))
	pullForwardTestIs(t, "a rerun's output", "", r.run(t, "", r.wt))
}

// A head events.tsv records as base_union's (a merge line's `base-resolved <new>`) is merge's own
// merge, and the pulled: line says so.
func TestPullForwardBaseResolved(t *testing.T) {
	r := pullForwardTestSetup(t)
	out := r.run(t, "2026-12-01T00:00:00Z\tmerge\ts\tw:me\tbase-resolved "+r.new+" ~~ version=0.48.2\n", r.wt)
	pullForwardTestIs(t, "stdout", "pulled: s's worktree "+r.wt+" is now at "+r.new[:7]+", fast-forwarded from "+r.old[:7]+
		" to merge's own merge of main, keeping both sides of a list-file conflict\n", out)
}

// A worktree with uncommitted changes is left at old: it prints `tell: <why>`, then the two
// lines of the message for the builder, in merge's own wording when events.tsv names new.
func TestPullForwardTells(t *testing.T) {
	r := pullForwardTestSetup(t)
	pullForwardTestNoErr(t, os.WriteFile(filepath.Join(r.wt, "pr.txt"), []byte("edit\n"), 0o600))
	out := r.run(t, "2026-12-01T00:00:00Z\tmerge\ts\tw:me\tbase-resolved "+r.new+"\n", r.wt)
	pullForwardTestIs(t, "stdout", "tell: it has uncommitted changes\n"+
		"swarm.sh merge merged main itself, keeping both sides of a list-file conflict, into your PR's branch story/s: its head is now "+
		r.new+" ("+r.old[:7]+" with main merged in), which your worktree lacks, and merge left your worktree as it is: it has uncommitted changes.\n"+
		"Before your next push, run git pull --ff-only origin story/s; a push without it is refused. Commit your changes first if git refuses to pull over them, "+
		"and if your branch has commits of its own since "+r.old[:7]+", run git pull --no-rebase origin story/s instead.\n", out)
	pullForwardTestIs(t, "the worktree's head", r.old, pullForwardTestGit(t, r.wt, "rev-parse", "HEAD"))
}

// No worktree folder: nothing to do, nothing printed.
func TestPullForwardNoWorktree(t *testing.T) {
	r := pullForwardTestSetup(t)
	pullForwardTestIs(t, "output", "", r.run(t, "", filepath.Join(r.root, "none")))
}
