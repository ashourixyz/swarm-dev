package main

// What one poll of wait --lead costs and shares over its no-agent, prompt and plan lines: how often it reads
// herdr's list and the process list, that a hung list is cut, and that the plan lines reach a run's first
// read. The lines' own rules are internal/noagent's, internal/leadprompt's and internal/prqueue's.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadwait"
)

// goneBuilder puts slug on the board, its builder started, on record and closed, its worktree kept.
func (m *movedLeadQueue) goneBuilder(slug string) {
	m.t.Helper()
	m.item(slug, "kind: code", "status: ready")
	m.recorded("code", slug, movedLeadQueueSession)
	m.event("story", slug, time.Hour)
	m.event("close", slug, time.Minute)
	if err := os.MkdirAll(noAgentTestWorktree(m.proj, slug), 0o755); err != nil {
		m.t.Fatal(err)
	}
}

// If the no-agent lines read herdr's list for themselves, or asked GitHub, each poll of every lead would cost
// a call more: this goes red. The poll that prints them reads the list once more, as line_holds' check.
func TestMovedLeadQueueNoAgentCost(t *testing.T) {
	m := movedLeadQueueLocal(t)
	m.goneBuilder("na")
	m.item("nr", "kind: code", "status: ready", "prs: "+leadWaitTestURL)
	m.listed("nr:working")
	m.event("story", "nr", time.Hour)
	m.event("review-agent", "nr", time.Minute, "review-agent: review-nr did not start")
	m.poll()
	m.says("a poll prints the line of a builder that is gone and of a review agent that never started", 0,
		"no-agent: na, exit: swarm.sh restart na, or swarm.sh hold na <reason>",
		"no-review: nr "+leadWaitTestURL+", exit: swarm.sh review-agent nr "+leadWaitTestURL+", or the fallback reviewer")
	m.is("the poll that prints them lists herdr's agents twice", m.logged("herdr", "agent list"), 2)
	m.relog("herdr")
	m.poll()
	m.silent("the next poll prints neither again")
	m.is("a poll with nothing new lists herdr's agents once", m.logged("herdr", "agent list"), 1)
	m.is("neither poll calls gh", leadWaitTestLog(m.root, "gh.log"), "")
}

// If the poll's last check did not ask which stories merged, or did not know this project's panes, a story that
// merged, or a builder that came back, while the poll ran would still wake the lead: this goes red.
func TestMovedLeadQueueNoAgentRace(t *testing.T) {
	m := movedLeadQueueLocal(t)
	for _, slug := range []string{"na", "nb", "nc"} {
		m.goneBuilder(slug)
	}
	m.pollsWith(1, func(d *leadwait.Deps) {
		queue := d.Queue
		d.Queue = func(prsAt int64) (string, int) {
			lines, code := queue(prsAt)
			m.add(".swarm/lead/merges", "M\t"+clock.Real().UTC().Format(time.RFC3339)+"\tnb\n")
			m.listed("nc:working")
			return lines, code
		}
	})
	m.says("of three gone builders, one's story merged and one listed again since the queue was read, one line is printed", 0,
		"no-agent: na, exit: swarm.sh restart na, or swarm.sh hold na <reason>")
}

// If SWARM_LEAD_LIST_WAIT did not bound herdr's list, a hung herdr would hold every other line of the poll for
// 30 seconds: this goes red.
func TestMovedLeadQueueListHung(t *testing.T) {
	m := movedLeadQueueLocal(t)
	m.goneBuilder("na")
	m.item("nh", "kind: lead", "status: ready", "escalated_from: code", "held_for: paused")
	m.set("list.hang", "")
	start := clock.Real()
	m.poll(leadEnvListWait + "=1")
	m.says("with herdr's list hung, a held story still wakes the lead and no no-agent: line is printed", 0, "held: nh (paused)")
	m.check("the poll asked for the list", leadWaitTestLog(m.root, "list.hung") != "")
	if took := clock.Real().Sub(start); took > 20*time.Second {
		t.Errorf("FAIL %s=1 cuts the hung list: the poll took %v", leadEnvListWait, took)
	}
}

// If the prompt: lines read the process list the resend pass already has, a poll would run ps, which every
// lead on the machine pays for, once more; if a poll took the last one's, a delivery begun since would be
// missed: this goes red.
func TestMovedLeadQueueOneProcessList(t *testing.T) {
	const list = "-A -ww -o command="
	m := movedLeadQueueLocal(t)
	m.listed("b1:idle", "b2:blocked")
	m.event("story", "b1", 2*time.Minute)
	m.turns("b1")
	m.screen("prompt.txt")
	m.set("pane.w:p2", leadWaitTestLog(m.root, "pane.w:p1"))
	m.set("pane.w:p1", movedLeadQueueUnsent)
	m.poll()
	m.says("the poll prints the prompt's line", 0, "prompt: b2 (prompt), exit: the user answers it in pane w:p2")
	m.is("and sends the unsent brief its Enter", m.logged("herdr", "pane send-keys w:p1 Enter\n"), 1)
	m.is("it reads the process list once, and once more before the Enter", m.logged("ps-calls", list), 2)
	m.poll()
	m.check("the next poll says the brief is still unsent", strings.HasPrefix(m.out, "unsent brief: b1, "))
	m.relog("ps-calls")
	m.polls(3) // the third ends as it reads the queue, before its resend pass
	m.is("each later poll of one run reads the process list again, once", m.logged("ps-calls", list), 2)
}

// If the prompt: lines were handed another wait than question_minutes, a question the user has not answered would
// wake the lead once and never again, or every poll: this goes red.
func TestMovedLeadQueueQuestionWaits(t *testing.T) {
	m := movedLeadQueueLocal(t, "question_minutes=5")
	m.stopped("blocked", "prompt.txt")
	m.is("a new question gives its line", m.prompts(), movedLeadQueuePrompt)
	// back moves the time wait --lead first found the question to ago before now, the record's last field.
	back := func(ago time.Duration) {
		rec := strings.TrimSuffix(m.read(".swarm/lead/stuck"), "\n")
		m.put(".swarm/lead/stuck", rec[:strings.LastIndex(rec, "\t")+1]+strconv.FormatInt(clock.Real().Add(-ago).Unix(), 10)+"\n")
	}
	back(4 * time.Minute)
	m.is("one that has waited 4 minutes of 5 gives none", m.prompts(), "")
	back(11 * time.Minute)
	m.is("one that has waited 11 minutes gives its line again, naming the periods it waited", m.prompts(),
		"prompt: b1 (prompt) waiting 10 min, exit: the user answers it in pane w:p1")
	m.is("and none on the next poll in that period", m.prompts(), "")
}

// If the poll left the plan lines out, held them back on a run's first read, or logged them under another
// word, a finished plan or a dead planner would wait for someone to look: this goes red.
func TestMovedLeadQueuePlanLines(t *testing.T) {
	m := movedLeadQueueLocal(t)
	leadPlansTestPlan(t, m.proj)
	m.put("docs/epics/f.md", "---\nstatus: active\n---\n")
	m.put(".swarm/state/scope-f", "w:p3 critic\n")
	leadPlansTestAge(t, m.path("docs/epics/f.md"), m.path(".swarm/state/scope-f"))
	m.put(".swarm/f/started/critic", "")
	started := clock.Real().Add(-30 * time.Minute) // past the longest a start may take
	if err := os.Chtimes(filepath.Join(m.proj, ".swarm/f/started/critic"), started, started); err != nil {
		t.Fatal(err)
	}
	m.unset("proj/.swarm/lead/seen")
	m.poll()
	m.says("a run's first read prints the finished plan and the agent that ended without its output", 0,
		"planned: e (survey, critic done), exit: /swarm-dev:plan-epic e",
		"plan-missing: f critic ended without its output, exit: /swarm-dev:plan-epic f (it starts that agent again)")
	log := m.read(".swarm/events.tsv")
	m.check("the planned: line logs lead-woken e", strings.Contains(log, "\tlead-woken\te\tw:lead\tok (planned)"))
	m.check("the plan-missing: line logs lead-woken f", strings.Contains(log, "\tlead-woken\tf\tw:lead\tok (plan-missing)"))
	m.poll()
	m.silent("the next poll prints neither again")
}
