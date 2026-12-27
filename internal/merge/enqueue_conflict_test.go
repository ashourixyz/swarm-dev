package merge

import (
	"strings"
	"testing"
)

// The queue branch's answer to a conflict (queueEnqueueRun.resolve), on queueEnqueueFake's steps.

const (
	// queueConflictLine is queued's line for a PR GitHub reads as DIRTY.
	queueConflictLine = "#7 conflicts with main (GitHub reads it DIRTY), and the merge queue never takes a PR that conflicts " +
		"(auto-merge is off), which only the builder can resolve: merge origin/main in, push, and merge the new head"
	queueConflictThird  = "3333333333333333333333333333333333333333"
	queueConflictFourth = "4444444444444444444444444444444444444444"
	queueConflictURL    = "https://github.com/o/r/pull/7"
)

// rounds are the direct branch's steps a resolved head runs. Moved and Update have no stand-in: the
// queue tests the head on the base it lands on, so a call of either panics.
func (f *queueEnqueueFake) rounds() RoundSteps {
	return RoundSteps{
		PullForward: func(old, next string) { f.log("pull %s %s", old, next) },
		Clock:       func() string { return "on 500" },
		CI: func(old, head, left string) (bool, string, string) {
			f.log("ci %s %s %s", old, head, left)
			return f.ci == "", "red", f.ci
		},
		PRNow: func(head string) (bool, string) {
			f.log("pr_now %s", head)
			if f.prNow == "landed" {
				return true, ""
			}
			return false, f.prNow
		},
		Dropped: func(head string) (string, string) {
			f.log("dropped %s", head)
			if f.dropped == "" {
				return "", ""
			}
			return f.dropped, "dropped-lines"
		},
		Take: func(string) (string, string, string) { f.log("take again"); return "lock2", "", "" },
		Free: func(lock string) { f.log("free %s", lock) },
	}
}

// queueConflictQueued is the queued: line for head.
func queueConflictQueued(head string) string {
	return "queued: s #7 (head " + head[:7] + "); waiting for the merge queue\n"
}

// queueConflictTry is the calls of one enqueue of head, from the red-base step under lock to its wait.
func queueConflictTry(head, lock string) string {
	return "red_base o/r main\ngh pr merge 7 --repo o/r --auto --match-head-commit " + head + "\nfree " + lock +
		"\nlook --clock\nci_gate queued o/r 7 " + head + " main SINCE 1800 1\n"
}

// queueConflictWaited is the calls from a conflict at old that Resolve made next of, to the PR's read
// under the lock taken again.
func queueConflictWaited(old, next string) string {
	return "resolve " + old + "\npull " + old + " " + next + "\nci " + old + " " + next + " 500\ntake again\npr_now " + next + "\n"
}

// A conflict the queue will not take is resolved as the direct branch resolves one: the head Resolve
// makes waits for its CI with no lock, passes the PR's read, the dropped-lines hold and the red-base step
// under it, and is enqueued pinned. If merge refused the conflict with no try, enqueued the old head,
// skipped any of those steps, resolved on another route or more than RoundsMax times, lost the hold's
// kind, or kept the lock of a PR that merged elsewhere, its row goes red.
func TestQueueEnqueueResolvesAConflict(t *testing.T) {
	const h1, h2, h3, h4 = queueEnqueueHead, queueEnqueueOther, queueConflictThird, queueConflictFourth
	conflict := queueEnqueueAnswer{rc: queuedConflict, out: queueConflictLine}
	merged := queueEnqueueAnswer{out: "merged " + queueEnqueueOwn}
	start := "merge queue: main has one, so #7 goes through it\n" + queueConflictQueued(h1)
	first := "--- calls\nlook\ntake o/r main\n" + queueConflictTry(h1, "lock")
	waited := queueConflictWaited(h1, h2)
	cases := map[string]struct {
		f          queueEnqueueFake
		ends, then string // how it ended after the first queued: line, and the calls after the first wait
	}{
		"resolved": {queueEnqueueFake{queued: []queueEnqueueAnswer{conflict, merged}, resolved: []string{h2}},
			queueConflictQueued(h2) + "merged: #7 through the merge queue (head 2222222, merge commit aaaaaaa); waiting for CI on main\n" +
				"END oid=" + queueEnqueueBatch + " moid=" + queueEnqueueOwn + " exact= bad= lock=free\nexit 0\n",
			waited + "dropped " + h2 + "\n" + queueConflictTry(h2, "lock2") +
				"record merge s ok\nci_gate pushed o/r main " + queueEnqueueOwn + " 0\n"},
		"not resolved": {queueEnqueueFake{queued: []queueEnqueueAnswer{conflict}},
			"REFUSED: " + queueConflictLine + "\nexit 1\n", "resolve " + h1 + "\n"},
		"its CI red": {queueEnqueueFake{queued: []queueEnqueueAnswer{conflict}, resolved: []string{h2}, ci: "base merged, red: x"},
			"REFUSED: base merged, red: x\nexit 1\n", strings.Replace(waited, "take again\n", "", 1)},
		"pushed over": {queueEnqueueFake{queued: []queueEnqueueAnswer{conflict}, resolved: []string{h2}, prNow: "base merged, head moved: x"},
			"REFUSED: base merged, head moved: x\nexit 1\n", waited + "free lock2\n"},
		"merged elsewhere": {queueEnqueueFake{queued: []queueEnqueueAnswer{conflict}, resolved: []string{h2}, prNow: "landed"},
			"LANDED: already merged: " + queueConflictURL + " merged while this run waited on 2222222, by another swarm.sh merge or by hand; reconciling\nexit 0\n",
			waited + "free lock2\n"},
		"dropped lines": {queueEnqueueFake{queued: []queueEnqueueAnswer{conflict}, resolved: []string{h2}, dropped: "held: s"},
			"REFUSED: held: s\nexit 1\nhold=dropped-lines\n", waited + "dropped " + h2 + "\nfree lock2\n"},
		"base red since": {queueEnqueueFake{queued: []queueEnqueueAnswer{conflict}, resolved: []string{h2}, red: "main went red", redAt: 2},
			"REFUSED: main went red\nexit 1\n", waited + "dropped " + h2 + "\nred_base o/r main\nfree lock2\n"},
		"again, not resolved": {queueEnqueueFake{queued: []queueEnqueueAnswer{conflict, conflict}, resolved: []string{h2}},
			queueConflictQueued(h2) + "REFUSED: " + queueConflictLine + "; " + PullFirst + "\nexit 1\n",
			waited + "dropped " + h2 + "\n" + queueConflictTry(h2, "lock2") + "resolve " + h2 + "\n"},
		"past the rounds": {queueEnqueueFake{queued: []queueEnqueueAnswer{conflict, conflict, conflict, conflict}, resolved: []string{h2, h3, h4, h1}},
			queueConflictQueued(h2) + queueConflictQueued(h3) + queueConflictQueued(h4) +
				"not resolved: " + queueConflictURL + "'s conflict with main: this run has resolved 3 already\n" +
				"REFUSED: " + queueConflictLine + "; " + PullFirst + "\nexit 1\n",
			waited + "dropped " + h2 + "\n" + queueConflictTry(h2, "lock2") +
				queueConflictWaited(h2, h3) + "dropped " + h3 + "\n" + queueConflictTry(h3, "lock2") +
				queueConflictWaited(h3, h4) + "dropped " + h4 + "\n" + queueConflictTry(h4, "lock2")},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			c.f.looks, c.f.takes = []string{"on 600", "on 590", "on 580", "on 570", "on 560"}, []string{""}
			c.f.pushed = queueEnqueueAnswer{out: queueEnqueueBatch}
			if got, want := c.f.run(t), start+c.ends+first+c.then; got != want {
				t.Errorf("QueueEnqueue did\n%s\nwant\n%s", got, want)
			}
		})
	}
	t.Run("on --board", func(t *testing.T) {
		f := queueEnqueueFake{queued: []queueEnqueueAnswer{conflict}, resolved: []string{h2}, only: "--board",
			looks: []string{"on 600", "on 590"}, takes: []string{""}}
		want := start + "REFUSED: " + queueConflictLine + "\nexit 1\n" + strings.Replace(first, "red_base o/r main\n", "", 1)
		if got := f.run(t); got != want {
			t.Errorf("QueueEnqueue did\n%s\nwant\n%s", got, want)
		}
	})
}
