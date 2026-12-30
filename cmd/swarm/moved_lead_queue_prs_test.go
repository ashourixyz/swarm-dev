package main

// The unmerged:, conflict: and stuck: lines, read from every open story PR on the heads pass.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// movedLeadQueueOld is the age of an old PR or review, past queue_minutes, which these projects set to 600
// so that no young PR ages past it during a run.
const (
	movedLeadQueueOld    = 1200 * time.Minute
	movedLeadQueueYoung  = 5 * time.Minute
	movedLeadQueueMins   = "queue_minutes=600"
	movedLeadQueueOlderH = "2222222222222222222222222222222222222222"
	movedLeadQueueH      = leadWaitTestHead
	movedLeadQueueLists  = "pr list -R o/r "
)

// movedLeadQueuePR is one PR of gh's list.
type movedLeadQueuePR struct {
	n              int
	branch, head   string
	mergeable, run string // run is its check run's conclusion, "" for a commit status alone
	open           time.Duration
	fork           bool
	base           string // main when empty
}

func movedLeadQueueURL(n int) string { return "https://github.com/o/r/pull/" + strconv.Itoa(n) }

// open makes gh list prs as repo's open ones. Each is a draft, as a story PR opens as one until its review
// passes.
func (m *movedLeadQueue) open(repo string, prs ...movedLeadQueuePR) {
	m.t.Helper()
	var list []string
	for _, p := range prs {
		if p.head == "" {
			p.head = movedLeadQueueH
		}
		if p.open == 0 {
			p.open = movedLeadQueueOld
		}
		if p.base == "" {
			p.base = "main"
		}
		checks := `{"__typename":"StatusContext","context":"ci","state":"SUCCESS"}`
		if p.run != "" {
			checks = `{"__typename":"CheckRun","name":"test","status":"COMPLETED","conclusion":"` + p.run + `"},` + checks
		}
		list = append(list, fmt.Sprintf(`{"url":"https://github.com/o/%s/pull/%d","isDraft":true,"headRefName":%q,"headRefOid":%q,"mergeable":%q,"createdAt":%q,"isCrossRepository":%t,"baseRefName":%q,"statusCheckRollup":[%s]}`,
			repo, p.n, p.branch, p.head, p.mergeable, movedLeadQueueAgo(p.open), p.fork, p.base, checks))
	}
	m.set("prs."+repo+".json", "["+strings.Join(list, ",")+"]")
}

// reviewed writes slug's findings file on head, that long ago, listing finding.
func (m *movedLeadQueue) reviewed(slug, head string, ago time.Duration, finding string) {
	m.t.Helper()
	rel := ".swarm/reviews/" + slug + ".md"
	m.put(rel, "head: "+head+"\n\n## Findings\n\n"+finding+"\n\n## Out of scope\n\nnone\n")
	at := clock.Real().Add(-ago)
	if err := os.Chtimes(m.path(rel), at, at); err != nil {
		m.t.Fatal(err)
	}
}

// firstSeen has an earlier heads pass have read each slug's PR on head, and its conflict, that long ago.
func (m *movedLeadQueue) firstSeen(head string, ago time.Duration, conflict bool, slugs ...string) {
	m.t.Helper()
	at := strconv.FormatInt(clock.Real().Add(-ago).Unix(), 10)
	text := ""
	for _, s := range slugs {
		text += s + " " + head + " " + at + " " + map[bool]string{true: at, false: "-"}[conflict] + "\n"
	}
	m.put(".swarm/lead/pr-heads", text)
}

// movedLeadQueuePRs are the PRs of movedLeadQueueBoard's stories, conflict c's mergeable state.
func (m *movedLeadQueue) openAll(conflict string) {
	m.t.Helper()
	const ok, pass = "MERGEABLE", "SUCCESS"
	m.open("r",
		movedLeadQueuePR{n: 14, branch: "story/n", mergeable: "CONFLICTING", run: pass, fork: true},
		movedLeadQueuePR{n: 11, branch: "story/l", mergeable: "CONFLICTING", run: pass},
		movedLeadQueuePR{n: 12, branch: "story/d", mergeable: "CONFLICTING", run: pass},
		movedLeadQueuePR{n: 13, branch: "story/t", mergeable: ok, run: pass},
		movedLeadQueuePR{n: 7, branch: "story/f", mergeable: ok, run: "FAILURE"},
		movedLeadQueuePR{n: 8, branch: "story/s", mergeable: ok},
		movedLeadQueuePR{n: 1, branch: "story/a", mergeable: ok, run: pass},
		movedLeadQueuePR{n: 2, branch: "story/c", mergeable: conflict, run: pass},
		movedLeadQueuePR{n: 3, branch: "story/o", mergeable: ok, run: pass},
		movedLeadQueuePR{n: 4, branch: "story/n", mergeable: ok, run: pass},
		movedLeadQueuePR{n: 5, branch: "story/y", mergeable: ok, run: pass, open: movedLeadQueueYoung},
		movedLeadQueuePR{n: 6, branch: "story/r", mergeable: ok, run: pass},
		movedLeadQueuePR{n: 9, branch: "story/gone", mergeable: "CONFLICTING", run: pass},
		movedLeadQueuePR{n: 10, branch: "fix/x", mergeable: "CONFLICTING"})
}

// movedLeadQueueBoard makes stories a c o n y r f s t, each in state (building, review, kept or nobuild), with their PRs
// and reviews, beside l, a lead story, and d, a done one. An earlier heads pass read each conflict.
func movedLeadQueueBoard(t *testing.T, merge, state string) *movedLeadQueue {
	t.Helper()
	m := movedLeadQueueNew(t, "merge="+merge, movedLeadQueueMins)
	var agents []string
	for i, s := range []string{"a", "c", "o", "n", "y", "r", "f", "s", "t"} {
		pr := "prs: " + movedLeadQueueURL([]int{1, 2, 3, 4, 5, 6, 7, 8, 13}[i])
		switch state {
		case "building":
			m.item(s, "kind: code", "status: ready")
			m.event("story", s, 0)
			agents = append(agents, s+":working")
		case "nobuild":
			m.item(s, "kind: code", "status: ready")
		case "review":
			m.item(s, "kind: code", "status: review", pr)
		case "kept":
			m.item(s, "kind: code", "status: review", pr, "kept: 2026-10-25 close stalled (not reviewed)")
		}
	}
	m.listed(agents...)
	m.item("l", "kind: lead", "status: ready")
	m.item("d", "kind: code", "status: done")
	for _, s := range []string{"a", "y", "f", "s"} {
		m.reviewed(s, movedLeadQueueH, movedLeadQueueOld, "none")
	}
	m.reviewed("o", movedLeadQueueOlderH, movedLeadQueueOld, "none")
	m.reviewed("r", movedLeadQueueH, movedLeadQueueYoung, "none")
	m.reviewed("t", movedLeadQueueH, movedLeadQueueOld, "- codex, a.sh:1: a bug")
	m.firstSeen(movedLeadQueueH, 30*time.Minute, true, "c", "l", "d", "gone")
	m.openAll("CONFLICTING")
	return m
}

// The lines of the board's PRs.
var (
	movedLeadQueueUA = "unmerged: a " + movedLeadQueueURL(1) + ", exit: swarm.sh merge --head " + movedLeadQueueH + " " + movedLeadQueueURL(1)
	movedLeadQueueUT = "unmerged: t " + movedLeadQueueURL(13) + ", exit: triage .swarm/reviews/t.md, then swarm.sh merge --head " +
		movedLeadQueueH + " " + movedLeadQueueURL(13) + " once every finding is declined"
	movedLeadQueueCC = "conflict: c " + movedLeadQueueURL(2) + ", exit: tell its builder to merge the base in"
)

// prLines are the unmerged:, conflict: and stuck: lines of text, sorted as they came.
func movedLeadQueuePRLines(text string) string {
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "unmerged: ") || strings.HasPrefix(l, "conflict: ") || strings.HasPrefix(l, "stuck: ") {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

// again forgets that the lead saw lines, so each is due once more.
func (m *movedLeadQueue) again(lines ...string) {
	m.t.Helper()
	seen := m.read(".swarm/lead/seen")
	for _, l := range lines {
		seen = strings.ReplaceAll(seen, l+"\n", "")
	}
	m.put(".swarm/lead/seen", seen)
}

// repoAt makes an empty git repo named name beside the project, its origin url.
func (m *movedLeadQueue) repoAt(name, url string) {
	m.t.Helper()
	m.set(name+"/.git/config", "[core]\n\trepositoryformatversion = 0\n[remote \"origin\"]\n\turl = "+url+"\n")
	m.set(name+"/.git/HEAD", "ref: refs/heads/main\n")
	for _, d := range []string{"objects", "refs"} {
		if err := os.MkdirAll(filepath.Join(m.root, name, ".git", d), 0o755); err != nil {
			m.t.Fatal(err)
		}
	}
}

func (m *movedLeadQueue) seen(line string) bool {
	return movedLeadQueueHas(m.read(".swarm/lead/seen"), line)
}

// If a PR that waits on nobody gave no line, or one that waits on its review, its checks, its age, its own
// merge: or kept: line, or no story of this board gave one, the lead would leave a PR unmerged or merge one
// too soon: this goes red. Of the board's 14 PRs only a, t and c may give a line.
func TestMovedLeadQueuePRLines(t *testing.T) {
	for _, merge := range []string{"agent", "human"} {
		for _, state := range []string{"building", "review", "kept", "nobuild"} {
			t.Run(merge+" "+state, func(t *testing.T) {
				m := movedLeadQueueBoard(t, merge, state)
				m.poll()
				got, want := movedLeadQueuePRLines(m.out), []string{movedLeadQueueUA, movedLeadQueueCC, movedLeadQueueUT}
				if state == "kept" || state == "review" && merge == "human" {
					want = []string{movedLeadQueueCC} // each PR has its kept: or merge: line in its place
				}
				m.is("how many PRs give a line", len(strings.Split(got, "\n")), len(want))
				for _, l := range want {
					m.check("the PR gives its line "+l, movedLeadQueueHas(got, l))
				}
				m.is("one gh repo view a heads pass", m.logged("gh", "repo view "), 1)
				m.is("one gh pr list a heads pass", m.logged("gh", movedLeadQueueLists+"--state open --limit"), 1)
			})
		}
	}
	t.Run("a story in another repo", func(t *testing.T) {
		m := movedLeadQueueBoard(t, "agent", "building")
		m.env = append(m.env, envCfgPrefix+"repos_dir="+m.root)
		m.repoAt("other", "git@github.com:o/other.git")
		m.item("x", "kind: code", "status: ready", "repo: other")
		m.open("other", movedLeadQueuePR{n: 1, branch: "story/x", mergeable: "CONFLICTING", run: "SUCCESS"},
			movedLeadQueuePR{n: 2, branch: "story/a", mergeable: "CONFLICTING", run: "SUCCESS"})
		m.firstSeen(movedLeadQueueH, 30*time.Minute, true, "c", "x")
		m.poll()
		m.check("conflict: names a PR in its story's own repo, not the project's",
			movedLeadQueueHas(m.out, "conflict: x https://github.com/o/other/pull/1, exit: tell its builder to merge the base in"))
		m.check("a story/<slug> PR in another repo than its story's gives no line", !strings.Contains(m.out, "https://github.com/o/other/pull/2"))
		m.check("the project's repo still gives its lines", movedLeadQueueHas(m.out, movedLeadQueueUA))
		m.is("one gh pr list a repo a heads pass", []int{m.logged("gh", movedLeadQueueLists), m.logged("gh", "pr list -R o/other ")}, []int{1, 1})
	})
}

// If a line woke the lead twice for one stop, went on a read that failed or an UNKNOWN mergeable, or did not
// come back with a new conflict, the lead would act on old news or miss new: this goes red. The polls
// follow one another over one board.
func TestMovedLeadQueuePRLinesOverPolls(t *testing.T) {
	m := movedLeadQueueBoard(t, "agent", "review")
	m.poll()
	m.poll()
	m.silent("a second read of the same queue prints neither line again")
	m.relog("gh")
	m.polls(3, leadEnvHeadsEvery+"=3600")
	m.is("polls between heads passes make no gh pr list", m.logged("gh", movedLeadQueueLists), 1)

	m.again(movedLeadQueueUA)
	m.set("ps", "77 bash /x/bin/swarm.sh merge "+movedLeadQueueURL(1)+"\n")
	m.poll()
	m.silent("no unmerged: for a PR a swarm.sh merge is merging")
	m.unset("ps")
	m.set("ps.fail", "")
	m.poll()
	m.silent("a poll that cannot read the process list adds no unmerged:")
	m.check("and keeps the unmerged: line a PR had", m.seen(movedLeadQueueUT))
	m.unset("ps.fail")
	m.poll()
	m.says("once ps reads again, only the unmerged: it withheld wakes the lead", 0, movedLeadQueueUA)

	m.set("pr-list.fail", "")
	m.poll()
	m.silent("a repo gh cannot list wakes no one")
	m.check("its lines stand in the queue through the failure", m.seen(movedLeadQueueUA))
	m.poll(leadEnvWarnAfter + "=1")
	m.check("a read that has failed SWARM_LEAD_PRS_WARN_AFTER passes in a row warns",
		strings.HasPrefix(m.out, "warning: wait --lead could not read the open PRs of the project's repo on 1 heads passes in a row"))
	m.unset("pr-list.fail")
	m.poll()
	m.silent("once gh answers again, neither line wakes the lead again")
	m.set("pr-list.hang", "")
	start := time.Now()
	m.poll(leadEnvPRsWait + "=1")
	m.silent("a gh pr list past SWARM_LEAD_PRS_WAIT wakes no one")
	m.check("it is cut off there, not waited for", time.Since(start) < 40*time.Second)
	m.check("and the lines stand", m.seen(movedLeadQueueCC))
	m.unset("pr-list.hang")

	m.openAll("UNKNOWN")
	m.poll()
	m.silent("a conflict: line whose mergeable state reads UNKNOWN wakes no one")
	m.check("and stands in the queue", m.seen(movedLeadQueueCC))
	m.openAll("MERGEABLE")
	m.poll()
	m.silent("a conflict that clears wakes no one")
	m.openAll("CONFLICTING")
	m.poll()
	m.silent("a conflict that comes back wakes no one on the heads pass that first reads it")
	movedLeadQueueNextSecond()
	m.poll()
	m.says("a conflict that comes back wakes the lead again on the next heads pass", 0, movedLeadQueueCC)

	m.unset("proj/.swarm/lead/seen")
	m.poll()
	m.check("a run's first read, with no seen file, prints an unmerged: line", movedLeadQueueHas(m.out, movedLeadQueueUA))
	m.check("and a conflict: line", movedLeadQueueHas(m.out, movedLeadQueueCC))
}

// movedLeadQueueNextSecond waits for the clock's next whole second, by which pr-heads tells one heads pass
// from the next.
func movedLeadQueueNextSecond() {
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second + 10*time.Millisecond)))
}

// If a PR GitHub reads CONFLICTING for its first minutes gave its line at once, or never, a builder would be
// told of a conflict that is not there, or none of one that is: this goes red.
func TestMovedLeadQueueNewConflictWaitsAPass(t *testing.T) {
	m := movedLeadQueueBoard(t, "agent", "review")
	m.unset("proj/.swarm/lead/pr-heads")
	m.poll()
	m.check("a PR first read CONFLICTING gives no conflict: line", !strings.Contains(m.out, "conflict: c "))
	m.check("and the other lines of that pass still come", movedLeadQueueHas(m.out, movedLeadQueueUA))
	m.unset("proj/.swarm/lead/pr-heads", "gh.log")
	m.again(movedLeadQueueCC)
	m.polls(20, leadEnvHeadsEvery+"=1")
	m.says("within one run, the next heads pass to read it CONFLICTING prints the conflict: line", 0, movedLeadQueueCC)
	m.check("and the line waited for that pass", m.logged("gh", movedLeadQueueLists) >= 2)
}

// If a builder idle on what it was told, on an unchanged head, gave no stuck: line, or one that works, or
// whose head, review or build moved on did, the lead would leave a stopped builder or resume a busy one:
// this goes red. Story b1 is building PR 9, its builder idle; each case is one poll by a run with no
// seen file.
func TestMovedLeadQueueStuckBuilder(t *testing.T) {
	const url, pending = "https://github.com/o/r/pull/9", ".swarm/lead/pr-heads"
	line := "stuck: b1 " + url + " (findings pending 60 min), exit: swarm.sh tell b1 resume <file>"
	mins := func(n int) time.Duration { return time.Duration(n) * time.Minute }
	// The PR's head seen 90 minutes ago, and findings told tell minutes ago, none for 0.
	scene := func(t *testing.T, tell int) *movedLeadQueue {
		m := movedLeadQueueNew(t)
		m.item("b1", "kind: code", "status: ready")
		m.listed("b1:idle")
		m.recorded("code", "b1", movedLeadQueueSession)
		m.set("claude.json", `[{"sessionId":"`+movedLeadQueueSession+`","status":"idle"}]`)
		m.open("r", movedLeadQueuePR{n: 9, branch: "story/b1", mergeable: "MERGEABLE"})
		m.firstSeen(movedLeadQueueH, mins(90), false, "b1")
		if tell > 0 {
			m.event("tell:findings", "b1", mins(tell))
		}
		m.unset("proj/.swarm/lead/seen")
		return m
	}
	task := func(ago time.Duration) string {
		return `{"type":"user","timestamp":"` + movedLeadQueueAgo(ago) + `","message":{"content":[{"type":"tool_result","content":"started"}]},"toolUseResult":{"backgroundTaskId":"bx-1"}}` + "\n"
	}
	for _, c := range []struct {
		rule string
		tell int
		set  func(m *movedLeadQueue)
		want string
	}{
		{"an idle builder whose findings tell is past SWARM_STUCK_MINUTES on an unchanged head is stuck:", 61, nil, line},
		{"findings told 5 minutes ago on a head seen 90 minutes ago: no stuck: line", 5, nil, ""},
		{"no findings tell and no conflict: no stuck: line", 0, nil, ""},
		{"findings told to a build that has since been started again: no stuck: line", 61,
			func(m *movedLeadQueue) { m.event("story", "b1", mins(30)) }, ""},
		{"findings told on a head whose review has since passed: no stuck: line", 61,
			func(m *movedLeadQueue) { m.reviewed("b1", movedLeadQueueH, 0, "none") }, ""},
		{"a busy builder: no stuck: line", 61, func(m *movedLeadQueue) {
			m.set("claude.json", `[{"sessionId":"`+movedLeadQueueSession+`","status":"busy"}]`)
		}, ""},
		{"a builder whose transcript has a live background task: no stuck: line", 61,
			func(m *movedLeadQueue) { m.sessionLog(movedLeadQueueSession, task(0)) }, ""},
		// Past 3 times stall_minutes a task with no end hides nothing.
		{"a background task launched hours ago with no end: the stuck: line is back", 61,
			func(m *movedLeadQueue) { m.sessionLog(movedLeadQueueSession, task(mins(3*105+5))) }, line},
	} {
		t.Run(c.rule, func(t *testing.T) {
			m := scene(t, c.tell)
			if c.set != nil {
				c.set(m)
			}
			m.poll()
			m.is(c.rule, movedLeadQueuePRLines(m.out), c.want)
		})
	}
	t.Run("the threshold", func(t *testing.T) {
		m := scene(t, 61)
		m.poll(leadStuckMinutesEnv + "=30")
		m.is("the line names N, the threshold, never the minutes elapsed", movedLeadQueuePRLines(m.out), strings.Replace(line, "60 min", "30 min", 1))
	})
	t.Run("over polls", func(t *testing.T) {
		m := scene(t, 61)
		m.poll()
		m.unset("proj/.swarm/lead/seen")
		m.poll()
		m.is("two polls in a row print the same stuck: line text", movedLeadQueuePRLines(m.out), line)
		m.check("and the head's first sighting is kept, not reset", strings.HasPrefix(m.read(pending), "b1 "+movedLeadQueueH+" "))
		// GitHub reads mergeable UNKNOWN for a while.
		pr := movedLeadQueuePR{n: 9, branch: "story/b1", mergeable: "UNKNOWN"}
		m.open("r", pr)
		m.poll()
		m.check("an UNKNOWN mergeable on the same head keeps the stuck: line", m.seen(line))
		pr.head = movedLeadQueueOlderH
		m.open("r", pr)
		m.poll()
		m.check("an UNKNOWN mergeable on a new head drops it", !m.inSeen("stuck: "))
	})
	t.Run("a new head", func(t *testing.T) {
		m := scene(t, 61)
		m.open("r", movedLeadQueuePR{n: 9, branch: "story/b1", mergeable: "MERGEABLE", head: movedLeadQueueOlderH})
		m.poll()
		m.is("a head that changed since the tell: no stuck: line", movedLeadQueuePRLines(m.out), "")
		m.check("and the new head is kept as first seen now", strings.HasPrefix(m.read(pending), "b1 "+movedLeadQueueOlderH+" "))
	})
	t.Run("a test run", func(t *testing.T) {
		// The pane's shell is this process, whose child runs as make test.
		m := scene(t, 61)
		movedLeadQueueChild(t, "make", "-s", "test")
		m.set("pi", fmt.Sprintf(`{"result":{"process_info":{"pane_id":"w:p1","shell_pid":%d}}}`, os.Getpid()))
		m.poll()
		m.is("a builder whose pane runs a test suite: no stuck: line", movedLeadQueuePRLines(m.out), "")
	})
	t.Run("a conflict", func(t *testing.T) {
		stuck := "stuck: b1 " + url + " (conflict pending 60 min), exit: swarm.sh tell b1 resume <file>"
		for _, c := range []struct {
			rule string
			ago  int
			want string
		}{
			{"a conflict pending past SWARM_STUCK_MINUTES with its builder idle is stuck:, and has no conflict: line", 90, stuck},
			{"a conflict not yet past SWARM_STUCK_MINUTES still prints its conflict: line, and no stuck: line", 5,
				"conflict: b1 " + url + ", exit: tell its builder to merge the base in"},
		} {
			m := scene(t, 0)
			m.open("r", movedLeadQueuePR{n: 9, branch: "story/b1", mergeable: "CONFLICTING"})
			m.firstSeen(movedLeadQueueH, mins(c.ago), true, "b1")
			m.poll()
			m.is(c.rule, movedLeadQueuePRLines(m.out), c.want)
		}
	})
}

// If a heads pass that read the PRs gone kept their lines, a merged PR would stay in the lead's queue: this
// goes red. A pass whose read fails keeps them (TestLeadWaitOpenPRsFaultKeepsRows).
func TestMovedLeadQueueGonePRsDropTheirLines(t *testing.T) {
	m := movedLeadQueueBoard(t, "agent", "review")
	m.poll()
	m.check("a good pass prints the conflict: and unmerged: lines", m.seen(movedLeadQueueCC) && m.seen(movedLeadQueueUA))
	m.open("r")
	m.poll()
	m.is("the next pass that reads drops them", movedLeadQueuePRLines(m.read(".swarm/lead/seen")), "")
}

// movedLeadQueueChild starts a child of this process that ps shows as argv, killed at the test's end: a bash
// that argv has read its commands from a stdin that never ends (-s).
func movedLeadQueueChild(t *testing.T, argv ...string) {
	t.Helper()
	cmd := exec.Command("/bin/bash")
	cmd.Args = argv
	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
}
