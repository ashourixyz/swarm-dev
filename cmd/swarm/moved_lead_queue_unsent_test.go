package main

// The resend pass: an idle agent whose input box still holds the brief a start or tell typed there gets one
// Enter and one resend line per delivery, and a paste still there after it an .unsent marker, whose line
// wakes the lead.

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadwait"
)

// The screens of an agent's pane: the brief in its box; the brief submitted above an empty box; and a
// finished brief, its reply, and an unrelated paste in the box.
const (
	movedLeadQueueUnsent    = "╭───────────────╮\n│ Claude Code   │\n╰───────────────╯\n\n────────────────\n❯ [Pasted text #1 +40 lines]\n────────────────\n  ⏵⏵ auto mode on\n"
	movedLeadQueueSubmitted = "> [Pasted text #1 +40 lines]\n\n────────────────\n❯ \n────────────────\n"
	movedLeadQueueFinished  = "> [Pasted text #1 +40 lines]\n\n⏺ Done: opened the PR.\n\n────────────────\n❯ [Pasted text #2 +3 lines]\n────────────────\n"
)

// The outcomes of a command that could not say its brief went.
const (
	movedLeadQueueNotSent = "b1: herdr did not send it the brief (agent_not_found); see herdr agent read b1"
	movedLeadQueueNotUp   = "b1: the brief was not taken up: herdr sent it the brief twice, and herdr reads it idle with no turn finished since; see herdr agent read b1"
	movedLeadQueueUnread  = "b1: herdr's reply to the brief could not be read once, then could not send it again (timeout); see herdr agent read b1"
)

const movedLeadQueueMarker = ".swarm/briefs/b1.unsent"

// turns puts name's session on record, its log holding a prompt typed in at each time ago.
func (m *movedLeadQueue) turns(name string, ago ...time.Duration) {
	m.t.Helper()
	m.recorded("code", name, movedLeadQueueSession)
	log := ""
	for _, a := range ago {
		log += `{"type":"user","timestamp":"` + strings.TrimSuffix(movedLeadQueueAgo(a), "Z") + `.500Z","message":{"content":"a brief"}}` + "\n"
	}
	m.sessionLog(movedLeadQueueSession, log)
}

// sent is how many panes were read, Enters sent to w:p1 and resend lines logged for name.
func (m *movedLeadQueue) sent(name string) [3]int {
	return [3]int{m.logged("herdr", "agent read "), m.logged("herdr", "pane send-keys w:p1 Enter\n"), m.events("resend", name)}
}

// If the pass took a delivery for one it is not, missed one that may sit in the box, or read a pane a
// swarm.sh command is delivering to, a brief would sit unread or an unrelated paste be sent: this goes red.
// Each case is one poll over one idle agent, b1 unless name says otherwise.
func TestMovedLeadQueueResendDeliveries(t *testing.T) {
	const hour, two = time.Hour, 2 * time.Minute
	long := "ub-a-story-slug-longer-than-the-name-cut"
	for _, c := range []struct {
		rule, name string
		pane       string
		busy       string // a swarm.sh command running
		set        func(m *movedLeadQueue)
		want       [3]int // reads, Enters, resend lines
	}{
		{rule: "an idle agent with its brief in the input box gets one Enter in its pane, and one resend line",
			set: func(m *movedLeadQueue) { m.event("story", "b1", two); m.turns("b1") }, want: [3]int{1, 1, 1}},
		{rule: "an empty box under a submitted brief gets no Enter and no resend line", pane: movedLeadQueueSubmitted,
			set: func(m *movedLeadQueue) { m.event("story", "b1", two); m.turns("b1") }, want: [3]int{1, 0, 0}},
		{rule: "a working agent with the paste in its box gets no pane read",
			set: func(m *movedLeadQueue) { m.listed("b1:working"); m.event("story", "b1", two) }},
		{rule: "a finished brief, with an unrelated paste in the box after it, is not submitted", pane: movedLeadQueueFinished,
			set: func(m *movedLeadQueue) { m.event("story", "b1", two); m.turns("b1", time.Minute) }, want: [3]int{1, 0, 0}},
		{rule: "an agent with no session on record is not submitted",
			set: func(m *movedLeadQueue) { m.event("story", "b1", two) }, want: [3]int{1, 0, 0}},
		{rule: "a started brief taken up before its command logged the line, then an unrelated paste, is not submitted", pane: movedLeadQueueFinished,
			set: func(m *movedLeadQueue) { m.event("story", "b1", two); m.turns("b1", 15*time.Minute) }, want: [3]int{1, 0, 0}},
		{rule: "a told brief taken up before its tell logged the line, then an unrelated paste, is not submitted", pane: movedLeadQueueFinished,
			set: func(m *movedLeadQueue) {
				m.event("story", "b1", hour)
				m.event("tell:findings", "b1", two)
				m.turns("b1", hour, 520*time.Second)
			}, want: [3]int{1, 0, 0}},
		{rule: "a newer start that failed before sending gets no Enter from an older ok one",
			set: func(m *movedLeadQueue) {
				m.event("story", "b1", hour)
				m.event("story", "b1", two, movedLeadQueueNotSent)
				m.turns("b1")
			}, want: [3]int{1, 0, 0}},
		{rule: "a tell that failed before sending anything makes no unrelated paste a brief", pane: movedLeadQueueFinished,
			set: func(m *movedLeadQueue) {
				m.event("story", "b1", hour)
				m.event("tell:findings", "b1", two, "b1: no file /tmp/findings.md")
				m.turns("b1", hour)
			}, want: [3]int{1, 0, 0}},
		{rule: "a note makes no unrelated paste in a conductor's box a brief", name: "conduct-e", pane: movedLeadQueueFinished,
			set: func(m *movedLeadQueue) {
				m.event("conduct", "e", hour)
				m.event("tell:note", "conduct-e", two)
				m.turns("conduct-e", hour)
			}, want: [3]int{1, 0, 0}},
		{rule: "a tell that failed because the brief was not taken up is resent",
			set: func(m *movedLeadQueue) {
				m.event("story", "b1", hour)
				m.event("tell:findings", "b1", two, movedLeadQueueNotUp)
				m.turns("b1", hour)
			}, want: [3]int{1, 1, 1}},
		{rule: "an agent started by name with its brief in the box is resent", name: "the-hld",
			set: func(m *movedLeadQueue) { m.event("agent", "the-hld", two); m.turns("the-hld") }, want: [3]int{1, 1, 1}},
		{rule: "an agent a story start is still delivering to gets no pane read", busy: "story b1",
			set: func(m *movedLeadQueue) { m.event("story", "b1", hour); m.turns("b1") }},
		{rule: "a review agent that review-agent <slug> is still delivering to gets no pane read", name: "review-b1",
			busy: "review-agent b1 " + leadWaitTestURL,
			set:  func(m *movedLeadQueue) { m.event("review-agent", "b1", hour); m.turns("review-b1") }},
		{rule: "a builder whose long slug a tell is still delivering to gets no pane read", name: long[:32],
			busy: "tell " + long + " findings /tmp/f.md",
			set:  func(m *movedLeadQueue) { m.event("story", long, hour); m.turns(long[:32]) }},
		{rule: "an agent that swarm.sh agent is starting under a name agent_name lowers gets no pane read", name: "ubhld",
			busy: "agent _hld UbHld /tmp hld /tmp/b.md",
			set:  func(m *movedLeadQueue) { m.event("agent", "ubhld", hour); m.turns("ubhld") }},
		{rule: "a conductor gets no pane read while a swarm.sh merge, which may be starting it, runs", name: "conduct-e",
			busy: "merge https://github.com/o/r/pull/9",
			set:  func(m *movedLeadQueue) { m.event("conduct", "e", hour); m.turns("conduct-e") }},
		{rule: "a digit-led slug's builder, named s<slug>, is resent", name: "s2fa",
			set: func(m *movedLeadQueue) { m.event("story", "2fa", two); m.turns("s2fa") }, want: [3]int{1, 1, 1}},
		{rule: "a tell whose herdr reply could not be read, the paste maybe in the box, is resent",
			set: func(m *movedLeadQueue) {
				m.event("story", "b1", hour)
				m.event("tell:findings", "b1", two, movedLeadQueueUnread)
				m.turns("b1", hour)
			}, want: [3]int{1, 1, 1}},
		{rule: "a newer start whose pane could not be read is not sent, so an older ok one gets no Enter",
			set: func(m *movedLeadQueue) {
				m.event("story", "b1", hour)
				m.event("story", "b1", two, "b1: its pane could not be read")
				m.turns("b1")
			}, want: [3]int{1, 0, 0}},
		{rule: "a tell whose pane could not be read makes no unrelated paste a brief", pane: movedLeadQueueFinished,
			set: func(m *movedLeadQueue) {
				m.event("story", "b1", hour)
				m.event("tell:findings", "b1", two, "b1: herdr did not send it the brief (agent_blocked); its pane could not be read")
				m.turns("b1", hour)
			}, want: [3]int{1, 0, 0}},
		{rule: "a tell that starts while the pane is read gets no Enter from the pass",
			set: func(m *movedLeadQueue) {
				m.event("story", "b1", two)
				m.turns("b1")
				m.set("read.ps", "77 bash /x/bin/swarm.sh tell b1 findings /tmp/f.md\n")
			}, want: [3]int{1, 0, 0}},
		{rule: "a delivery left pending by a stopped run is resent by the next",
			set: func(m *movedLeadQueue) {
				m.event("story", "b1", two)
				m.turns("b1")
				at, _, _ := strings.Cut(m.read(".swarm/events.tsv"), "\t")
				m.put(".swarm/lead/resend", "b1\t"+at+"\tstory\t1\tpending\n")
			}, want: [3]int{1, 1, 1}},
		{rule: "a findings tell left in the box is resent, though the last turn ended just before it",
			set: func(m *movedLeadQueue) {
				m.event("story", "b1", hour)
				m.event("tell:findings", "b1", two)
				m.turns("b1", hour, 12*time.Minute)
				end := strings.TrimSuffix(movedLeadQueueAgo(200*time.Second), "Z")
				log := "claude/proj/" + movedLeadQueueSession + ".jsonl"
				m.set(log, leadWaitTestLog(m.root, log)+
					`{"type":"user","timestamp":"`+end+`.500Z","message":{"content":[{"type":"tool_result","content":"ok"}]}}`+"\n"+
					`{"type":"assistant","timestamp":"`+end+`.600Z","message":{"content":[{"type":"text","text":"PR opened"}]}}`+"\n")
			}, want: [3]int{1, 1, 1}},
	} {
		t.Run(c.rule, func(t *testing.T) {
			m := movedLeadQueueLocal(t)
			if c.name == "" {
				c.name = "b1"
			}
			if c.pane == "" {
				c.pane = movedLeadQueueUnsent
			}
			m.listed(c.name + ":idle")
			m.set("pane.w:p1", c.pane)
			c.set(m)
			if c.busy != "" {
				m.set("ps", "77 bash /x/bin/swarm.sh "+c.busy+"\n")
			}
			m.poll()
			m.is(c.rule, m.sent(c.name), c.want)
			m.silent("and the poll prints nothing and does not return")
			if c.busy != "" {
				m.unset("ps")
				m.poll()
				m.is("once it has returned, the next poll resends", m.sent(c.name), [3]int{1, 1, 1})
			}
		})
	}
}

// If a delivery were resent twice, one put off were forgotten, or a second delivery were read as the first,
// an agent would get an Enter for nothing or none for its brief: this goes red. Each case is a few polls.
func TestMovedLeadQueueResendOnce(t *testing.T) {
	const hour, two = time.Hour, 2 * time.Minute
	scene := func(t *testing.T) *movedLeadQueue {
		m := movedLeadQueueLocal(t)
		m.t = t
		m.listed("b1:idle")
		m.set("pane.w:p1", movedLeadQueueUnsent)
		return m
	}
	t.Run("a delivery", func(t *testing.T) {
		m := scene(t)
		m.event("story", "b1", two)
		m.turns("b1")
		m.poll()
		m.relog("herdr")
		m.poll()
		m.is("the next poll, with no new start or tell line, sends no second Enter", m.sent("b1"), [3]int{1, 0, 1})
	})
	t.Run("no session log yet", func(t *testing.T) {
		m := scene(t)
		m.set("pane.w:p1", movedLeadQueueFinished)
		m.event("story", "b1", two)
		m.recorded("code", "b1", movedLeadQueueSession)
		m.poll()
		m.is("an agent whose session log is missing is not submitted", m.sent("b1"), [3]int{1, 0, 0})
		m.set("pane.w:p1", movedLeadQueueUnsent)
		m.turns("b1")
		m.poll()
		m.is("once its log shows no turn, the next poll reads it again and resends", m.sent("b1"), [3]int{2, 1, 1})
	})
	t.Run("a step-up", func(t *testing.T) {
		// The first poll is done with the story line on a clear box, so only the escalate line can send.
		m := scene(t)
		m.set("pane.w:p1", movedLeadQueueSubmitted)
		m.event("story", "b1", hour)
		m.turns("b1")
		m.poll()
		m.set("pane.w:p1", movedLeadQueueUnsent)
		m.event("escalate", "b1", two, "ok (findings-3: opus -> fable)")
		m.poll()
		m.is("a stepped-up rung's handover brief left in its box is resent", m.sent("b1"), [3]int{2, 1, 1})
	})
	t.Run("a tell during the read", func(t *testing.T) {
		m := scene(t)
		m.event("story", "b1", hour)
		m.turns("b1")
		m.set("read.ev", movedLeadQueueAgo(30*time.Second)+"\ttell:findings\tb1\t-\tok\n")
		m.poll()
		m.is("a tell logged while the pane is read stops that Enter", m.sent("b1"), [3]int{1, 0, 0})
		m.poll()
		m.is("the next poll resends for the tell, once", m.sent("b1"), [3]int{2, 1, 1})
	})
	t.Run("two agents", func(t *testing.T) {
		m := scene(t)
		m.listed("b1:idle", "b2:idle")
		m.set("pane.w:p2", movedLeadQueueUnsent)
		m.event("story", "b1", two)
		m.event("story", "b2", two)
		m.turns("b1")
		m.turns("b2")
		m.poll()
		m.is("two unsent briefs are both resent in one poll", m.logged("herdr", "pane send-keys "), 2)
	})
	t.Run("a failed read", func(t *testing.T) {
		m := scene(t)
		m.event("story", "b1", two)
		m.turns("b1")
		m.set("read.fail", "")
		m.poll()
		m.is("a pane read that fails sends nothing", m.sent("b1"), [3]int{1, 0, 0})
		m.poll()
		m.is("the next poll reads it again and resends the unsent brief", m.sent("b1"), [3]int{2, 1, 1})
	})
	t.Run("a failed Enter", func(t *testing.T) {
		m := scene(t)
		m.event("story", "b1", two)
		m.turns("b1")
		m.set("keys.fail", "")
		m.poll()
		m.check("an Enter herdr fails to send logs the failure as the resend's outcome",
			m.sent("b1") == [3]int{1, 1, 1} && strings.Contains(m.read(".swarm/events.tsv"), "\tresend\tb1\tw:lead\therdr could not send Enter to w:p1"))
		m.poll()
		m.check("the next poll sends it again",
			m.sent("b1") == [3]int{2, 2, 2} && strings.Count(m.read(".swarm/events.tsv"), "\tresend\tb1\tw:lead\tok\n") == 1)
	})
	t.Run("a record that cannot be written", func(t *testing.T) {
		m := scene(t)
		m.event("story", "b1", two)
		m.turns("b1")
		if err := os.Mkdir(m.path(".swarm/lead/resend"), 0o755); err != nil {
			t.Fatal(err)
		}
		m.poll()
		m.is("a delivery whose record cannot be written gets no Enter", m.sent("b1"), [3]int{1, 0, 0})
		m.unset("proj/.swarm/lead/resend")
		m.poll()
		m.is("once it can be, the next poll resends", m.sent("b1"), [3]int{2, 1, 1})
	})
	t.Run("two tells in one second", func(t *testing.T) {
		m := scene(t)
		m.set("pane.w:p1", movedLeadQueueSubmitted)
		m.event("tell:findings", "b1", two)
		tell := m.read(".swarm/events.tsv")
		m.turns("b1", hour)
		m.poll()
		m.set("pane.w:p1", movedLeadQueueUnsent)
		m.add(".swarm/events.tsv", tell)
		m.poll()
		m.is("a second tell logged in the same second as one already checked is still resent", m.sent("b1"), [3]int{2, 1, 1})
	})
	t.Run("a held story", func(t *testing.T) {
		m := scene(t)
		m.event("story", "b1", two)
		m.turns("b1")
		m.item("h1", "kind: code", "status: ready", "held_for: needs a key")
		m.poll()
		m.says("a poll that resends and finds a held story returns on the held story alone", 0, "held: h1 (needs a key)")
		m.is("and it resent", m.sent("b1"), [3]int{1, 1, 1})
	})
	t.Run("hung reads in five panes", func(t *testing.T) {
		// Each read outlasts the poll's read time, cut to under a second here from leadwait's 20 s
		// (TestReadsFolder), by which no other may start.
		m := movedLeadQueueLocal(t)
		m.listed("a1:idle", "a2:idle", "a3:idle", "a4:idle", "a5:idle")
		for _, n := range []string{"1", "2", "3", "4", "5"} {
			m.set("hang.w:p"+n, "1")
			m.event("story", "a"+n, two)
		}
		m.item("h1", "kind: code", "status: ready", "held_for: needs a key")
		m.pollsWith(1, movedLeadQueueReadTime(900*time.Millisecond))
		// The prompt: lines start one read of their own past it, so a poll always moves on by one.
		m.check("hung reads start no more once the poll's read time is spent", m.sent("a1")[0] <= 3)
		m.says("and the poll still returns on the held story", 0, "held: h1 (needs a key)")
	})
}

// movedLeadQueueReadTime has a poll start no pane read past left, in place of leadwait's 20 s.
func movedLeadQueueReadTime(left time.Duration) func(*leadwait.Deps) {
	return func(d *leadwait.Deps) {
		resend, prompt := d.Resend, d.Prompt
		var end time.Time
		d.Resend = func(r leadwait.Reads, ps *leadwait.Procs) error {
			end = clock.Real().Add(left)
			r.Deadline = end
			return resend(r, ps)
		}
		d.Prompt = func(r leadwait.Reads, ps *leadwait.Procs) string { r.Deadline = end; return prompt(r, ps) }
	}
}

// If a hung herdr read were not cut at resend.HerdrWait, the lead would not hear of the held story the poll
// found: this goes red. It is the one test here that waits the whole bound, in a process of its own beside
// the package's other parallel tests.
func TestMovedLeadQueueHungReadIsCut(t *testing.T) {
	t.Parallel()
	m := movedLeadQueueLocal(t)
	m.listed("b1:idle")
	m.set("pane.w:p1", movedLeadQueueUnsent)
	m.set("hang.w:p1", "60")
	m.event("story", "b1", 2*time.Minute)
	m.turns("b1")
	m.item("h1", "kind: code", "status: ready", "held_for: needs a key")
	start := time.Now()
	cmd, out := m.start(t, m.env, leadWaitFlag, "0")
	err := cmd.Wait()
	m.out, m.code = out.String(), cmd.ProcessState.ExitCode()
	m.says("a hung pane read is cut off, and the poll still returns on the held story", 0, "held: h1 (needs a key)")
	m.is("with no Enter", m.sent("b1"), [3]int{1, 0, 0})
	m.check("well before the read would end", err == nil && time.Since(start) < 40*time.Second)
}

// If the marker were written on the poll that resends, missed on the one after, kept once its brief was
// taken up, or its line named the wrong exit, the lead would restart a builder that works or never hear of
// one that does not: this goes red.
func TestMovedLeadQueueUnsentMarker(t *testing.T) {
	const hour, two = time.Hour, 2 * time.Minute
	scene := func(t *testing.T, ago time.Duration, cfg ...string) *movedLeadQueue {
		m := movedLeadQueueLocal(t, cfg...)
		m.listed("b1:idle")
		m.set("pane.w:p1", movedLeadQueueUnsent)
		m.event("story", "b1", ago)
		m.turns("b1")
		return m
	}
	inSeen := func(m *movedLeadQueue) int {
		return strings.Count("\n"+m.read(".swarm/lead/seen"), "\nunsent brief: ")
	}
	t.Run("a builder", func(t *testing.T) {
		m := scene(t, two)
		// A ready story with its worktree and builder on record, which gets a restart.
		m.set("proj-wt/b1/x", "")
		m.item("b1", "kind: code", "status: ready")
		m.poll()
		m.check("the poll that resends writes no .unsent marker", m.sent("b1")[1] == 1 && !m.there(movedLeadQueueMarker))
		m.poll()
		m.check("the poll after the resend, still reading the paste in the box, writes the marker", m.there(movedLeadQueueMarker))
		m.says("and wait --lead returns, naming the builder's close and restart", 0,
			"unsent brief: b1, exit: herdr pane close w:p1 then swarm.sh restart b1, or swarm.sh hold b1 <reason>")
		m.is("with the marker written, its line is in .swarm/lead/seen", inSeen(m), 1)
		m.relog("herdr")
		m.poll()
		m.is("a later poll reads the marked pane once and sends nothing", m.sent("b1"), [3]int{1, 0, 1})
		m.check("keeps the marker", m.there(movedLeadQueueMarker))
		m.silent("and does not return")
		m.set("agents", `{"result":{"agents":[{"name":"b1","pane_id":"w:p1"}]}}`)
		m.poll()
		m.check("an agent herdr lists with no status keeps its marker", m.there(movedLeadQueueMarker))
		m.listed("b1:working")
		m.poll()
		m.check("the marker goes on the poll that finds its agent working", !m.there(movedLeadQueueMarker))
		m.is("and its line is gone from .swarm/lead/seen", inSeen(m), 0)
	})
	for _, c := range []struct {
		rule string
		set  func(m *movedLeadQueue)
	}{
		{"the marker goes on the poll that finds its box clear", func(m *movedLeadQueue) { m.set("pane.w:p1", movedLeadQueueSubmitted) }},
		{"the marker goes on the poll whose session shows a turn since the brief, a new paste in the box", func(m *movedLeadQueue) {
			m.set("pane.w:p1", movedLeadQueueFinished)
			m.turns("b1", 10*time.Second)
		}},
		{"the marker goes once herdr no longer lists its agent", func(m *movedLeadQueue) { m.listed() }},
	} {
		t.Run(c.rule, func(t *testing.T) {
			m := scene(t, hour)
			m.poll()
			m.poll()
			m.check("the marker is there first", m.there(movedLeadQueueMarker) && inSeen(m) == 1)
			c.set(m)
			m.poll()
			m.check(c.rule, !m.there(movedLeadQueueMarker) && inSeen(m) == 0)
		})
	}
	t.Run("a resend that went through", func(t *testing.T) {
		m := scene(t, two)
		m.poll()
		m.set("pane.w:p1", movedLeadQueueSubmitted)
		m.poll()
		m.check("a box clear on the poll after the resend gets no marker", !m.there(movedLeadQueueMarker))
		m.silent("and wait --lead does not return")
		m.relog("herdr")
		m.poll()
		m.is("that read after the resend is done once: the next poll reads nothing", m.sent("b1")[0], 0)
	})
	t.Run("a tell during the read after the resend", func(t *testing.T) {
		m := scene(t, hour)
		m.poll()
		m.set("read.ev", movedLeadQueueAgo(30*time.Second)+"\ttell:findings\tb1\t-\tok\n")
		m.poll()
		m.check("a tell logged during the read after the resend writes no marker", !m.there(movedLeadQueueMarker) && m.code == 1)
		m.poll()
		m.is("and the next poll resends for that tell instead", m.sent("b1"), [3]int{3, 2, 2})
	})
	t.Run("a builder in review", func(t *testing.T) {
		m := movedLeadQueueLocal(t, "merge=agent")
		m.listed("b1:idle")
		m.set("pane.w:p1", movedLeadQueueUnsent)
		m.event("story", "b1", hour)
		m.event("tell:findings", "b1", two)
		m.turns("b1", hour)
		m.item("b1", "kind: code", "status: review", "prs: "+leadWaitTestURL)
		m.poll()
		m.poll()
		m.says("a story in review's builder, its findings unsent, is kept: the exit tells it a nudge", 0,
			"unsent brief: b1, exit: swarm.sh wait --idle b1 && swarm.sh tell b1 nudge <a file asking it to act on the brief in its input box>")
	})
	t.Run("a restart", func(t *testing.T) {
		m := scene(t, hour)
		m.poll()
		m.event("restart", "b1", time.Minute, "ok (fresh on opus: no session to resume)")
		m.poll()
		m.check("a builder restarted after the resend gets its new brief resent, and no marker from the old one",
			m.sent("b1") == [3]int{2, 2, 2} && !m.there(movedLeadQueueMarker))
	})
	t.Run("the exit's pane close and restart", func(t *testing.T) {
		m := scene(t, hour)
		m.poll()
		m.poll()
		m.listed()
		m.poll()
		m.listed("b1:idle")
		m.event("restart", "b1", time.Minute, "ok (fresh on opus: no session to resume)")
		m.poll()
		m.check("after the exit's pane close and restart, the restarted builder's brief is resent",
			m.sent("b1")[1] == 2 && !m.there(movedLeadQueueMarker))
		m.poll()
		m.check("and, still in its box on the next poll, gets the marker again", m.there(movedLeadQueueMarker))
	})
	t.Run("another agent's failed Enter", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.listed("b2:working", "b1:idle")
		m.set("pane.w:p1", movedLeadQueueUnsent)
		m.set("pane.w:p2", movedLeadQueueUnsent)
		m.event("story", "b1", hour)
		m.turns("b1")
		m.turns("b2")
		m.poll()
		m.listed("b2:idle", "b1:idle")
		m.event("story", "b2", time.Minute)
		m.set("keys.fail", "")
		m.poll()
		m.check("a failed Enter to one agent does not stop the marker of another in the same poll",
			strings.Contains(m.read(".swarm/events.tsv"), "\tresend\tb2\tw:lead\therdr could not send Enter") && m.there(movedLeadQueueMarker))
	})
	// A tell takes its agent's role: from its start line, or with none, from the name it was told by.
	for _, c := range []struct {
		rule, name, exit, marker string
		set                      func(m *movedLeadQueue)
	}{
		{"a review agent's line names swarm.sh close review-<slug>, then review-agent <slug> <PR URL>", "review-b1",
			"swarm.sh close review-b1 then swarm.sh review-agent b1 " + leadWaitTestURL, "review",
			func(m *movedLeadQueue) { m.event("review-agent", "b1", two); m.turns("review-b1") }},
		{"a tell left unsent in a review agent's box gets a review marker and the review-agent exit", "review-b1",
			"swarm.sh close review-b1 then swarm.sh review-agent b1 " + leadWaitTestURL, "review",
			func(m *movedLeadQueue) {
				m.event("review-agent", "b1", hour)
				m.event("tell:nudge", "review-b1", two)
				m.turns("review-b1", hour)
			}},
		{"a tell left unsent in a conductor's box gets a conductor marker and the conduct exit", "conduct-e",
			"swarm.sh close conduct-e then swarm.sh conduct e", "conductor",
			func(m *movedLeadQueue) { m.event("tell:nudge", "conduct-e", two); m.turns("conduct-e") }},
	} {
		t.Run(c.rule, func(t *testing.T) {
			m := movedLeadQueueLocal(t)
			m.item("b1", "kind: code", "status: ready", "prs: "+leadWaitTestURL)
			m.listed(c.name + ":idle")
			m.set("pane.w:p1", movedLeadQueueUnsent)
			c.set(m)
			m.poll()
			m.poll()
			m.says(c.rule, 0, "unsent brief: "+c.name+", exit: "+c.exit)
			marker, _, _ := strings.Cut(m.read(".swarm/briefs/"+c.name+".unsent"), "\n")
			m.is("and its marker", marker, c.name+" w:p1 "+c.marker)
		})
	}
}
