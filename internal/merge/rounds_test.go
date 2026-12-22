package merge

import (
	"strings"
	"testing"
)

// Rounds through stub steps, each case as bash's base_rounds ran it with the same stubs (the PR body's
// record.sh): every step a case calls logs one line of its trace, in order, and the trace ends with
// how the rounds ended. Each step's answers are the case's queue for it, read in order, and mean what
// they mean to record.sh's stub of that step.

// The heads the cases name, and the answers more than one case gives.
const (
	roundH0    = "aaaaaaaa0"
	roundH1    = "bbbbbbbb1"
	roundH2    = "cccccccc2"
	roundH3    = "dddddddd3"
	roundRed   = "red|base merged, red: CI is red on bbbbbbb"
	roundNoRun = "norun|base merged, no workflow run: ci.yml has no run on bbbbbbb"
	roundLimit = "limit merge has waited 4h on https://github.com/o/r/pull/7, its limit: run swarm.sh merge again"
)

// roundCase is one case: the head the rounds start on and each step's answers, record.sh's Q_<step>.
type roundCase struct {
	head string
	q    map[string][]string
}

// roundCases are record.sh's scenarios. merged answers n, n unless a case says otherwise.
var roundCases = map[string]roundCase{
	"nothing-behind": {q: map[string][]string{"moved": {"none"}}},
	"moved-refuse":   {q: map[string][]string{"moved": {"refuse cannot tell whether main moved past aaaaaaa's CI: the compare took over 30s"}}},
	"one-round": {q: map[string][]string{"moved": {"behind 2", "none"}, "update": {roundH1}, "look": {"on 300"}, "ci": {"green"},
		"take": {"L1"}, "prnow": {"open"}}},
	"update-refuse": {q: map[string][]string{"moved": {"behind 2"}, "update": {"refuse base merged, conflict: main conflicts with aaaaaaa"}}},
	"base-merged-first": {head: roundH1, q: map[string][]string{"merged": {"y", "y"}, "from": {roundH0}, "look": {"on 200"},
		"ci": {"green"}, "take": {"L1"}, "prnow": {"open"}, "moved": {"none"}}},
	"base-merged-no-from": {head: roundH1, q: map[string][]string{"merged": {"y", "y"}, "from": {""}, "look": {"on -"},
		"ci": {"green"}, "take": {"L1"}, "prnow": {"open"}, "moved": {"none"}}},
	"landed-in-wait": {q: map[string][]string{"moved": {"behind 2"}, "update": {roundH1}, "look": {"on 300"}, "ci": {"green"},
		"take": {"L1"}, "prnow": {"landed"}}},
	"push-in-wait": {q: map[string][]string{"moved": {"behind 2"}, "update": {roundH1}, "look": {"on 300"}, "ci": {"green"},
		"take": {"L1"}, "prnow": {"refuse base merged, head moved: https://github.com/o/r/pull/7's head moved from bbbbbbb to eeeeeee"}}},
	"failed-wait": {q: map[string][]string{"moved": {"behind 2"}, "update": {roundH1}, "look": {"on 300", "on 250"},
		"ci": {roundRed}, "prnow": {"open"}}},
	"norun-moved": {q: map[string][]string{"moved": {"behind 2", "behind 1", "behind 1", "none"}, "update": {roundH1, roundH2},
		"look": {"on 300", "on 280", "on 200"}, "ci": {roundNoRun, "green"}, "prnow": {"open", "open", "open"}, "take": {"L1", "L2"}}},
	"norun-still": {q: map[string][]string{"moved": {"behind 2", "none"}, "update": {roundH1}, "look": {"on 300", "on 280"},
		"ci": {roundNoRun}, "prnow": {"open"}}},
	"cap-green": {q: map[string][]string{"moved": {"behind 1", "behind 1", "behind 1", "behind 1"}, "update": {roundH1, roundH2, roundH3},
		"look": {"on 300", "on 200", "on 100"}, "ci": {"green", "green", "green"}, "take": {"L1", "L2", "L3"},
		"prnow": {"open", "open", "open"}}},
	"cap-norun": {q: map[string][]string{"moved": {"behind 1", "behind 1", "behind 1", "behind 1", "behind 1"},
		"update": {roundH1, roundH2, roundH3}, "look": {"on 300", "on 200", "on 100", "on 90"}, "ci": {"green", "green", roundNoRun},
		"take": {"L1", "L2", "L3"}, "prnow": {"open", "open", "open", "open"}}},
	"resolved-pass": {q: map[string][]string{"moved": {"behind 2", "none"}, "update": {roundH1 + " resolved"}, "look": {"on 300"},
		"ci": {"green"}, "take": {"L1"}, "prnow": {"open"}, "dropped": {"pass"}}},
	"resolved-held": {q: map[string][]string{"moved": {"behind 2"}, "update": {roundH1 + " resolved"}, "look": {"on 300"},
		"ci": {"green"}, "take": {"L1"}, "dropped": {"held|held: s (dropped base lines: 1, first a.txt: x); the builder restores them"}}},
	"clock-limit-before": {q: map[string][]string{"moved": {"behind 2"}, "update": {roundH1}, "look": {roundLimit}}},
	"clock-merged": {q: map[string][]string{"moved": {"behind 2"}, "update": {roundH1},
		"look": {"merged already merged: https://github.com/o/r/pull/7 merged while this run waited"}}},
	"clock-limit-after": {q: map[string][]string{"moved": {"behind 2"}, "update": {roundH1}, "look": {"on 300", roundLimit},
		"ci": {roundRed}, "prnow": {"open"}}},
	"clock-landed-first": {q: map[string][]string{"moved": {"behind 2"}, "update": {roundH1}, "look": {"on 300"}, "ci": {roundRed},
		"prnow": {"landed"}}},
	"take-landed": {q: map[string][]string{"moved": {"behind 2"}, "update": {roundH1}, "look": {"on 300"}, "ci": {"green"},
		"take": {"landed already merged: https://github.com/o/r/pull/7 merged while this run waited for the lock"}}},
	"take-refuse": {q: map[string][]string{"moved": {"behind 2"}, "update": {roundH1}, "look": {"on 300"}, "ci": {"green"},
		"take": {"refuse another swarm.sh merge into main of o/r has held the lock for 600s"}}},
}

// roundWants are record.sh's traces, one per case, as bash printed them.
var roundWants = map[string]string{
	"nothing-behind": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
end head=aaaaaaaa0 lock=L0 landed=`,
	"moved-refuse": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
refuse cannot tell whether main moved past aaaaaaa's CI: the compare took over 30s
end head=aaaaaaaa0 lock=L0 landed=`,
	"one-round": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow bbbbbbbb1
moved bbbbbbbb1 merged=1
end head=bbbbbbbb1 lock=L1 landed=`,
	"update-refuse": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
refuse base merged, conflict: main conflicts with aaaaaaa
end head=aaaaaaaa0 lock= landed=`,
	"base-merged-first": `merged bbbbbbbb1
mergedfrom bbbbbbbb1
free L0
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=200
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow bbbbbbbb1
merged bbbbbbbb1
moved bbbbbbbb1 merged=1
end head=bbbbbbbb1 lock=L1 landed=`,
	"base-merged-no-from": `merged bbbbbbbb1
mergedfrom bbbbbbbb1
free L0
look --clock
ci bbbbbbbb1 bbbbbbbb1 left=-
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow bbbbbbbb1
merged bbbbbbbb1
moved bbbbbbbb1 merged=1
end head=bbbbbbbb1 lock=L1 landed=`,
	"landed-in-wait": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow bbbbbbbb1
end head=bbbbbbbb1 lock=L1 landed=1`,
	"push-in-wait": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow bbbbbbbb1
refuse base merged, head moved: https://github.com/o/r/pull/7's head moved from bbbbbbb to eeeeeee
end head=bbbbbbbb1 lock=L1 landed=`,
	"failed-wait": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
prnow bbbbbbbb1
look --clock
refuse base merged, red: CI is red on bbbbbbb
end head=bbbbbbbb1 lock= landed=`,
	"norun-moved": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
prnow bbbbbbbb1
look --clock
moved bbbbbbbb1 merged=1
take GitHub's merge of main made bbbbbbb, whose wait ended on no workflow run: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow bbbbbbbb1
moved bbbbbbbb1 merged=1
free L1
update bbbbbbbb1 1 merged=1
pull bbbbbbbb1 cccccccc2
look --clock
ci bbbbbbbb1 cccccccc2 left=200
take GitHub's merge of main made ccccccc, which is green: once that merge is done, wait-pr --head cccccccc2 https://github.com/o/r/pull/7, then merge --head cccccccc2 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow cccccccc2
moved cccccccc2 merged=1
end head=cccccccc2 lock=L2 landed=`,
	"norun-still": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
prnow bbbbbbbb1
look --clock
moved bbbbbbbb1 merged=1
refuse base merged, no workflow run: ci.yml has no run on bbbbbbb
end head=bbbbbbbb1 lock= landed=`,
	"cap-green": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 1 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow bbbbbbbb1
moved bbbbbbbb1 merged=1
free L1
update bbbbbbbb1 1 merged=1
pull bbbbbbbb1 cccccccc2
look --clock
ci bbbbbbbb1 cccccccc2 left=200
take GitHub's merge of main made ccccccc, which is green: once that merge is done, wait-pr --head cccccccc2 https://github.com/o/r/pull/7, then merge --head cccccccc2 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow cccccccc2
moved cccccccc2 merged=1
free L2
update cccccccc2 1 merged=1
pull cccccccc2 dddddddd3
look --clock
ci cccccccc2 dddddddd3 left=100
take GitHub's merge of main made ddddddd, which is green: once that merge is done, wait-pr --head dddddddd3 https://github.com/o/r/pull/7, then merge --head dddddddd3 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow dddddddd3
moved dddddddd3 merged=1
refuse base merged, still moving: main gained code ddddddd lacks again after 3 rounds of merging it into https://github.com/o/r/pull/7 and waiting for CI (MERGE_BASE_ROUNDS); ddddddd is green on main as it was: once main is quiet, wait-pr --head dddddddd3 https://github.com/o/r/pull/7, then merge --head dddddddd3 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
end head=dddddddd3 lock=L3 landed=`,
	"cap-norun": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 1 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow bbbbbbbb1
moved bbbbbbbb1 merged=1
free L1
update bbbbbbbb1 1 merged=1
pull bbbbbbbb1 cccccccc2
look --clock
ci bbbbbbbb1 cccccccc2 left=200
take GitHub's merge of main made ccccccc, which is green: once that merge is done, wait-pr --head cccccccc2 https://github.com/o/r/pull/7, then merge --head cccccccc2 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow cccccccc2
moved cccccccc2 merged=1
free L2
update cccccccc2 1 merged=1
pull cccccccc2 dddddddd3
look --clock
ci cccccccc2 dddddddd3 left=100
prnow dddddddd3
look --clock
moved dddddddd3 merged=1
take GitHub's merge of main made ddddddd, whose wait ended on no workflow run: once that merge is done, wait-pr --head dddddddd3 https://github.com/o/r/pull/7, then merge --head dddddddd3 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
prnow dddddddd3
moved dddddddd3 merged=1
refuse base merged, still moving: main gained code ddddddd lacks again after 3 rounds of merging it into https://github.com/o/r/pull/7 and waiting for CI (MERGE_BASE_ROUNDS); ddddddd had a pull_request workflow with no run when its wait ended: once main is quiet, wait-pr --head dddddddd3 https://github.com/o/r/pull/7, then merge --head dddddddd3 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
end head=dddddddd3 lock=L3 landed=`,
	"resolved-pass": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
dropped bbbbbbbb1
prnow bbbbbbbb1
moved bbbbbbbb1 merged=1
end head=bbbbbbbb1 lock=L1 landed=`,
	"resolved-held": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
dropped bbbbbbbb1
refuse held: s (dropped base lines: 1, first a.txt: x); the builder restores them hold=dropped-lines
end head=bbbbbbbb1 lock=L1 landed=`,
	"clock-limit-before": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
refuse merge has waited 4h on https://github.com/o/r/pull/7, its limit: run swarm.sh merge again
end head=bbbbbbbb1 lock= landed=`,
	"clock-merged": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
landed already merged: https://github.com/o/r/pull/7 merged while this run waited
end head=bbbbbbbb1 lock= landed=`,
	"clock-limit-after": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
prnow bbbbbbbb1
look --clock
refuse merge has waited 4h on https://github.com/o/r/pull/7, its limit: run swarm.sh merge again
end head=bbbbbbbb1 lock= landed=`,
	"clock-landed-first": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
prnow bbbbbbbb1
end head=bbbbbbbb1 lock= landed=1`,
	"take-landed": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
landed already merged: https://github.com/o/r/pull/7 merged while this run waited for the lock
end head=bbbbbbbb1 lock= landed=`,
	"take-refuse": `merged aaaaaaaa0
merged aaaaaaaa0
moved aaaaaaaa0 merged=
free L0
update aaaaaaaa0 2 merged=
pull aaaaaaaa0 bbbbbbbb1
look --clock
ci aaaaaaaa0 bbbbbbbb1 left=300
take GitHub's merge of main made bbbbbbb, which is green: once that merge is done, wait-pr --head bbbbbbbb1 https://github.com/o/r/pull/7, then merge --head bbbbbbbb1 https://github.com/o/r/pull/7; the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree
refuse another swarm.sh merge into main of o/r has held the lock for 600s
end head=bbbbbbbb1 lock= landed=`,
}

// roundStub is the steps of one case: its answers left, the trace so far and the lock it holds.
type roundStub struct {
	t     *testing.T
	q     map[string][]string
	trace []string
	held  string
}

// pop is step's next answer, "" once none is left, as bash's ${Q[i]-} gives.
func (st *roundStub) pop(step string) string {
	q := st.q[step]
	if len(q) == 0 {
		return ""
	}
	st.q[step] = q[1:]
	return q[0]
}

func (st *roundStub) log(line string) { st.trace = append(st.trace, line) }

// roundFlag is a bool as bash's flags print it: 1 or empty.
func roundFlag(b bool) string {
	if b {
		return "1"
	}
	return ""
}

func (st *roundStub) steps() RoundSteps {
	return RoundSteps{
		Merged:     func(head string) bool { st.log("merged " + head); return st.pop("merged") == "y" },
		MergedFrom: func(head string) string { st.log("mergedfrom " + head); return st.pop("from") },
		Moved: func(head string, merged bool) (string, string) {
			st.log("moved " + head + " merged=" + roundFlag(merged))
			a := st.pop("moved")
			if n, ok := strings.CutPrefix(a, "behind "); ok {
				return n, ""
			}
			if a == "none" {
				return "", ""
			}
			return "", strings.TrimPrefix(a, "refuse ")
		},
		Update: func(head, behind string, merged bool) (string, bool, string) {
			st.log("update " + head + " " + behind + " merged=" + roundFlag(merged))
			a := st.pop("update")
			if why, ok := strings.CutPrefix(a, "refuse "); ok {
				return "", false, why
			}
			next, resolved := strings.CutSuffix(a, " resolved")
			return next, resolved, ""
		},
		PullForward: func(old, next string) { st.log("pull " + old + " " + next) },
		Clock:       func() string { st.log("look --clock"); return st.pop("look") },
		CI: func(old, head, left string) (bool, string, string) {
			st.log("ci " + old + " " + head + " left=" + left)
			if st.held != "" {
				st.t.Errorf("CI waited on %s with the lock %s held", head, st.held)
			}
			a := st.pop("ci")
			if why, ok := strings.CutPrefix(a, "norun|"); ok {
				return false, BaseCINoRun, why
			}
			return a == "green", "", strings.TrimPrefix(a, "red|")
		},
		PRNow: func(head string) (bool, string) {
			st.log("prnow " + head)
			a := st.pop("prnow")
			if a == "open" || a == "landed" {
				return a == "landed", ""
			}
			return false, strings.TrimPrefix(a, "refuse ")
		},
		Dropped: func(head string) (string, string) {
			st.log("dropped " + head)
			if a := st.pop("dropped"); a != "pass" {
				return strings.TrimPrefix(a, "held|"), "dropped-lines"
			}
			return "", ""
		},
		Take: func(then string) (string, string, string) {
			st.log("take " + then)
			if st.held != "" {
				st.t.Errorf("took the lock with %s still held", st.held)
			}
			a := st.pop("take")
			if line, ok := strings.CutPrefix(a, "landed "); ok {
				return "", line, ""
			}
			if why, ok := strings.CutPrefix(a, "refuse "); ok {
				return "", "", why
			}
			st.held = a
			return a, "", ""
		},
		Free: func(lock string) {
			st.log("free " + lock)
			if lock != st.held {
				st.t.Errorf("freed %s, holding %q", lock, st.held)
			}
			st.held = ""
		},
	}
}

// end logs how the rounds ended, as record.sh's merge_fail, merge_landed and end print it.
func (st *roundStub) end(out RoundsOut) {
	if out.Refusal != "" {
		hold := ""
		if out.Hold != "" {
			hold = " hold=" + out.Hold
		}
		st.log("refuse " + out.Refusal + hold)
	}
	if out.LandedLine != "" {
		st.log("landed " + out.LandedLine)
	}
	st.log("end head=" + out.Head + " lock=" + out.Lock + " landed=" + roundFlag(out.Landed))
}

// roundRunCase runs case name's rounds from lock L0 and gives its trace. The stub holds L0 as
// merge_pr's lock does.
func roundRunCase(t *testing.T, name string) string {
	t.Helper()
	c, ok := roundCases[name]
	if !ok {
		t.Fatalf("no case %s", name)
	}
	q := map[string][]string{"merged": {"n", "n"}}
	for k, v := range c.q {
		q[k] = append([]string(nil), v...)
	}
	head := c.head
	if head == "" {
		head = roundH0
	}
	st := &roundStub{t: t, q: q, held: "L0"}
	st.end(Rounds(RoundArgs{Head: head, Base: "main", URL: "https://github.com/o/r/pull/7", Lock: "L0"}, st.steps()))
	return strings.Join(st.trace, "\n")
}

// TestRoundsAsBash runs every case against bash's trace. If Rounds kept the lock through a wait, ran
// the cap a round late, said to pull first on round 0, dropped the clock's look after a failed wait,
// or called any step out of bash's order, a trace would differ.
func TestRoundsAsBash(t *testing.T) {
	if len(roundCases) != len(roundWants) {
		t.Fatalf("%d cases, %d wants", len(roundCases), len(roundWants))
	}
	for name, want := range roundWants {
		t.Run(name, func(t *testing.T) {
			if got := roundRunCase(t, name); got != want {
				t.Errorf("trace:\n%s\nwant (bash's):\n%s", got, want)
			}
		})
	}
}
