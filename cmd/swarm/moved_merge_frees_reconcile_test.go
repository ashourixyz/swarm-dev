package main

// moved_merge_frees_reconcile_test.go holds that a merge keeps .swarm/reconcile.lock only while its own
// reconcile runs: not while it waits on its PR, and not once that reconcile has ended, however it ended.

import (
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A merge waits in the merge queue on PR 7 while a reconcile runs beside it. If the merge held reconcile's lock
// as it waits, the reconcile would give up after its 1 s, story q, whose PR 9 merged, would stay on the board,
// and this goes red. The merge then sees its PR land, and its own reconcile finishes s.
func TestMovedMergeFreesReconcileWhileItWaits(t *testing.T) {
	w := movedMergeAfterNew(t)
	w.queue(movedMergeAfterQueued)
	w.story("proj", "q", "status: review", "prs: https://github.com/o/r/pull/9")
	w.put("pr.9", `{"state":"MERGED"}`)
	merge := *w // its own copy, as run keeps what it printed
	type end struct {
		code int
		out  string
	}
	merged := make(chan end, 1)
	go func() {
		code, out := merge.run([]string{"SWARM_MERGE_POLL=0.2", mergeWaiterLimitVar + "=120", reconcileWaitVar + "=10"}, "merge", movedMergeAfterURL)
		merged <- end{code, out}
	}()
	for until := time.Now().Add(childWait); !strings.Contains(w.read("fx/gh.log"), "isInMergeQueue"); time.Sleep(readPoll) {
		if time.Now().After(until) {
			w.put("queue", "{}")
			t.Fatalf("the merge never read the queue: %+v", <-merged)
		}
	}
	code, out := w.run([]string{reconcileWaitVar + "=1"}, "reconcile")
	select {
	case e := <-merged:
		t.Fatalf("the merge ended before the reconcile did, so it did not wait: %+v", e)
	default:
	}
	if got, want := w.events(), "reconcile q ok (finished)"; code != 0 || got != want {
		t.Errorf("a reconcile beside the waiting merge: exit %d, events.tsv %q; want 0 and %q:\n%s", code, got, want, out)
	}
	w.queue(movedMergeAfterLanded)
	e := <-merged
	if got, want := w.events(), "reconcile q ok (finished)|merge s ok|main-ci s ok|reconcile s ok (finished)"; e.code != 0 || got != want {
		t.Errorf("the merge once its PR landed: exit %d, events.tsv %q; want 0 and %q:\n%s", e.code, got, want, e.out)
	}
}

// movedMergeFreesReconcileSignals has this process catch the stop signals as it does by default: a reconcile a
// signal stopped leaves them ignored, and the next would then never see one.
func movedMergeFreesReconcileSignals() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, stopSignals()...)
	signal.Stop(c)
}

// The reconcile a merge runs takes the lock in the merge's name and process, this test's. If it kept the lock
// once it ended, by success, by failure or by a signal, every other reconcile would wait for as long as the
// merge's process lives, since a lock whose holder runs is never broken: this goes red.
func TestMovedMergeFreesReconcileHoweverItEnds(t *testing.T) {
	const holder = `cat "${0%/bin/gh}/proj/.swarm/reconcile.lock/holder" > "${0%/*}/holder"; `
	for _, tc := range []struct {
		name, gh string
		code     int
	}{
		{"success", `echo '{"state":"OPEN"}' ;;`, 0},
		{"failure", `echo "gh: API rate limit exceeded for user ID 1. (HTTP 403)" >&2; exit 1 ;;`, reconcileDied},
		{"a signal", `kill -TERM $PPID; exec sleep 60 ;;`, signalsExitBase + int(syscall.SIGTERM)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			movedMergeFreesReconcileSignals()
			t.Cleanup(movedMergeFreesReconcileSignals)
			f := reconcileTestSetup(t, `  "pr view") `+holder+tc.gh)
			t.Setenv(stateCallLineVar, "merge "+movedMergeAfterURL)
			code, _ := mergeAfterSteps{c: f.c}.Reconcile(os.Getpid())
			if code != tc.code {
				t.Errorf("exit %d, want %d; stderr %q", code, tc.code, f.err.String())
			}
			held := readyTellTestRead(filepath.Join(f.c.frame.home, "bin", "holder"))
			if !strings.HasPrefix(held, strconv.Itoa(os.Getpid())+" ") || !strings.HasSuffix(held, " merge "+movedMergeAfterURL+"\n") {
				t.Errorf("during the reconcile the lock's holder was %q; want this process and the merge", held)
			}
			if f.held() {
				t.Error("the reconcile lock is still there, and its holder lives on")
			}
		})
	}
}
