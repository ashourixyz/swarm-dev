package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardlock"
)

// What the bash tests of reconcile's lock, its read bounds and its pull held that no Go test did: the whole
// command, in process, over reconcileTestSetup's stubs.

const (
	// movedReconcileHung is a gh that says its pid in the file hung beside it, and sleeps. A TERM goes between.
	movedReconcileHung = `echo $$ > "${0%/*}/hung"; `
	movedReconcileNap  = `exec sleep 60 ;;`
	// movedReconcileSoon is well under that sleep and under a read's default minute, and past any other step.
	movedReconcileSoon = 30 * time.Second
)

// movedReconcileOver is reconcileTestSetup's fixture with the frame of the git project proj in place of its own.
func movedReconcileOver(t *testing.T, gh, proj string, env []string) *reconcileTestFx {
	t.Helper()
	f := reconcileTestSetup(t, gh)
	home := f.c.frame.home
	f.proj = proj
	f.c.frame = readFrame(append(env, envHome+"="+home, envBoardInRepo+"=1", frameEnvAgentNameMax+"=32",
		frameEnvStateDir+"="+proj+"/.swarm/state", frameEnvPaneDir+"="+proj+"/.swarm/panes", frameEnvRetiredLog+"="+proj+"/.swarm/retired.tsv",
		frameEnvEventsLog+"="+proj+"/.swarm/events.tsv", frameEnvAgentKinds+"=code docs"))
	return f
}

// movedReconcileStore is the real store, with refused run after each take of lock that finds it held.
type movedReconcileStore struct {
	store.Files
	lock    string
	refused func()
}

func (s movedReconcileStore) MakeDir(path string) error {
	err := s.Files.MakeDir(path)
	if err != nil && path == s.lock {
		s.refused()
	}
	return err
}

// If reconcile read a PR or the repo before it held .swarm/reconcile.lock, two would act on one board at once; if
// it did not go on once the lock is freed, or kept it, the next would wait; if it broke a lock whose holder runs,
// or did not say which one it gave up on, this goes red.
func TestMovedReconcileWaitsOnTheLock(t *testing.T) {
	setup := func(t *testing.T) (f *reconcileTestFx, lock string, reads func() string) {
		f = reconcileTestSetup(t, `  "pr view") echo "gh $1 $2" >> "${0%/*}/reads"; echo '{"state":"OPEN"}' ;;`)
		bin := filepath.Join(f.c.frame.home, "bin")
		writeExecutable(t, filepath.Join(bin, "git"), "#!/bin/sh\necho \"git $3\" >> \"${0%/*}/reads\"\nexit 1\n")
		f.c.frame.boardInRepo, f.c.frame.env[frameEnvBoardPaths] = true, "docs/stories/"
		lock = f.proj + "/.swarm/reconcile.lock"
		stateHeldLock(t, lock, os.Getppid(), "reconcile")
		return f, lock, func() string {
			b, _ := os.ReadFile(filepath.Join(bin, "reads"))
			return string(b)
		}
	}
	t.Run("freed", func(t *testing.T) {
		f, lock, reads := setup(t)
		tries := 0
		f.c.store = movedReconcileStore{lock: lock, refused: func() {
			if tries++; tries != 2 {
				return
			}
			if got := reads(); got != "" {
				t.Errorf("with the lock held, reconcile read %q; want nothing", got)
			}
			if err := boardlock.Release(store.Files{}, lock, os.Getppid()); err != nil {
				t.Errorf("the lock is not its holder's any more: %v", err)
			}
		}}
		code := reconcileCmd(f.c)
		if got := reads(); code != 0 || f.err.String() != "" || tries != 2 || !strings.Contains(got, "gh pr view\n") || !strings.Contains(got, "git ") {
			t.Errorf("exit %d after %d refused takes, stderr %q, reads %q; want 0 after 2, nothing, and a read by gh and by git", code, tries, f.err.String(), got)
		}
		if f.held() {
			t.Error("the reconcile lock is still there")
		}
	})
	t.Run("held past the wait", func(t *testing.T) {
		f, lock, reads := setup(t)
		t.Setenv(reconcileWaitVar, "1")
		holder := pullBoardRead(t, filepath.Join(lock, boardlock.HolderName))
		start := time.Now()
		code := reconcileCmd(f.c)
		took := time.Since(start)
		state := strings.TrimSuffix(lock, ".lock")
		want := "swarm: board state: " + state + " is locked (" + lock + " is still there after 1s); if no swarm.sh is writing it, remove " + lock + " and run this again\n"
		if code != reconcileDied || f.err.String() != want || f.out.String() != "" || took < time.Second {
			t.Errorf("exit %d after %s, stdout %q, stderr %q; want %d after 1s, nothing and %q", code, took, f.out.String(), f.err.String(), reconcileDied, want)
		}
		if got := reads(); got != "" {
			t.Errorf("reconcile read %q; want nothing", got)
		}
		if got := pullBoardRead(t, filepath.Join(lock, boardlock.HolderName)); got != holder {
			t.Errorf("the lock's holder file is %q; want its holder's %q", got, holder)
		}
	})
}

// If a TERM did not end the gh read in flight, or left its gh running or the lock held, the next reconcile would
// wait or run beside it. If SWARM_RECONCILE_READ_WAIT did not reach the reads of a repo's name and of a branch, a
// hung gh would hold each for a minute; if a cut read were taken for no PR, the pull would take the story's file
// before its build is cleared. Either way this goes red.
func TestMovedReconcileTermDuringARead(t *testing.T) {
	t.Run("a TERM", func(t *testing.T) {
		f := reconcileTestSetup(t, `  "pr view") `+movedReconcileHung+`kill -TERM $PPID; `+movedReconcileNap)
		start := time.Now()
		code := reconcileCmd(f.c)
		if took := time.Since(start); took > movedReconcileSoon {
			t.Errorf("reconcile ended %s after its start; want it stopped at the TERM", took)
		}
		if want := "swarm: reconcile: stopped by SIGTERM\n"; code != 128+int(syscall.SIGTERM) || f.err.String() != want {
			t.Errorf("exit %d, stderr %q; want 143 and %q", code, f.err.String(), want)
		}
		if f.held() {
			t.Error("the reconcile lock is still there")
		}
		pid, err := strconv.Atoi(strings.TrimSpace(pullBoardRead(t, filepath.Join(f.c.frame.home, "bin", "hung"))))
		if err != nil {
			t.Fatalf("the hung gh never ran: %v", err)
		}
		if syscall.Kill(pid, 0) == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Errorf("the hung gh, pid %d, outlived reconcile", pid)
		}
	})
	for name, gh := range map[string]string{
		"the repo's name past its bound": `  "repo view") ` + movedReconcileNap,
		"the branch past its bound": `  "repo view") echo o/r ;;
  "pr list") ` + movedReconcileNap,
	} {
		t.Run(name, func(t *testing.T) {
			proj, env := pullBoardSetup(t)
			refsGit(t, proj, "worktree", "add", "-q", "-b", "story/e", proj+"-wt/e")
			head := refsGit(t, proj, "rev-parse", "HEAD")
			f := movedReconcileOver(t, gh, proj, env)
			t.Setenv(reconcileReadWaitVar, "1")
			start := time.Now()
			code := reconcileCmd(f.c)
			if took := time.Since(start); took > movedReconcileSoon {
				t.Errorf("reconcile took %s; want each read cut after 1s", took)
			}
			out, errs := "cannot read the PRs on story/e; e stays ready\n", "reconcile: not pulling "+proj+": gh cannot read story/e (e); fix that, then run reconcile again\n"
			if code != 0 || f.out.String() != out || f.err.String() != errs {
				t.Errorf("exit %d, stdout %q, stderr %q; want 0, %q and %q", code, f.out.String(), f.err.String(), out, errs)
			}
			if got := refsGit(t, proj, "rev-parse", "HEAD"); got != head {
				t.Errorf("HEAD is %s; want it unpulled at %s", got, head)
			}
		})
	}
}

// If reconcile left a red main whose base is green again, or said or logged more than its main-green line, the
// lead would build a fix for it, or read a line it has no use for: this goes red.
func TestMovedReconcileClearsAGreenMain(t *testing.T) {
	w := fixMainTestSetup(t)
	f := movedReconcileOver(t, "", w.proj, w.env)
	leadReadsTestStub(t, "gh", strings.Replace(leadBasesTestGreenGh, "%s", filepath.Join(w.root, "stub", "gh"), 1))
	red := "2026-12-01T00:00:00Z\tmain-red\t" + fixMainTestRed + "\t-\t" + fixMainTestKey + " test (failure)\n"
	pullBoardWrite(t, w.events, red)
	if code := reconcileCmd(f.c); code != 0 || f.out.String() != "" || f.err.String() != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and nothing", code, f.out.String(), f.err.String())
	}
	if got, want := w.logged(t), "main-red "+fixMainTestRed+", main-green "+fixMainTestGreen; got != want {
		t.Errorf("events.tsv holds %q; want %q", got, want)
	}
	if got, want := pullBoardRead(t, w.events), "\t"+fixMainTestKey+" "+fixMainTestRed; !strings.Contains(got, want) {
		t.Errorf("events.tsv holds %q; want the main-green line to name %q", got, want)
	}
}

// movedReconcileGone is a clone of a real origin whose board has stories d and e, each with its state, where the
// pull is due that deletes d.
func movedReconcileGone(t *testing.T, stateD, stateE string) (proj string, env []string) {
	t.Helper()
	proj, env = pullBoardSetup(t)
	d := filepath.Join(proj, "docs", "stories", "d.md")
	refsGit(t, proj, "checkout", "-q", "--", pullBoardTestItem)
	refsGit(t, proj, "pull", "-q", "--ff-only")
	pullBoardWrite(t, d, pullBoardTestText)
	refsGit(t, proj, "add", "-A")
	refsGit(t, proj, "commit", "-q", "-m", "add d")
	refsGit(t, proj, "rm", "-q", d)
	refsGit(t, proj, "commit", "-q", "-m", "take d off")
	refsGit(t, proj, "push", "-q", "origin", "main")
	refsGit(t, proj, "reset", "-q", "--hard", "HEAD~1")
	pullBoardWrite(t, filepath.Join(proj, ".swarm/board-state/stories/d"), stateD)
	pullBoardWrite(t, filepath.Join(proj, pullBoardTestState), stateE)
	return proj, env
}

// movedReconcilePulled fails the test unless the pull is in, d and its state are gone, and e keeps stateE.
func movedReconcilePulled(t *testing.T, proj, stateE string) {
	t.Helper()
	if head, up := refsGit(t, proj, "rev-parse", "HEAD"), refsGit(t, proj, "rev-parse", "origin/main"); head != up {
		t.Errorf("HEAD is %s after the pull; want the base's %s", head, up)
	}
	for _, path := range []string{"docs/stories/d.md", ".swarm/board-state/stories/d"} {
		if got := pullBoardRead(t, filepath.Join(proj, path)); got != "gone" {
			t.Errorf("%s still holds %q; want it gone", path, got)
		}
	}
	if got := pullBoardRead(t, filepath.Join(proj, pullBoardTestState)); got != stateE {
		t.Errorf("e's state is %q; want %q", got, stateE)
	}
}

// If the command did not drop the state of a story a board PR took off the board, a new story with its slug would
// read the old one's status and escalation; if it dropped the state of one still there, that story would lose its
// own; if it said d finished, the logs would count a build that never merged. Each way this goes red.
func TestMovedReconcileDropsAGoneStory(t *testing.T) {
	const kept = "status: blocked\nstatus@base: ready\n"
	proj, env := movedReconcileGone(t, "kind: lead\nkind@base: code\nescalated_from: code\nescalated_from@base:\n", kept)
	block := filepath.Join(proj, ".swarm/escalated/d")
	pullBoardWrite(t, block, "**Escalated.** d failed twice.\n")
	f := movedReconcileOver(t, "", proj, env)
	if code := reconcileCmd(f.c); code != 0 || f.out.String() != "" || f.err.String() != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and nothing", code, f.out.String(), f.err.String())
	}
	movedReconcilePulled(t, proj, kept)
	if got := pullBoardRead(t, block); got != "gone" {
		t.Errorf("d's escalated block still holds %q; want it gone", got)
	}
	if got := pullBoardRead(t, filepath.Join(proj, ".swarm", "events.tsv")); got != "gone" {
		t.Errorf("events.tsv holds %q; want no line, as d was dropped and not finished", got)
	}
}

// d's PR is open when the batch reads it and merges before the pull, which deletes d. If reconcile judged d by the
// batch once the pull is in, or finished it without clearing its build or logging it, the build would be left with
// no story to clear it by: this goes red.
func TestMovedReconcileFinishesAGoneStory(t *testing.T) {
	const url = "https://github.com/o/r/pull/"
	const kept = "status: review\nstatus@base: ready\nprs: " + url + "2\nprs@base:\n"
	proj, env := movedReconcileGone(t, strings.Replace(kept, "pull/2", "pull/1", 1), kept)
	refsGit(t, proj, "worktree", "add", "-q", "-b", "story/d", proj+"-wt/d")
	f := movedReconcileOver(t, `  "api graphql") echo '{"data":{"repository":{"p1":{"state":"OPEN"},"p2":{"state":"OPEN"}}}}' ;;
  "pr view") [ "$3" = `+url+`1 ] || exit 1; echo '{"state":"MERGED"}' ;;
  "pr list") echo '[]' ;;`, proj, env)
	code := reconcileCmd(f.c)
	if want := "merged: d, its file already pulled off the board\n"; code != 0 || !strings.HasSuffix(f.out.String(), want) || f.err.String() != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0, %q last and nothing", code, f.out.String(), f.err.String(), want)
	}
	movedReconcilePulled(t, proj, kept)
	if _, err := os.Stat(proj + "-wt/d"); err == nil {
		t.Error("d's worktree is still there")
	}
	if got := refsGit(t, proj, "branch", "--list", "story/d"); got != "" {
		t.Errorf("d's branch %q is still there", got)
	}
	if got := pullBoardRead(t, filepath.Join(proj, ".swarm", "events.tsv")); !strings.Contains(got, "\treconcile\td\t") || !strings.HasSuffix(got, "\tok (finished)\n") {
		t.Errorf("events.tsv holds %q; want d finished", got)
	}
}

// If reconcile, run from the lead's pane, said it closed a merged story's idle review agent and did not, or left
// the story's tab or its record, each merge would leave a pane that nothing closes: this goes red.
func TestMovedReconcileClosesTheReviewAgent(t *testing.T) {
	movedCloseRun(t, []movedCloseCase{{"from the lead's pane", func(f *movedClose) {
		f.merged("s", 41)
		f.built("review-s", "review")
		f.tabs += ",w:t20 s"
		f.record("s", "w:p201 s", "w:p202 review-s")
		f.pane("s", "w:p201", "w:t20", "idle")
		f.pane("review-s", "w:p202", "w:t20", "idle")
		f.from("w:me", 0, "reconcile")
		f.eq("w:p201 w:t20|gone|", f.closed()+"|"+f.recorded("s")+"|"+f.left("s"))
		f.silent("left open", "may still be open")
	}}})
}
