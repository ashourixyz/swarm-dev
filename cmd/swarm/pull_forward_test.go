package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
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

// run runs the entry with args (with none, s's base merge of main on wt, its fetch within 30 s) and
// events as the frame's events.tsv (no file when it is ""), and gives its exit code, stdout and stderr.
func (r pullForwardTestRig) run(t *testing.T, events string, args ...string) (int, string, string) {
	t.Helper()
	log := filepath.Join(r.root, "events.tsv")
	if events != "" {
		pullForwardTestNoErr(t, os.WriteFile(log, []byte(events), 0o600))
	}
	if args == nil {
		args = []string{"s", r.wt, r.old, r.new, "story/s", "main", "30"}
	}
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{eventsLog: log}}
	return pullForwardEntry(c, func(stop context.Context) iface.Repo { return git.Repo{Group: true, Stop: stop} }), out.String(), errs.String()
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

// A clean worktree at old is fast-forwarded to new, and the entry prints the pulled: line with
// GitHub's wording, as no events.tsv names new; a rerun on the worktree that now holds new prints
// nothing.
func TestPullForwardEntryPulls(t *testing.T) {
	r := pullForwardTestSetup(t)
	code, out, errs := r.run(t, "")
	pullForwardTestIs(t, "exit", 0, code)
	pullForwardTestIs(t, "stderr", "", errs)
	pullForwardTestIs(t, "stdout", "pulled: s's worktree "+r.wt+" is now at "+r.new[:7]+", fast-forwarded from "+r.old[:7]+
		" to GitHub's merge of main\n", out)
	pullForwardTestIs(t, "the worktree's head", r.new, pullForwardTestGit(t, r.wt, "rev-parse", "HEAD"))
	code, out, errs = r.run(t, "")
	pullForwardTestIs(t, "a rerun's exit", 0, code)
	pullForwardTestIs(t, "a rerun's output", "", out+errs)
}

// A head events.tsv records as base_union's (a merge line's `base-resolved <new>`) is merge's own
// merge, and the pulled: line says so.
func TestPullForwardEntryBaseResolved(t *testing.T) {
	r := pullForwardTestSetup(t)
	code, out, _ := r.run(t, "2026-12-01T00:00:00Z\tmerge\ts\tw:me\tbase-resolved "+r.new+" ~~ version=0.48.2\n")
	pullForwardTestIs(t, "exit", 0, code)
	pullForwardTestIs(t, "stdout", "pulled: s's worktree "+r.wt+" is now at "+r.new[:7]+", fast-forwarded from "+r.old[:7]+
		" to merge's own merge of main, keeping both sides of a list-file conflict\n", out)
}

// A worktree with uncommitted changes is left at old: the entry prints `tell: <why>`, then the two
// lines of the message for the builder, in merge's own wording when events.tsv names new.
func TestPullForwardEntryTells(t *testing.T) {
	r := pullForwardTestSetup(t)
	pullForwardTestNoErr(t, os.WriteFile(filepath.Join(r.wt, "pr.txt"), []byte("edit\n"), 0o600))
	code, out, errs := r.run(t, "2026-12-01T00:00:00Z\tmerge\ts\tw:me\tbase-resolved "+r.new+"\n")
	pullForwardTestIs(t, "exit", 0, code)
	pullForwardTestIs(t, "stderr", "", errs)
	pullForwardTestIs(t, "stdout", "tell: it has uncommitted changes\n"+
		"swarm.sh merge merged main itself, keeping both sides of a list-file conflict, into your PR's branch story/s: its head is now "+
		r.new+" ("+r.old[:7]+" with main merged in), which your worktree lacks, and merge left your worktree as it is: it has uncommitted changes.\n"+
		"Before your next push, run git pull --ff-only origin story/s; a push without it is refused. Commit your changes first if git refuses to pull over them, "+
		"and if your branch has commits of its own since "+r.old[:7]+", run git pull --no-rebase origin story/s instead.\n", out)
	pullForwardTestIs(t, "the worktree's head", r.old, pullForwardTestGit(t, r.wt, "rev-parse", "HEAD"))
}

// No worktree folder: nothing to do, nothing printed.
func TestPullForwardEntryNoWorktree(t *testing.T) {
	r := pullForwardTestSetup(t)
	code, out, errs := r.run(t, "", "s", filepath.Join(r.root, "none"), r.old, r.new, "story/s", "main", "30")
	pullForwardTestIs(t, "exit", 0, code)
	pullForwardTestIs(t, "output", "", out+errs)
}

// With a wrong number of arguments the entry stops in one line with exitUsage and touches nothing.
func TestPullForwardEntryArgumentCount(t *testing.T) {
	r := pullForwardTestSetup(t)
	args := []string{"s", r.wt, r.old, r.new, "story/s", "main"}
	code, out, errs := r.run(t, "", args...)
	pullForwardTestIs(t, "exit", exitUsage, code)
	pullForwardTestIs(t, "stdout", "", out)
	// Written out here, not taken from pull_forward.go, so a change there goes red.
	pullForwardTestIs(t, "stderr", "swarm: _pull-forward takes <slug> <worktree> <old> <new> <branch> <base> <fetch wait>, and was given "+
		strconv.Itoa(len(args))+" argument(s)\n", errs)
	pullForwardTestIs(t, "the worktree's head", r.old, pullForwardTestGit(t, r.wt, "rev-parse", "HEAD"))
}
