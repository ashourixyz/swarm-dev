package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// If reconcile deleted a merged story of a board outside the repo in place of moving it, git would hold no
// record of it and it would be gone; if the moved file kept status: review, a reader of done/ would take it
// for open. This goes red then.
func TestMovedBoardPRReconcileDone(t *testing.T) {
	f := reconcileTestSetup(t, `  "pr view") echo '{"state":"MERGED"}' ;;`)
	item, done := f.proj+"/docs/stories/s.md", f.proj+"/docs/stories/done/s.md"
	if code := reconcileCmd(f.c); code != 0 || !strings.Contains(f.out.String(), "moved: "+item+" -> "+done+"\n") {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and the moved: line", code, f.out.String(), f.err.String())
	}
	if got := pullBoardRead(t, done); !strings.Contains(got, "\nstatus: done\n") {
		t.Errorf("stories/done/s.md holds %q; want it there with status: done", got)
	}
	if got := pullBoardRead(t, item); got != "gone" {
		t.Errorf("stories/s.md is still there: %q", got)
	}
}

// If finish deleted an epic of a board outside the repo in place of moving it, its record and its Results
// would be lost: this goes red.
func TestMovedBoardPRFinishMovesOutside(t *testing.T) {
	f := reconcileTestSetup(t, "", "alpha")
	item, done := f.proj+"/docs/epics/alpha.md", f.proj+"/docs/epics/done/alpha.md"
	pullBoardWrite(t, item, "---\nstatus: active\n---\n\n# alpha\n\n## Results\n\nThe numbers.\n")
	if code := runFinish(f.c); code != 0 || f.out.String() != "moved: "+item+" -> "+done+"\n" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and the moved: line", code, f.out.String(), f.err.String())
	}
	if got, want := pullBoardRead(t, done), "---\nstatus: done\n---\n\n# alpha\n\n## Results\n\nThe numbers.\n"; got != want {
		t.Errorf("epics/done/alpha.md holds %q; want %q", got, want)
	}
	if got := pullBoardRead(t, item); got != "gone" {
		t.Errorf("epics/alpha.md is still there: %q", got)
	}
}

// If finish took an epic off the board while a story of it has an open PR, on the story's branch, combined
// into another PR its prs: names, or of a story only origin's main has yet, that work would be left out of
// main unseen: this goes red. It also does when the refusal leaves the board PR's worktree or opens the PR.
func TestMovedBoardPRFinishRefusesAnOpenStoryPR(t *testing.T) {
	f := boardPRSetup(t)
	pullBoardWrite(t, filepath.Join(f.proj, "epics", "e.md"), "---\nstatus: active\n---\n# e\n")
	pullBoardWrite(t, filepath.Join(f.proj, "stories", "x.md"), "---\nstatus: review\nkind: code\nepic: e\nprs: [https://github.com/o/r/pull/11]\n---\n# x\n")
	refsGit(t, f.proj, "add", "-A")
	refsGit(t, f.proj, "commit", "-q", "-m", "epic")
	refsGit(t, f.proj, "push", "-q", "origin", "main")
	other := filepath.Join(f.root, "other")
	refsGit(t, f.root, "clone", "-q", "origin.git", "other")
	pullBoardWrite(t, filepath.Join(other, "stories", "y.md"), "---\nstatus: ready\nkind: code\nepic: e\n---\n# y\n")
	refsGit(t, other, "add", "-A")
	refsGit(t, other, "commit", "-q", "-m", "y")
	refsGit(t, other, "push", "-q", "origin", "main")
	// The stub's story/<slug> list and pr <n> state come from root/<slug>.prs and root/<n>.state.
	writeExecutable(t, filepath.Join(f.root, "bin", "gh"), `#!/bin/sh
cd '`+f.root+`' || exit 1
case "$*" in
  "repo view "*) echo o/r ;;
  "pr list -R o/r --head story/x "*) cat x.prs 2>/dev/null || echo '[]' ;;
  "pr list -R o/r --head story/y "*) cat y.prs 2>/dev/null || echo '[]' ;;
  "pr view https://github.com/o/r/pull/11 "*) cat 11.state 2>/dev/null || echo '{"state":"MERGED"}' ;;
  "pr list "*) echo '[]' ;;
  "pr create "*) echo made >> created; echo `+boardPRTestURL+` ;;
  *) exit 1 ;;
esac
`)
	for _, tc := range []struct{ name, file, text, pr string }{
		{"on the story's branch", "x.prs", `[{"url":"https://github.com/o/r/pull/8","headRefName":"story/x","isCrossRepository":false}]`, "https://github.com/o/r/pull/8 (x)"},
		{"one its prs: names", "11.state", `{"state":"OPEN"}`, "https://github.com/o/r/pull/11 (x)"},
		{"a story only origin has", "y.prs", `[{"url":"https://github.com/o/r/pull/12","headRefName":"story/y","isCrossRepository":false}]`, "https://github.com/o/r/pull/12 (y)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pullBoardWrite(t, filepath.Join(f.root, tc.file), tc.text+"\n")
			die := "finish: epic e has an open story PR: " + tc.pr + "; finish it once each has merged, or once the user closes one the epic no longer needs"
			f.finishWant(t, finishFailed, "", "swarm: "+die+"\n", die+"\n", "finish", "e")
			for _, p := range []string{"created", "proj-wt/_board-finish-e"} {
				if _, err := os.Lstat(filepath.Join(f.root, p)); err == nil {
					t.Errorf("the refused finish left %s; want no board PR opened and its worktree removed", p)
				}
			}
			if err := os.Remove(filepath.Join(f.root, tc.file)); err != nil {
				t.Fatal(err)
			}
		})
	}
	f.finishWant(t, 0, "deleted: epics/e.md in the board PR "+boardPRTestURL+"\nland it: swarm.sh merge --board "+boardPRTestURL+"\n",
		"board-pr: finish-e is a finish PR: no codex-review\n", "gone", "finish", "e")
}
