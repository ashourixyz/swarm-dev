package main

// The prompt: lines: an agent herdr lists as stopped, its pane one of tests/fixtures/panes' stuck screens,
// gives one line, and wakes the lead again only for a new stop.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// screen makes pane w:p1 show the fixture screen name.
func (m *movedLeadQueue) screen(name string) {
	m.t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "panes", name))
	if err != nil {
		m.t.Fatal(err)
	}
	m.set("pane.w:p1", string(b))
}

// stopped makes herdr list b1 with status, its pane showing the fixture screen name.
func (m *movedLeadQueue) stopped(status, name string) {
	m.t.Helper()
	m.listed("b1:" + status)
	m.screen(name)
}

// prompts polls once and gives the prompt: lines it printed; reads the panes read since the last call.
func (m *movedLeadQueue) prompts() string {
	m.t.Helper()
	m.poll()
	var lines []string
	for _, l := range strings.Split(m.out, "\n") {
		if strings.HasPrefix(l, "prompt: ") {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

func (m *movedLeadQueue) reads() int {
	m.t.Helper()
	n := m.logged("herdr", "agent read ")
	m.relog("herdr")
	return n
}

// worked adds the agent's own work, an assistant entry of year, to log under the fixture's root.
func (m *movedLeadQueue) worked(log string, year int) {
	m.t.Helper()
	m.set(log, leadWaitTestLog(m.root, log)+`{"type":"assistant","timestamp":"`+strconv.Itoa(year)+
		`-01-01T00:00:00Z","message":{"model":"claude-opus","content":[]}}`+"\n")
}

// noise adds to log what is no work of the agent's: a resume prompt and Claude Code's synthetic API error.
func (m *movedLeadQueue) noise(log string) {
	m.t.Helper()
	m.set(log, leadWaitTestLog(m.root, log)+`{"type":"user","timestamp":"2036-01-01T00:00:00Z","message":{"content":"resume"}}`+"\n"+
		`{"type":"assistant","timestamp":"2036-01-01T00:00:01Z","message":{"model":"<synthetic>","content":[]}}`+"\n")
	late := time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(m.root, log), late, late); err != nil {
		m.t.Fatal(err)
	}
}

// inSeen is whether .swarm/lead/seen holds a line that starts with text.
func (m *movedLeadQueue) inSeen(text string) bool {
	return strings.Contains("\n"+m.read(".swarm/lead/seen"), "\n"+text)
}

// The lines of b1's stops, and its session log.
const (
	movedLeadQueuePrompt = "prompt: b1 (prompt), exit: the user answers it in pane w:p1"
	movedLeadQueueManual = "prompt: b1 (manual), exit: the user turns manual mode off in pane w:p1"
	movedLeadQueueAPI    = "prompt: b1 (api-error), exit: herdr agent read b1, then tell the user what it shows"
	movedLeadQueueLog    = "claude/proj/" + movedLeadQueueSession + ".jsonl"
)

// If a stuck screen gave another line, or none, or gave it again on the next poll, the lead would miss a
// stopped agent or be woken every poll for one it knows: this goes red.
func TestMovedLeadQueuePromptScreens(t *testing.T) {
	for _, c := range []struct{ status, screen, line string }{
		{"blocked", "prompt.txt", movedLeadQueuePrompt},
		{"blocked", "dialog.txt", movedLeadQueuePrompt},
		{"blocked", "login.txt", "prompt: b1 (login), exit: the user runs /login, then swarm.sh tell b1 resume <file>"},
		{"blocked", "api-error.txt", movedLeadQueueAPI},
		{"blocked", "manual.txt", movedLeadQueueManual},
		{"idle", "prompt.txt", movedLeadQueuePrompt},
		{"blocked", "mid-command.txt", ""},
		{"working", "prompt.txt", ""},
	} {
		t.Run(c.status+" on "+c.screen, func(t *testing.T) {
			m := movedLeadQueueLocal(t)
			m.stopped(c.status, c.screen)
			if c.status == "working" {
				defer func() { m.is("a working agent's pane is never read", m.reads(), 0) }()
			}
			m.is("the agent gives this prompt: line, or none", m.prompts(), c.line)
			m.is("the next poll is quiet", m.prompts(), "")
		})
	}
	t.Run("another project's pane", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.stopped("idle", "prompt.txt")
		m.put(".swarm/state/tab", "")
		m.is("an agent in a pane this project did not open gives no prompt: line", m.prompts(), "")
	})
	t.Run("a first read", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.stopped("blocked", "prompt.txt")
		m.unset("proj/.swarm/lead/seen")
		m.is("a first read with no lead/seen yet prints the prompt: line", m.prompts(), movedLeadQueuePrompt)
	})
	t.Run("a co-writer", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.stopped("blocked", "prompt.txt")
		m.recorded("hld", "b1", movedLeadQueueSession)
		m.is("an hld co-writer on a prompt gives no line", m.prompts(), "")
	})
	t.Run("a new pane", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.stopped("blocked", "login.txt")
		m.check("a login stop gives its line", m.prompts() != "")
		m.set("agents", `{"result":{"agents":[{"name":"b1","agent_status":"blocked","pane_id":"w:p2"}]}}`)
		m.put(".swarm/state/tab", "w:p2 b1\n")
		m.set("pane.w:p2", leadWaitTestLog(m.root, "pane.w:p1"))
		m.check("the same login in a new pane wakes the lead again", strings.HasPrefix(m.prompts(), "prompt: b1 (login)"))
	})
}

// If a clear pane were read every poll, a stuck one skipped, or the stop's key moved with anything but the
// agent's own work, the lead would be woken again for one stop or not for a new one: this goes red.
func TestMovedLeadQueuePromptRereads(t *testing.T) {
	t.Run("with a session log", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.stopped("blocked", "mid-command.txt")
		m.recorded("conduct", "b1", movedLeadQueueSession)
		m.sessionLog(movedLeadQueueSession, "")
		m.is("the first poll on a clear pane gives no line", m.prompts(), "")
		m.is("and reads it", m.reads(), 1)
		m.screen("prompt.txt")
		m.is("the next poll, nothing changed, gives none", m.prompts(), "")
		m.is("and reads no pane", m.reads(), 0)
		m.worked(movedLeadQueueLog, 2030)
		m.is("a poll after new own work in the session log finds the prompt", m.prompts(), movedLeadQueuePrompt)
		m.is("reading the pane again", m.reads(), 1)
		m.worked(movedLeadQueueLog, 2031)
		m.is("a turn that ends on the same prompt again wakes the lead again", m.prompts(), movedLeadQueuePrompt)
		m.is("the poll after it, with no turn, is quiet", m.prompts(), "")
		m.noise(movedLeadQueueLog)
		m.is("a write to the session log with no new own work does not wake the lead again", m.prompts(), "")
		m.worked(movedLeadQueueLog, 2032)
		m.is("a new own-work entry after it does", m.prompts(), movedLeadQueuePrompt)
		m.worked(strings.TrimSuffix(movedLeadQueueLog, ".jsonl")+"/subagents/agent-1.jsonl", 2033)
		m.is("own work in a Task subagent's log alone, at the same stop, gives no second line", m.prompts(), "")
		m.screen("manual.txt")
		m.poll()
		m.reads()
		m.screen("empty-box.txt")
		m.poll()
		m.check("a stuck pane is read every poll, so manual mode turned off with no turn clears its line",
			m.reads() == 1 && !m.inSeen("prompt: b1"))
		m.screen("prompt.txt")
		m.worked(movedLeadQueueLog, 2034)
		m.poll()
		m.check("a new turn that ends on a prompt brings the line back", m.inSeen(movedLeadQueuePrompt))
		m.listed("b1:idle")
		m.reads()
		m.set("ps", "77 bash /x/bin/swarm.sh tell b1 nudge /tmp/f.md\n")
		m.is("an agent a tell is delivering to is quiet", m.prompts(), "")
		m.is("and its pane is not read", m.reads(), 0)
		m.check("and its line stays in the lead's queue", m.inSeen(movedLeadQueuePrompt))
	})
	t.Run("with no session log", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.stopped("idle", "empty-box.txt")
		m.is("an idle agent at an empty box gives no line", m.prompts(), "")
		m.reads()
		m.screen("manual.txt")
		m.is("with nothing changed, the next poll gives none", m.prompts(), "")
		m.is("and reads no pane", m.reads(), 0)
		stuck := strings.Split(m.read(".swarm/lead/stuck"), "\t")
		if len(stuck) < 5 {
			t.Fatalf("FAIL the pane read is on record in .swarm/lead/stuck, got %q", stuck)
		}
		stuck[4] = "0" // the time the pane was last read
		m.put(".swarm/lead/stuck", strings.Join(stuck, "\t"))
		m.is("once promptRecheck has passed, the pane is read again and shows manual mode turned on", m.prompts(), movedLeadQueueManual)
	})
	t.Run("a status change", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.stopped("idle", "empty-box.txt")
		m.poll()
		m.stopped("blocked", "manual.txt")
		m.is("a status change reads a clear pane again at once", m.prompts(), movedLeadQueueManual)
	})
	t.Run("a brief resent", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.listed("b1:idle")
		m.set("pane.w:p1", "────────────────\n❯ [Pasted text #1 +40 lines]\n────────────────\n  ⏸ manual mode on · ? for shortcuts\n")
		m.turns("b1")
		m.event("story", "b1", 0)
		m.is("the pane the resend submits a brief in gives no line that poll", m.prompts(), "")
		m.is("the resend sends Enter to the unsent brief", m.sent("b1")[1], 1)
	})
	t.Run("the read time spent", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.listed("s1:blocked", "s2:blocked", "s3:blocked", "b1:blocked")
		b, err := os.ReadFile("../../tests/fixtures/panes/prompt.txt")
		if err != nil {
			t.Fatal(err)
		}
		m.set("pane.w:p4", string(b))
		for _, p := range []string{"1", "2", "3"} {
			m.set("hang.w:p"+p, "0.7")
		}
		cut := movedLeadQueueReadTime(1200 * time.Millisecond)
		m.pollsWith(1, cut)
		m.check("hung reads first in herdr's list use up the budget, so the fourth agent is not read", !strings.Contains(m.out, "prompt: b1 "))
		// Each poll reads at least the pane read longest ago, so b1 comes up within one poll a pane.
		for i := 0; i < 4 && !strings.Contains(m.out, "prompt: b1 "); i++ {
			m.pollsWith(1, cut)
		}
		m.check("the polls after it read it in turn and give its line", strings.Contains(m.out, "prompt: b1 (prompt)"))
	})
}

// If a poll that could not read the pane, the list or its JSON dropped the line, or read a pane while an
// upgrade restarts agents, the lead would be woken again for a stop it knows, or for the upgrade's: this
// goes red.
func TestMovedLeadQueuePromptFailedReads(t *testing.T) {
	m := movedLeadQueueLocal(t)
	m.stopped("idle", "prompt.txt")
	m.is("an idle agent on a prompt gives its line", m.prompts(), movedLeadQueuePrompt)
	quiet := func(what string) {
		t.Helper()
		m.is("a poll whose "+what+" is quiet", m.prompts(), "")
		m.check("a poll whose "+what+" keeps the line in the lead's queue", m.inSeen(movedLeadQueuePrompt))
	}
	m.stopped("blocked", "prompt.txt")
	m.unset("pane.w:p1")
	quiet("pane read fails")
	m.screen("prompt.txt")
	m.reads()
	m.is("the poll after it, with the pane back, is quiet", m.prompts(), "")
	m.is("and reads the pane it could not read", m.reads(), 1)
	m.set("list.fail", "")
	quiet("herdr agent list fails")
	m.unset("list.fail")
	m.is("the poll after it, with the list back, is quiet", m.prompts(), "")
	m.set("agents", `{"result":`)
	quiet("herdr agent list does not parse")

	m = movedLeadQueueLocal(t)
	m.stopped("blocked", "prompt.txt")
	m.set("ps", "77 bash /x/bin/swarm.sh upgrade --all\n")
	m.put(".swarm/upgrade.pid", "77 - /x/upgrade.log\n")
	m.is("while an upgrade runs no line comes", m.prompts(), "")
	m.is("and no pane is read", m.reads(), 0)
	m.unset("ps")
	m.is("once it has ended the line comes", m.prompts(), movedLeadQueuePrompt)
	left, err := filepath.Glob(m.path(".swarm/lead/reads/*"))
	if err != nil || len(left) != 0 {
		t.Errorf("FAIL a poll leaves no pane text behind: %v, %v", left, err)
	}
}

// If an API error woke the lead while a swarm.sh wait resumes the agent, or again once that wait ends
// with no new work, or a wait hid new work's stop for good, the lead would act beside the wait or never:
// this goes red.
func TestMovedLeadQueuePromptAPIErrorUnderAWait(t *testing.T) {
	const wait = "77 bash /x/bin/swarm.sh wait --stall b1\n"
	m := movedLeadQueueLocal(t)
	m.stopped("idle", "api-error.txt")
	m.set("ps", wait)
	m.is("an API error while a swarm.sh wait names the agent gives no line", m.prompts(), "")
	m.unset("ps")
	m.is("once that wait ends, the API error gives its line", m.prompts(), movedLeadQueueAPI)
	m.set("ps", wait)
	m.is("a wait started on an API error already seen is quiet", m.prompts(), "")
	m.check("and the line stays in the lead's queue", m.inSeen(movedLeadQueueAPI))
	m.unset("ps")
	m.is("once that wait ends, the same API error does not wake the lead again", m.prompts(), "")

	// With a session log, which the wait's resume writes to.
	m = movedLeadQueueLocal(t)
	m.stopped("idle", "api-error.txt")
	m.recorded("conduct", "b1", movedLeadQueueSession)
	m.worked(movedLeadQueueLog, 2035)
	m.is("an API error with a session log gives its line", m.prompts(), movedLeadQueueAPI)
	m.set("ps", wait)
	m.noise(movedLeadQueueLog)
	m.is("a wait resuming it, its resume written to the log, is quiet", m.prompts(), "")
	m.unset("ps")
	m.is("once the wait ends with no new work, the API error it hid gives no second line", m.prompts(), "")
	key := func() string { return strings.Split(m.read(".swarm/lead/stuck")+"\t\t", "\t")[2] }
	before := key()
	m.set("ps", wait)
	m.worked(movedLeadQueueLog, 2037)
	m.is("a poll the wait hides, after new own work, is quiet", m.prompts(), "")
	m.is("and keeps the key it had before the wait in .swarm/lead/stuck", key(), before)
	m.unset("ps")
	m.is("once that wait ends, the API error after the new work wakes the lead", m.prompts(), movedLeadQueueAPI)

	// agent_name makes --lead s--lead: a wait's flag is no agent's name.
	m = movedLeadQueueLocal(t)
	m.stopped("idle", "api-error.txt")
	m.listed("s--lead:idle")
	m.set("ps", "77 bash /x/bin/swarm.sh wait --lead 600000\n")
	m.check("a swarm.sh wait --lead hides no API error of an agent named s--lead", strings.HasPrefix(m.prompts(), "prompt: s--lead (api-error)"))
}

// If manual mode on a builder named the wrong story or exit, woke the lead at each prompt it answers, or
// lost its mark while it stands, a restart would resume the builder in manual mode: this goes red.
func TestMovedLeadQueuePromptManualMode(t *testing.T) {
	const hold = "prompt: b1 (manual), exit: herdr pane close w:p1 then swarm.sh hold b1 <reason>"
	builder := func(t *testing.T, screen string) *movedLeadQueue {
		m := movedLeadQueueLocal(t)
		m.stopped("blocked", screen)
		m.item("b1", "kind: code", "status: ready")
		m.recorded("code", "b1", movedLeadQueueSession)
		m.sessionLog(movedLeadQueueSession, "")
		return m
	}
	t.Run("a prompt over it", func(t *testing.T) {
		m := builder(t, "ruled-dialog.txt")
		m.is("a ready builder's permission prompt over the manual-mode footer gives a manual line", m.prompts(), hold)
		m.worked(movedLeadQueueLog, 2032)
		m.is("the next answered prompt, in manual mode still, wakes no one", m.prompts(), "")
		m.listed("b1:working")
		m.is("a poll that sees it working is quiet", m.prompts(), "")
		m.check("and keeps its manual line in the lead's queue", m.inSeen(hold))
		m.listed("b1:blocked")
		m.worked(movedLeadQueueLog, 2033)
		m.is("its next prompt in manual mode, after working, wakes no one", m.prompts(), "")
	})
	t.Run("a conductor's prompt over it", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.stopped("blocked", "ruled-dialog.txt")
		m.recorded("conduct", "b1", movedLeadQueueSession)
		m.worked(movedLeadQueueLog, 2032)
		line := movedLeadQueuePrompt + ", and turns manual mode off there"
		m.is("a conductor's prompt over the manual-mode footer is a prompt whose exit turns manual mode off", m.prompts(), line)
		m.worked(movedLeadQueueLog, 2034)
		m.is("its next prompt after a turn wakes the lead again", m.prompts(), line)
	})
	t.Run("the mark", func(t *testing.T) {
		m := builder(t, "manual.txt")
		mark := ".swarm/lead/manual/b1"
		m.is("manual mode on a ready story's builder closes its pane, then holds it (no worktree to restart)", m.prompts(), hold)
		m.is("and marks the builder in manual mode, in its agents.tsv session", strings.TrimSpace(m.read(mark)), movedLeadQueueSession)
		m.listed("b1:working")
		m.poll()
		m.check("a poll that sees it working keeps the mark", m.there(mark))
		m.stopped("blocked", "mid-command-manual.txt")
		m.poll()
		m.check("a read mid-command, the manual-mode footer still on, keeps the mark", m.there(mark))
		m.stopped("idle", "empty-box.txt")
		m.poll()
		m.check("a read that finds its pane out of manual mode drops the mark", !m.there(mark))
	})
	t.Run("a long slug", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		long := "a-story-whose-slug-runs-past-the-name-cap"
		m.listed(long[:32] + ":blocked")
		m.put(".swarm/state/tab", "w:p1 "+long+"\n")
		m.screen("manual.txt")
		m.item(long, "kind: code", "status: ready")
		m.recorded("code", long[:32], movedLeadQueueSession)
		at := "prompt: " + long[:32] + " (manual), exit: "
		m.is("manual mode on a long-slug story's builder holds the story by its full slug", m.prompts(),
			at+"herdr pane close w:p1 then swarm.sh hold "+long+" <reason>")
		m.item(long+"-2", "kind: code", "status: ready")
		m.put(".swarm/lead/seen", "")
		m.unset("proj/.swarm/lead/stuck")
		m.is("manual mode on a cut name two stories share names no story", m.prompts(), at+"the user turns manual mode off in pane w:p1")
	})
}
