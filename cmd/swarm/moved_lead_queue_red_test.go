package main

// The main-red: lines, and the fix-main run a poll starts for a red base head that no main-red line of
// events.tsv covers. Each run is a real process: the stub project's swarm.sh runs this test binary as the
// command.

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/leadwait"
)

// Three base heads, and the fix-main story of the first.
const (
	movedLeadQueueB1 = "3333333333333333333333333333333333333333"
	movedLeadQueueB2 = "4444444444444444444444444444444444444444"
	movedLeadQueueB3 = "5555555555555555555555555555555555555555"

	movedLeadQueueFix      = "docs/stories/fix-main-3333333.md"
	movedLeadQueueLogB1    = ".swarm/lead/fix-main-3333333.log"
	movedLeadQueueLock     = ".swarm/fix-main.o-r-main.lock"
	movedLeadQueueLockWait = "SWARM_LOCK_WAIT=60"
	movedLeadQueueMerge    = "77 bash /x/bin/swarm.sh merge https://github.com/o/r/pull/9\n"
)

// movedLeadQueueBase is a project whose origin's default branch is main, with a held story the lead is not
// told of: no run has saved a queue, so a poll prints only its alerts. A swarm.sh merge of one of the
// repo's PRs runs, which holds back every fix-main run until a test takes the file ps away.
func movedLeadQueueBase(t *testing.T, cfg ...string) *movedLeadQueue {
	t.Helper()
	m := movedLeadQueueNew(t, cfg...)
	m.unset("proj/.swarm/lead/seen")
	m.item("h", "kind: lead", "status: ready", "escalated_from: code", "held_for: paused")
	m.set("default", "main\n")
	m.set("ps", movedLeadQueueMerge)
	m.commands(cfg...)
	t.Cleanup(func() {
		for _, row := range strings.Split(m.read(".swarm/lead/fixes"), "\n") {
			if f := strings.Fields(row); len(f) > 5 {
				if pid, err := strconv.Atoi(f[5]); err == nil && pid > 1 {
					_ = syscall.Kill(-pid, syscall.SIGKILL)
				}
			}
		}
	})
	return m
}

// base makes branch's head sha, with these check runs: each `<name>:<conclusion>`, or `<name>:` for one
// still running. A run's failure is in Actions run 99.
func (m *movedLeadQueue) base(branch, sha string, checks ...string) {
	m.t.Helper()
	m.set("base."+branch, sha+"\n")
	var runs []string
	for _, c := range checks {
		name, conclusion, _ := strings.Cut(c, ":")
		state := `"status":"completed","conclusion":"` + conclusion + `"`
		if conclusion == "" {
			state = `"status":"in_progress","conclusion":null`
		}
		runs = append(runs, `{"name":"`+name+`",`+state+`,"html_url":"https://github.com/o/r/actions/runs/99/job/1"}`)
	}
	m.set(sha+".checks", `{"total_count":`+strconv.Itoa(len(runs))+`,"check_runs":[`+strings.Join(runs, ",")+`]}`)
}

// requires makes the base require these checks.
func (m *movedLeadQueue) requires(checks ...string) {
	m.t.Helper()
	m.set("rules", `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"`+
		strings.Join(checks, `"},{"context":"`)+`"}]}}]`)
}

// movedLeadQueueRed is the main-red: line for sha on base with checks red, or test for none given, its exit
// by default a red head's while a fix-main run would write its story.
func movedLeadQueueRed(sha, base, exit string, checks ...string) string {
	if exit == "" {
		exit = "wait for fix-main-" + sha[:7] + ", which a fix-main run is writing and next then names first"
	}
	return "main-red: " + sha[:7] + " o/r " + base + " (" + append(checks, "test (failure)")[0] + "), exit: " + exit
}

// reds is the main-red: lines the last poll's queue holds.
func (m *movedLeadQueue) reds() string {
	var lines []string
	for _, l := range strings.Split(m.read(".swarm/lead/seen"), "\n") {
		if strings.HasPrefix(l, "main-red: ") {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

// loggedRed logs the main-red a merge writes for sha on base.
func (m *movedLeadQueue) loggedRed(sha, base string) {
	m.t.Helper()
	m.event("main-red", sha, 0, "o/r "+base+" test (failure)")
}

// greened is whether events.tsv says sha's green cleared the red at red.
func (m *movedLeadQueue) greened(sha, red string) bool {
	return strings.Contains(m.read(".swarm/events.tsv"), "\tmain-green\t"+sha+"\tw:lead\to/r main "+red+"\n")
}

// runs is how many fix-main runs wait --lead started for sha, from their log.
func (m *movedLeadQueue) runs(sha string) int {
	return strings.Count("\n"+m.read(".swarm/lead/fix-main-"+sha[:7]+".log"), "\nrun ")
}

// runPid is the pid of sha's last run, 0 for none.
func (m *movedLeadQueue) runPid(sha string) int {
	for _, row := range strings.Split(m.read(".swarm/lead/fixes"), "\n") {
		if f := strings.Fields(row); len(f) > 5 && f[2] == sha {
			pid, _ := strconv.Atoi(f[5])
			return pid
		}
	}
	return 0
}

// runEnds waits for sha's last run to exit, and fails the test when there is none or it runs on for 60 s.
func (m *movedLeadQueue) runEnds(sha string) {
	m.t.Helper()
	pid := m.runPid(sha)
	for end := time.Now().Add(time.Minute); pid > 0 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
	}
	m.t.Fatalf("the fix-main run for %s, pid %d, did not end; its log: %q", sha[:7], pid, m.read(".swarm/lead/fix-main-"+sha[:7]+".log"))
}

// fixLocked has this live process hold the lock a fix-main run writes under, so each run waits on it.
func (m *movedLeadQueue) fixLocked() {
	m.t.Helper()
	m.put(movedLeadQueueLock+"/holder", strconv.Itoa(os.Getpid())+" 2026-12-08T09:08:00Z\n")
}

// lastLog is the last line of B1's run log.
func (m *movedLeadQueue) lastLog() string {
	lines := strings.Split(strings.TrimRight(m.read(movedLeadQueueLogB1), "\n"), "\n")
	return lines[len(lines)-1]
}

// If a base head's CI were read wrong, or a red woke the lead twice, went while CI could not be read, or
// stood once CI was green, the lead would build on a red main or wait on a green one: this goes red.
func TestMovedLeadQueueRedHead(t *testing.T) {
	b1, b2 := movedLeadQueueB1, movedLeadQueueB2
	t.Run("a head that turns red, then green", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.base("main", b1, "test:")
		m.poll()
		m.silent("a base head whose CI is pending prints no main-red: line")
		m.is("the heads pass read the default branch's head", m.logged("gh", "api --jq .sha repos/o/r/commits/main\n"), 1)
		m.base("main", b1, "test:failure", "build:")
		m.poll()
		m.says("once its CI concludes red, the next poll prints one main-red: line naming the red check alone", 0, movedLeadQueueRed(b1, "main", ""))
		m.is("it logs lead-woken for that line", m.events("lead-woken", b1[:7]), 1)
		m.base("main", b1, "test:failure", "build:failure")
		m.poll()
		m.silent("a red head whose other check fails later prints nothing")
		m.is("and wakes no one a second time", m.events("lead-woken", b1[:7]), 1)
		m.set("repo.fail", "")
		m.poll()
		m.silent("a run that cannot name the repo wakes no one")
		m.is("and keeps the red the last pass found", strings.Count(m.reds(), "main-red: "), 1)
		m.unset("repo.fail")
		m.base("main", b1, "test:success")
		m.poll()
		m.is("a red the read found goes once a rerun turns the same head green", m.reds(), "")
	})
	t.Run("a new head whose CI cannot be read", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.base("main", b1, "test:failure")
		m.poll()
		m.base("main", b2)
		m.set(b2+".checks", "nope")
		m.poll()
		m.silent("no one is woken while the base's new head's CI cannot be read")
		m.is("and the red the read found stays", m.reds(), movedLeadQueueRed(b1, "main", ""))
		m.base("main", b2, "test:success")
		m.poll()
		m.is("and goes once that head's CI is read green", m.reds(), "")
	})
	t.Run("a green head a rerun turns red", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.base("main", b2, "test:success")
		m.poll()
		m.silent("a green base head prints no main-red: line")
		m.base("main", b2, "test:failure")
		m.poll()
		m.says("a head read green that a rerun turns red prints main-red: on the next poll", 0, movedLeadQueueRed(b2, "main", ""))
	})
	t.Run("a rerun past the recheck window", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.base("main", b1, "test:success")
		m.poll()
		m.base("main", b1, "test:")
		m.poll()
		// The window's end is the row's last word, the time it was read green, set back.
		row := strings.Fields(m.read(".swarm/lead/bases"))
		row[len(row)-1] = "1"
		m.put(".swarm/lead/bases", strings.Join(row, " ")+"\n")
		m.base("main", b1, "test:failure")
		m.poll()
		m.says("a rerun under way on a green head is read past the recheck window: its red prints main-red:", 0, movedLeadQueueRed(b1, "main", ""))
	})
	t.Run("commit statuses alone", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		status := func(state string) {
			m.set(b1+".status", `{"total_count":1,"statuses":[{"context":"ci","state":"`+state+`","target_url":"u"}]}`)
		}
		m.base("main", b1)
		status("failure")
		m.poll()
		m.says("a base whose only CI is a failed commit status prints main-red:", 0, movedLeadQueueRed(b1, "main", "", "ci (failure)"))
		status("success")
		m.poll()
		m.is("once a rerun passes that status, with no check run, the line goes", m.reds(), "")
	})
	t.Run("a failed Dependabot update", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.set("rules", "[]")
		run := func(path string) {
			m.set(b1+".runs", `{"total_count":1,"workflow_runs":[{"id":99,"path":"`+path+`","event":"dynamic","head_sha":"`+b1+
				`","run_attempt":1,"status":"completed","conclusion":"failure"}]}`)
		}
		m.base("main", b1, "test:success", "Dependabot:failure")
		run("dynamic/dependabot/dependabot-updates")
		m.poll()
		m.silent("a base red only on a Dependabot update prints no main-red: line")
		m.check("and its head reads green", strings.HasPrefix(m.read(".swarm/lead/bases"), "o/r main "+b1+" green "))
		run(".github/workflows/dependabot.yml")
		m.poll()
		m.says("a repo's own job of that name prints main-red:", 0, movedLeadQueueRed(b1, "main", "", "Dependabot (failure)"))
	})
}

// movedLeadQueueClosed is a project whose main is at B1 with these checks and requires test, where story a's
// PR 1 waits, reviewed, green and old.
func movedLeadQueueClosed(t *testing.T, checks ...string) *movedLeadQueue {
	t.Helper()
	m := movedLeadQueueBase(t, "merge=agent", movedLeadQueueMins)
	m.item("a", "kind: code", "status: ready")
	m.reviewed("a", movedLeadQueueH, movedLeadQueueOld, "none")
	m.open("r", movedLeadQueuePR{n: 1, branch: "story/a", mergeable: "MERGEABLE", run: "SUCCESS"})
	m.requires("test")
	m.base("main", movedLeadQueueB1, checks...)
	return m
}

// If the lead were told to merge a PR that swarm.sh merge refuses, as its base is red or that base's fix-main
// story is open, each wake would be for nothing; if a PR merge would take got no line, it would wait on nobody:
// each goes red.
func TestMovedLeadQueueClosedBase(t *testing.T) {
	b1, b2 := movedLeadQueueB1, movedLeadQueueB2
	unmerged := func(m *movedLeadQueue) string {
		var lines []string
		for _, l := range strings.Split(m.read(".swarm/lead/seen"), "\n") {
			if strings.HasPrefix(l, "unmerged: ") {
				lines = append(lines, l)
			}
		}
		return strings.Join(lines, "\n")
	}
	t.Run("a red base, then its open fix-main story, then neither", func(t *testing.T) {
		m := movedLeadQueueClosed(t, "test:failure")
		m.poll()
		m.says("a red base gives its main-red: line and no unmerged: line", 0, movedLeadQueueRed(b1, "main", ""))
		m.set(b1+".checks", "nope")
		m.poll()
		m.silent("nor does a poll that cannot read the red base's CI again")
		m.loggedRed(b1, "main")
		m.item("fix-main-3333333", "kind: code", "status: ready")
		m.base("main", b2, "test:")
		m.poll()
		m.is("no unmerged: line while the fix-main story is open and the base's new head is pending", unmerged(m), "")
		m.base("main", b2, "test:success")
		m.poll()
		m.check("the base's green head clears the red", m.greened(b2, b1))
		m.check("and the poll wakes the lead with the unmerged: line", movedLeadQueueHas(m.out, movedLeadQueueUA))
	})
	t.Run("a line the lead has seen, as the base turns red", func(t *testing.T) {
		m := movedLeadQueueClosed(t, "test:success")
		m.poll()
		m.says("a green base gives the unmerged: line", 0, movedLeadQueueUA)
		m.open("r", movedLeadQueuePR{n: 1, branch: "story/a", mergeable: "UNKNOWN", run: "SUCCESS"})
		m.base("main", b1, "test:failure")
		m.poll()
		m.is("it goes once the base is red, though GitHub has not worked out if the PR merges", unmerged(m), "")
	})
	t.Run("a red merge does not refuse on", func(t *testing.T) {
		m := movedLeadQueueClosed(t, "test:success", "nightly:failure")
		m.poll()
		m.is("a base red only on a check it does not require keeps the unmerged: line", unmerged(m), movedLeadQueueUA)
		m.base("main", b1, "test:failure")
		m.poll()
		m.is("the line goes once a required check is red", unmerged(m), "")
		m.base("main", b1, "test:")
		m.poll()
		m.is("and is back while that check runs again", unmerged(m), movedLeadQueueUA)
	})
	t.Run("a PR into another branch", func(t *testing.T) {
		m := movedLeadQueueClosed(t, "test:failure")
		m.open("r", movedLeadQueuePR{n: 1, branch: "story/a", mergeable: "MERGEABLE", run: "SUCCESS", base: "rel"})
		m.poll()
		m.is("a red main holds back no PR into rel", unmerged(m), movedLeadQueueUA)
	})
	t.Run("the fix-main story's own PR", func(t *testing.T) {
		m := movedLeadQueueClosed(t, "test:failure")
		m.loggedRed(b1, "main")
		m.item("fix-main-3333333", "kind: code", "status: ready")
		m.reviewed("fix-main-3333333", movedLeadQueueH, movedLeadQueueOld, "none")
		m.open("r", movedLeadQueuePR{n: 1, branch: "story/a", mergeable: "MERGEABLE", run: "SUCCESS"},
			movedLeadQueuePR{n: 2, branch: "story/fix-main-3333333", mergeable: "MERGEABLE", run: "SUCCESS"})
		m.poll()
		m.is("the fix's PR alone gives its unmerged: line", unmerged(m),
			"unmerged: fix-main-3333333 "+movedLeadQueueURL(2)+", exit: swarm.sh merge --head "+movedLeadQueueH+" "+movedLeadQueueURL(2))
	})
}

// If a red main a merge logged gave an exit its fix-main story does not, or stood once CI passed, the lead
// would build a second fix, or none: this goes red.
func TestMovedLeadQueueLoggedRed(t *testing.T) {
	b1, b2, b3 := movedLeadQueueB1, movedLeadQueueB2, movedLeadQueueB3
	fix := func(m *movedLeadQueue, sha string, lines ...string) {
		m.item("fix-main-"+sha[:7], append([]string{"touches: [.]"}, lines...)...)
	}
	t.Run("one red", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.base("main", b1, "test:failure")
		fix(m, b1, "kind: code", "status: ready")
		m.loggedRed(b1, "main")
		m.poll()
		m.says("a red main merge logged prints one main-red: line naming its fix-main story", 0,
			movedLeadQueueRed(b1, "main", "build fix-main-3333333, which next names first"))
		m.set("proj-wt/fix-main-3333333/x", "")
		m.poll()
		wait := movedLeadQueueRed(b1, "main", "wait for fix-main-3333333, whose build has started, to merge")
		m.is("once the fix-main story's build has begun, its exit is to wait for that build's merge", m.reds(), wait)
		m.unset("proj-wt")
		fix(m, b1, "kind: code", "status: review")
		m.poll()
		m.is("a fix-main story in review keeps the exit to wait for its merge", m.reds(), wait)
		fix(m, b1, "kind: lead", "status: ready", "escalated_from: code", "held_for: runner down")
		m.poll()
		m.is("a held fix-main story's exit sends the lead to its held: line", m.reds(),
			movedLeadQueueRed(b1, "main", "fix-main-3333333 waits on the lead: handle its held: or escalated: line"))
		m.base("main", b2, "test:failure")
		m.poll()
		m.silent("a second red head on a base with a logged red wakes no one")
		m.is("and adds no line of its own", strings.Count(m.reds(), "main-red: "), 1)
		m.base("main", b3, "test:success")
		m.poll()
		m.check("once the base's head reads green, the read logs main-green for that red", m.greened(b3, b1))
		m.is("and the line is gone from the queue", m.reds(), "")
		m.check("the red's unstarted fix-main story is retired", !m.there(movedLeadQueueFix))
	})
	t.Run("a merged fix's head", func(t *testing.T) {
		// The fix's merge took fix-main-3333333 off the board and moved main to b2.
		const byHand = "fix main by hand, as no fix-main story covers it yet"
		m := movedLeadQueueBase(t)
		m.base("main", b1, "test:failure")
		m.loggedRed(b1, "main")
		m.poll()
		m.says("a red head with no newer commit and no story has the by-hand exit", 0, movedLeadQueueRed(b1, "main", byHand))
		m.base("main", b2, "test:")
		m.poll()
		m.silent("no one is woken while the newer head's checks run")
		m.is("and no main-red: line stands", m.reds(), "")
		m.base("main", b2, "test:failure")
		m.poll()
		m.says("once they fail, the newer head has its own line", 0, movedLeadQueueRed(b2, "main", ""))
		m.base("main", b3, "test:")
		m.poll()
		m.is("a third head's running checks hide the red again", m.reds(), "")
		m.base("main", b3, "test:success")
		m.poll()
		m.check("once they pass, the read logs main-green for the logged red", m.greened(b3, b1))
		m.is("and the red is gone", m.reds(), "")
	})
	t.Run("two reds", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		for _, r := range [][2]string{{b1, "main"}, {b2, "dev"}} {
			m.base(r[1], r[0], "test:failure")
			fix(m, r[0], "kind: code", "status: ready")
			m.loggedRed(r[0], r[1])
		}
		m.poll()
		m.check("with two buildable fix-main stories, the newest red's exit is the one next names first",
			movedLeadQueueHas(m.out, movedLeadQueueRed(b2, "dev", "build fix-main-4444444, which next names first")))
		m.check("and the older red's exit names the story next names before it",
			movedLeadQueueHas(m.out, movedLeadQueueRed(b1, "main", "build fix-main-3333333, which next names after fix-main-4444444")))
	})
	t.Run("a head red only on an optional check", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.base("main", b1, "test:failure")
		fix(m, b1, "kind: code", "status: ready")
		m.loggedRed(b1, "main")
		m.requires("test")
		m.poll()
		m.base("main", b2, "test:success", "opt:failure")
		m.unset("ps")
		m.poll()
		m.check("a head red only on a check the base does not require clears the logged red", m.greened(b2, b1))
		m.check("and the red's unstarted fix-main story is retired by that pass", !m.there(movedLeadQueueFix))
		m.runEnds(b2)
		m.check("the fix-main run for the optional check's red writes no story", !m.there("docs/stories/fix-main-4444444.md"))
		m.check("its log says the base does not require that check", movedLeadQueueHas(m.read(".swarm/lead/fix-main-4444444.log"),
			"not required: CI on main at 4444444 is red only on checks main does not require; no fix-main story written"))
		m.poll()
		m.is("then the head's own main-red: line for the optional check has the by-hand exit", m.reds(),
			movedLeadQueueRed(b2, "main", "fix main by hand, as no fix-main story covers it yet", "opt (failure)"))
		m.is("and no other run starts for that head", m.runs(b2), 1)
	})
}

// If a pass read another branch than the configured base, kept reading one that is the base no more, or said
// nothing while its reads fail, the lead would wait on the wrong branch's CI: this goes red.
func TestMovedLeadQueueWhichBase(t *testing.T) {
	b1, b2 := movedLeadQueueB1, movedLeadQueueB2
	const branches = "base_branches="
	t.Run("base_branches", func(t *testing.T) {
		m := movedLeadQueueBase(t, branches+"dev main")
		m.base("main", b1, "test:success")
		m.base("dev", b2, "test:failure")
		m.poll()
		m.says("with base_branches = dev main, it reads dev, red here", 0, movedLeadQueueRed(b2, "dev", ""))
		log := leadWaitTestLog(m.root, "gh.log")
		m.check("and reads neither the default branch nor main", !strings.Contains(log, "default_branch") && !strings.Contains(log, "commits/main"))
	})
	t.Run("the second of base_branches", func(t *testing.T) {
		// The default branch is trunk, so a read of main can only come from base_branches.
		m := movedLeadQueueBase(t, branches+"dev main")
		m.set("default", "trunk\n")
		m.base("main", b1, "test:failure")
		m.poll()
		m.says("with no dev on GitHub, it reads main, the next base_branches entry", 0, movedLeadQueueRed(b1, "main", ""))
	})
	t.Run("a base that changes", func(t *testing.T) {
		m := movedLeadQueueBase(t, branches+"dev")
		m.base("dev", b1, "test:success")
		m.poll()
		m.base("dev", b1, "test:failure")
		m.poll(envCfgPrefix + branches + "main")
		m.is("a base it cannot tell is not read on the branch it had: a red there now is no line", m.reds(), "")
		m.is("and that branch's head was read once, in the run that had it as the base", strings.Count(leadWaitTestLog(m.root, "gh.log"), "commits/dev\n"), 1)
	})
	t.Run("reads that fail", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.poll() // main has no head on GitHub: the head read fails
		m.silent("one failed base read under the default of 3 warns nothing")
		m.poll(leadEnvWarnAfter + "=1")
		m.check("a base head it cannot read warns at SWARM_LEAD_PRS_WARN_AFTER failed passes",
			strings.Contains(m.out, "warning: wait --lead could not read CI on main of o/r on 1 heads passes in a row"))
		m.unset("default")
		m.poll(leadEnvWarnAfter + "=1")
		m.check("a base it cannot tell warns the same way",
			strings.Contains(m.out, "warning: wait --lead could not tell the base of o/r on 1 heads passes in a row"))
	})
	t.Run("between heads passes", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.base("main", b1, "test:")
		m.polls(3, leadEnvHeadsEvery+"=3600")
		m.is("the polls between heads passes read no base head", strings.Count(leadWaitTestLog(m.root, "gh.log"), "commits/main\n"), 1)
	})
}

// If a red head no main-red covers got no fix-main run, two at once, or one whose story names the wrong
// red, main would stay red or be fixed twice: this goes red.
func TestMovedLeadQueueFixRunWrites(t *testing.T) {
	b1 := movedLeadQueueB1
	wrote := func(m *movedLeadQueue) string {
		var outcomes []string
		for _, l := range strings.Split(m.read(".swarm/events.tsv"), "\n") {
			if f := strings.Split(l, "\t"); len(f) > 4 && f[1] == "main-red" && f[2] == b1 {
				outcomes = append(outcomes, f[4]) // outcome-scan: ok a test's own log
			}
		}
		return strings.Join(outcomes, "\n")
	}
	const test = "o/r main test (failure)"
	t.Run("a red head", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.unset("ps")
		m.base("main", b1, "test:failure")
		built := movedLeadQueueRed(b1, "main", "build fix-main-3333333, which next names first")
		m.poll()
		// A run that writes the story before the poll reads the board gives the build exit at once.
		m.check("a red head no main-red covers prints main-red:, waiting on its story or naming it",
			m.code == 0 && (m.out == movedLeadQueueRed(b1, "main", "")+"\n" || m.out == built+"\n"))
		m.is("the poll started one _fix-main run", m.runs(b1), 1)
		m.runEnds(b1)
		story := m.read(movedLeadQueueFix)
		m.is("the run logged one main-red for that head", wrote(m), test)
		m.check("the story names the failed check", movedLeadQueueHas(story, "red: test (failure)"))
		m.check("and its Actions run", strings.Contains(story, "The failed runs: https://github.com/o/r/actions/runs/99."))
		m.check("and says no swarm.sh merge wrote a fix for the red", strings.Contains(story, "no `swarm.sh merge` wrote a fix-main story for"))
		m.check("it is the project's own repo's story, with no repo: line", !strings.Contains(story, "\nrepo:"))
		m.is("the run names its repo itself: a repo view beside the pass's", m.logged("gh", "repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner\n"), 2)
		m.is("and reads o/r's head with it, as the pass did", m.logged("gh", "api --jq .sha repos/o/r/commits/main\n"), 2)
		m.poll()
		m.is("the next poll's one main-red: line names the story as the exit", m.reds(), built)
		m.is("and starts no second run", m.runs(b1), 1)
		m.is("and logs no second main-red", wrote(m), test)
	})
	t.Run("another check still runs", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.unset("ps")
		m.base("main", b1, "test:failure", "build:")
		m.poll()
		m.runEnds(b1)
		m.check("its story's red: line names only the failed check", movedLeadQueueHas(m.read(movedLeadQueueFix), "red: test (failure)"))
		m.is("and so does its main-red", wrote(m), test)
	})
	t.Run("another required check has no run", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.unset("ps")
		m.base("main", b1, "test:failure")
		m.requires("test", "build")
		m.poll()
		m.runEnds(b1)
		m.check("a required check red and another with no run: the run writes the story", m.there(movedLeadQueueFix))
		m.is("and logs one main-red", wrote(m), test)
	})
	t.Run("a merge under way", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.base("main", b1, "test:failure")
		m.poll()
		m.says("with a swarm.sh merge into o/r running, the line waits on the story", 0, movedLeadQueueRed(b1, "main", ""))
		m.is("and no run starts", m.runs(b1), 0)
		m.set("ps", strings.Replace(movedLeadQueueMerge, "/o/r/", "/o/rx/", 1))
		m.poll()
		m.is("a merge into another repo, o/rx, holds no run back", m.runs(b1), 1)
		m.runEnds(b1)
		m.check("and that run writes the story", m.there(movedLeadQueueFix))
	})
}

// If a run whose red is not one to fix wrote a story, or one that wrote none were not told apart (the base
// moved on, a required check still running or that never ran, a run that died), main would get a fix it
// needs not, or the lead wait for ever on a run that fails: this goes red.
func TestMovedLeadQueueFixRunWritesNothing(t *testing.T) {
	b1, b2 := movedLeadQueueB1, movedLeadQueueB2
	byLog := "read .swarm/lead/fix-main-3333333.log, as no run wrote fix-main-3333333, then fix main by hand"
	red := func(t *testing.T, checks ...string) *movedLeadQueue {
		m := movedLeadQueueBase(t)
		m.unset("ps")
		m.base("main", b1, checks...)
		return m
	}
	t.Run("a required check still runs", func(t *testing.T) {
		m := red(t, "test:", "opt:failure")
		m.requires("test")
		m.poll()
		m.runEnds(b1)
		m.check("the run for the optional check's red writes no story and logs no main-red",
			!m.there(movedLeadQueueFix) && m.events("main-red", b1) == 0)
		m.is("its log ends stale:, as the required check has not finished", m.lastLog(),
			"stale: CI on main at 3333333 has a check main requires still running; no fix-main story written")
		m.poll()
		m.is("it counts as no run: the next heads pass's run is run 1 again", strings.Count(m.read(movedLeadQueueLogB1), "run 1 of 2,"), 2)
		m.runEnds(b1)
	})
	t.Run("a required check that never runs", func(t *testing.T) {
		m := red(t, "opt:failure")
		m.requires("test")
		m.poll()
		m.runEnds(b1)
		m.check("the run writes no story", !m.there(movedLeadQueueFix))
		m.is("its log ends absent:, naming the required check", m.lastLog(),
			"absent: CI on main at 3333333 has no run yet of test, which main requires, and no check it requires has failed; no fix-main story written")
		m.poll()
		m.is("the next heads pass starts the second run", m.runs(b1), 2)
		m.runEnds(b1)
		m.poll()
		m.is("after two absent: runs the line is the lead's check, not a wait", m.reds(), movedLeadQueueRed(b1, "main", byLog, "opt (failure)"))
		m.is("and no third run starts", m.runs(b1), 2)
	})
	t.Run("a run killed", func(t *testing.T) {
		m := red(t, "test:failure")
		m.fixLocked()
		kill := func() {
			t.Helper()
			if pid := m.runPid(b1); pid > 1 {
				_ = syscall.Kill(-pid, syscall.SIGKILL)
			}
			m.runEnds(b1)
		}
		failed := func(n string) bool {
			return movedLeadQueueHas(m.read(movedLeadQueueLogB1), "wait --lead: run "+n+" of 2 ended with no main-red logged: it failed")
		}
		m.relog("gh")
		m.poll(movedLeadQueueLockWait)
		m.is("a run starts", m.runs(b1), 1)
		m.poll(movedLeadQueueLockWait)
		m.is("a poll while it runs starts no second run", m.runs(b1), 1)
		// Each poll names the repo once, and so does the run, before it waits for the lock.
		for end := time.Now().Add(30 * time.Second); m.logged("gh", "repo view ") < 3; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("FAIL the run reads its repo")
			}
		}
		kill()
		m.check("killed before it writes, it leaves no story", !m.there(movedLeadQueueFix))
		m.poll(movedLeadQueueLockWait)
		m.is("the next poll starts the run again", m.runs(b1), 2)
		m.silent("and the line, unchanged, wakes no one")
		m.check("the log says the killed run failed", failed("1"))
		kill()
		m.poll()
		m.says("after two failed runs the line names the lead's check", 0, movedLeadQueueRed(b1, "main", byLog))
		m.is("and no third run starts", m.runs(b1), 2)
		m.check("the log says the second run failed too", failed("2"))
	})
	t.Run("a merge logs the red meanwhile", func(t *testing.T) {
		m := red(t, "test:failure")
		m.fixLocked()
		m.poll(movedLeadQueueLockWait)
		m.loggedRed(b1, "main")
		m.unset("proj/" + movedLeadQueueLock)
		m.runEnds(b1)
		m.check("a run whose red a merge logged while it waited writes no story", !m.there(movedLeadQueueFix))
		m.is("and no second main-red", m.events("main-red", b1), 1)
	})
	t.Run("the base moved since the pass", func(t *testing.T) {
		m := red(t, "test:failure")
		m.set("base.main.run", b2+"\n")
		// Seen already, so the run's polls go on. The second poll's read of the queue waits for the run's end.
		m.put(".swarm/lead/seen", "held: h (paused)\n"+movedLeadQueueRed(b1, "main", "")+"\n")
		m.pollsWith(4, func(d *leadwait.Deps) {
			queue, polls := d.Queue, 0
			d.Queue = func(at int64) (string, int) {
				if polls++; polls == 2 {
					m.runEnds(b1)
				}
				return queue(at)
			}
		}, leadEnvHeadsEvery+"=3600")
		m.check("a run that finds the base moved since the pass writes no story", !m.there(movedLeadQueueFix))
		m.is("its log says why", m.lastLog(), "stale: main is at 4444444 now, not 3333333; no fix-main story written")
		m.is("the polls before the next heads pass start no second run", m.runs(b1), 1)
		m.is("nor name the lead's check", m.reds(), movedLeadQueueRed(b1, "main", ""))
	})
}

// If the run's memory were lost between its passes or shared with the next run, each repo's name would be
// read every poll or never again: this goes red. TestLeadWaitHeadsMemoryHeldForTheRun has the one repo.
func TestMovedLeadQueueRepoViews(t *testing.T) {
	m := movedLeadQueueBase(t)
	m.env = append(m.env, envCfgPrefix+"repos_dir="+m.root)
	m.repoAt("rx", "https://github.com/o/rx.git")
	m.item("later", "kind: code", "status: later", "repo: rx")
	m.base("main", movedLeadQueueB1, "test:success")
	views := func() [2]int {
		view := func(repo string) int {
			return m.logged("gh", "repo view https://github.com/o/"+repo+".git --json nameWithOwner -q .nameWithOwner\n")
		}
		return [2]int{view("r"), view("rx")}
	}
	m.poll()
	m.is("a run names each repo once", views(), [2]int{1, 1})
	m.relog("gh")
	m.polls(3, leadEnvHeadsEvery+"=1")
	m.check("a second run's polls are heads passes", m.logged("gh", movedLeadQueueLists) >= 2)
	m.is("that run makes its own repo view of each, one for all its polls", views(), [2]int{1, 1})
}
