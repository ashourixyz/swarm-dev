package main

// These tests hold what merge does about the PR's head at its wiring, each running this test binary as the
// real command: the head --head pins, under a merge grant or past clean merges of the base, and the story's
// worktree brought to a head merge made. internal/merge's tests hold the rules (ProtectedHoldGrant, PRHLD,
// MergesOnly, PullForward). They took the place of three bash tests, on the fixtures of
// moved_merge_gates_test.go and moved_merge_base_merge_test.go.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// If merge judged the grant at any head or base but the ones it pinned, or read past gh giving it neither, a
// push or a retarget after the review would merge under a grant nobody read it against: this goes red.
func TestMovedMergeHeadGrant(t *testing.T) {
	const url = movedMergeGatesURL
	for _, c := range []struct{ name, key, now, says string }{
		{"another head", "head", strings.Repeat("2", 40), "the head of " + url + " is 2222222, not 1111111, so no grant covers it: review the new head"},
		{"another base", "base", "dev", "the base of " + url + " is dev, not main, so no grant covers it: review it against dev"},
		{"no head", "head", "", "grants: gh gave no head SHA for " + url},
		{"no base", "base", "", "grants: gh gave no base branch for " + url},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t, "merge = human")
			f.granted(url)
			f.changes("bin/x.sh")
			f.onCall = func(line string) {
				if strings.HasPrefix(line, "pr view ") && strings.HasSuffix(line, " headRefOid,changedFiles,baseRefName") { // the grant's read
					f.set(c.key, c.now)
				}
			}
			f.refused([]string{"--head", movedMergeGatesHead, url}, c.says)
		})
	}
}

// If merge refused a head that adds only a clean merge of the base to the reviewed one, merged at the
// reviewed head, took a head with a commit of its own, held it as dropped lines, asked an old git for a
// remerge, or left its fetch's ref, a review would be asked for again, or skipped: this goes red.
func TestMovedMergeHeadAccepts(t *testing.T) {
	t.Parallel()
	const url = movedMergeGatesURL
	f := movedMergeGatesNew(t)
	w, bare := f.root+"/w", f.root+"/o/r.git"
	f.git(f.root, "init", "-q", "--bare", "-b", "main", bare)
	f.git(f.root, "init", "-q", "-b", "main", w)
	f.commitFiles("w", "f", "f\n")
	f.git(w, "branch", "pr")
	f.commitFiles("w", "g", "g\n")
	f.git(w, "push", "-q", bare, "main")
	f.git(f.root, "clone", "-q", bare, f.root+"/r")
	f.git(w, "checkout", "-q", "pr")
	reviewed := f.commitFiles("w", "pr.txt", "1\n")
	f.git(w, "merge", "-q", "--no-ff", "--no-edit", "main")
	clean := f.git(w, "rev-parse", "HEAD")
	own := f.commitFiles("w", "pr.txt", "2\n")
	noRefs := func(name string) {
		t.Helper()
		if refs := f.git(f.root+"/r", "for-each-ref", "refs/swarm/dropped-lines"); refs != "" {
			t.Errorf("%s: merge left the refs %q in the clone", name, refs)
		}
	}
	refused := func(name, head, why string) {
		t.Helper()
		f.fresh()
		f.prHead("w", bare, head)
		out := f.check(movedMergeGatesCase{name: name, args: []string{"--head", reviewed, url},
			says: []string{"merge: the head of " + url + " is " + head[:7] + ", not " + reviewed[:7] + ", and " + why + ": review the new head"}})
		if strings.Contains(out, "held:") {
			t.Errorf("%s: the head is held:\n%s", name, out)
		}
		noRefs(name)
	}

	f.prHead("w", bare, clean)
	out := f.merged("--head", reviewed, url)
	if want := "accepted: " + url + "'s head " + clean[:7] + " adds only clean merges of main (" + clean[:7] + ") to " + reviewed[:7] +
		", the reviewed head; merging " + clean[:7]; !strings.Contains(out, want) {
		t.Errorf("merge does not say %q:\n%s", want, out)
	}
	if n := len(f.calls("pr merge ", "--match-head-commit "+clean)); n != 1 {
		t.Errorf("%d merges pinned to the new head %s, want 1: %q", n, clean[:7], f.calls("pr merge "))
	}
	noRefs("a clean merge of the base")

	refused("a commit of its own", own, own[:7]+", after "+reviewed[:7]+", is a commit of its own, not a merge of main")

	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, f.bin+"/git", "#!/bin/sh\ncase \"$1\" in version|--version) echo 'git version 2.35.0' ;; *) exec '"+git+"' \"$@\" ;; esac\n")
	refused("git 2.35", clean, "git 2.35.0 is below 2.36, the first with git show --remerge-diff, which reads its merges")
}

// movedMergeHeadTree is story s's real worktree wt, clean at the PR's head old, and GitHub's merge of main
// into it, next, whose check is red and which only a fetch brings to wt. h is GitHub, before it made next.
type movedMergeHeadTree struct {
	h             *movedMergeBaseHub
	wt, old, next string
}

// newMovedMergeHeadTree makes one. It sets git's environment, so its caller is not parallel yet.
func newMovedMergeHeadTree(t *testing.T) movedMergeHeadTree {
	t.Helper()
	r := pullForwardTestSetup(t)
	wt, err := filepath.EvalSymlinks(r.wt) // as the command names it
	if err != nil {
		t.Fatal(err)
	}
	refsGit(t, filepath.Join(r.root, "proj"), "remote", "remove", "origin") // the hub adds it again
	h := newMovedMergeBaseHub(t, r.root)
	h.prs["7"].head = r.old
	h.answers["checks."+r.old], h.answers["workflows."+r.old] = movedMergeBaseRuns(movedMergeBaseGreen), "[]"
	h.moves(r.old, r.new, refsGit(t, filepath.Join(r.root, "gh"), "rev-parse", r.new+"^2"), "bin/x.sh")
	h.answers["checks."+r.new] = movedMergeBaseRuns(movedMergeBaseRed)
	return movedMergeHeadTree{h: h, wt: wt, old: r.old, next: r.new}
}

// pulled is merge's line for the worktree brought from old to next.
func (w movedMergeHeadTree) pulled() string {
	return "pulled: s's worktree " + w.wt + " is now at " + w.next[:7] + ", fast-forwarded from " + w.old[:7] + " to GitHub's merge of main"
}

// is fails the test unless the worktree is at head with the uncommitted changes status.
func (w movedMergeHeadTree) is(t *testing.T, head, status string) {
	t.Helper()
	if at, changes := refsGit(t, w.wt, "rev-parse", "HEAD"), refsGit(t, w.wt, "status", "--porcelain"); at != head || changes != status {
		t.Errorf("the worktree is at %s with changes %q, want %s with %q", at, changes, head, status)
	}
}

// The PR's head is one an earlier run made by merging main in, and the builder's worktree was left behind.
// If merge refused the red head before it brought the worktree to it, the builder would fix that red on the
// old head, and its push would be refused: this goes red.
func TestMovedMergeHeadPullsFirst(t *testing.T) {
	w := newMovedMergeHeadTree(t)
	from := movedMergeBaseFrom(w.next, w.old)
	w.h.prs["7"].head = w.next
	droppedCmdTestWrite(t, w.h.proj, ".swarm/events.tsv", "2026-10-28T00:00:00Z\tmerge\ts\t-\t"+from+"\n")
	red := "the head " + w.next[:7] + " is not green"
	movedMergeBaseMerge{says: []string{w.pulled(), red}, events: []string{from, red}, check: func(t *testing.T, h *movedMergeBaseHub) {
		if n, _, _ := h.calls("/update-branch"); n != 0 {
			t.Errorf("%d requests to merge main in, want none", n)
		}
	}}.run(t, w.h)
	w.is(t, w.next, "")
}

// Merge has GitHub merge main in, and refuses on the new head's red. If it did not bring the builder's clean
// worktree to that head first, moved one with uncommitted work, or left that one's builder untold, the
// builder's next push would be refused or its work lost: this goes red.
func TestMovedMergeHeadPullsAfterItsMerge(t *testing.T) {
	for _, edited := range []bool{false, true} {
		w := newMovedMergeHeadTree(t)
		t.Run(fmt.Sprintf("uncommitted work %v", edited), func(t *testing.T) {
			t.Parallel()
			h, says, not := w.h, w.pulled(), "nudged: "
			head, status, nudges := w.next, "", []string(nil)
			if edited {
				droppedCmdTestWrite(t, w.wt, "pr.txt", "edit\n")
				says, not = "nudged: s's builder to pull "+w.next[:7]+" into its worktree (it has uncommitted changes): queued: s (busy)", "pulled: "
				head, status, nudges = w.old, "M pr.txt", []string{"queued: s"}
			}
			// Builder s is working, so a tell to it is queued; its check counts as running, so none is started.
			writeExecutable(t, filepath.Join(h.root, "bin/herdr"), "#!/bin/sh\n"+
				`[ "$1 $2" != "agent list" ] || echo '{"result":{"agents":[{"name":"s","agent_status":"working","pane_id":"w:s"}]}}'`+"\n")
			droppedCmdTestWrite(t, h.proj, ".swarm/state/e", "w:s s\n")
			droppedCmdTestWrite(t, h.proj, ".swarm/tells/s.later", fmt.Sprintf("%d test %d\n", time.Now().Unix(), os.Getpid()))
			movedMergeBaseMerge{env: []string{"HERDR_ENV=1", "HERDR_PANE_ID=w:lead"}, says: []string{says, movedMergeBasePull}, not: not,
				events: []string{movedMergeBaseFrom(w.next, w.old), "base merged, red:"}}.run(t, h)
			w.is(t, head, status)
			if got := h.events("tell:nudge"); !slices.EqualFunc(got, nudges, strings.HasPrefix) {
				t.Errorf("events.tsv's nudges are %q, want %q", got, nudges)
			}
			nudge, err := os.ReadFile(filepath.Join(h.proj, ".swarm/tells/s.nudge"))
			if queued := strings.Contains(string(nudge), "its head is now "+w.next); queued != edited || (err == nil) != edited {
				t.Errorf("the nudge queued for s is %q (%v), want one naming %s: %v", nudge, err, w.next, edited)
			}
		})
	}
}
