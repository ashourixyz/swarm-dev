package telldeliver

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prompt"
)

// deliverRefused is deliver_prompt's die on herdr's agent_blocked with nothing sent, as tests/tell_blocked_test.sh's REFUSED.
const deliverRefused = "b1: herdr did not send it the brief: it is blocked on a question (agent_blocked); answer it, see herdr agent read b1"

// The resume command and agents.tsv lines tell_blocked_test.sh writes.
var deliverArgv = []string{"python3", "-I", "/r/sb.py", "claude", "--resume", "sb", "--model", "opus"}

const (
	deliverClaude = "2026-10-27\tcode\tb1\tclaude\topus\thigh\tsb\n"
	deliverNone   = "2026-10-27\tcode\tb1\tclaude\topus\thigh\t-\n"
)

// deliverHerdr is tell_blocked_test.sh's herdr stub as a fake: it refuses a prompt as agent_blocked
// while live is blocked, takes a report only when its seq is above lastseq (and an idle one makes it
// idle), and with raise its pane read also takes a blocked report stamped as it ends. Its clock ticks
// once on each read of it.
type deliverHerdr struct {
	live           string
	clock, lastseq int64
	raise          bool
	paneCode       int
	paneWhy        string
	agents         string
	argv           map[string]string
	reportErr      error
	prompts        []string // the targets herdr took a prompt for
	reads          []string // the panes read
	reports        []deliverReport
	said           []string
	incidents      []string
	rounds         int
}

type deliverReport struct {
	bound time.Duration
	pane  string
	r     iface.AgentReport
}

func (h *deliverHerdr) AgentPrompt(target, _ string, _ time.Duration) iface.HerdrCall {
	if h.live == "blocked" {
		return iface.HerdrCall{Stderr: `{"error":{"code":"agent_blocked","message":"agent is blocked"}}`, Exit: 1, Err: errors.New("exit 1")}
	}
	h.prompts = append(h.prompts, target)
	return iface.HerdrCall{Stdout: `{"result":{"agent":{"agent_status":"working"}}}`}
}

func (h *deliverHerdr) AgentGet(string) iface.HerdrCall {
	return iface.HerdrCall{Stdout: `{"result":{"agent":{"agent_status":"` + h.live + `"}}}`}
}

// newDeliverHerdr is b1 listed blocked with its pane clear, a Claude agent with session sb on record.
func newDeliverHerdr() *deliverHerdr {
	return &deliverHerdr{live: "blocked", agents: deliverClaude,
		argv: map[string]string{"sb": strings.Join(deliverArgv, "\n") + "\n"}}
}

// deps fills Deps with the fake, Deliver being prompt.Deliver over it, to w:9 when no target is given.
func (h *deliverHerdr) deps() Deps {
	return Deps{
		Deliver: func(target string) error {
			if target == "" {
				target = "w:9"
			}
			return prompt.Deliver(prompt.DeliverDeps{Agents: h, Nap: func(float64) error { return nil },
				Say: h.say, Session: func() prompt.Session { return prompt.Session{} }},
				prompt.DeliverArgs{Name: "b1", Target: target, Text: "carry on with the brief"})
		},
		Say: h.say,
		Now: func() time.Time { h.clock++; return time.Unix(0, h.clock) },
		PaneClear: func(pane string) (int, string) {
			h.reads = append(h.reads, pane)
			if h.raise {
				h.clock++
				h.lastseq, h.live = h.clock, "blocked"
			}
			return h.paneCode, h.paneWhy
		},
		AgentsLog: func() ([]byte, error) { return []byte(h.agents), nil },
		Argv: func(session string) ([]byte, error) {
			a, ok := h.argv[session]
			if !ok {
				return nil, errors.New("no file")
			}
			return []byte(a), nil
		},
		RestartSession: func(session string) (string, error) { return session, nil },
		Report: func(bound time.Duration, pane string, r iface.AgentReport) iface.HerdrCall {
			h.reports = append(h.reports, deliverReport{bound, pane, r})
			if h.reportErr != nil {
				return iface.HerdrCall{Exit: -1, Err: h.reportErr}
			}
			if r.Seq > h.lastseq {
				h.lastseq = r.Seq
				if r.State == "idle" {
					h.live = "idle"
				}
			}
			return iface.HerdrCall{}
		},
		Incident:    func(name, outcome string) { h.incidents = append(h.incidents, name+": "+outcome) },
		RoundFields: func() { h.rounds++ },
	}
}

func (h *deliverHerdr) say(line string) { h.said = append(h.said, line) }

// deliverEq fails t, naming what, when got is not want.
func deliverEq(t *testing.T, what string, want, got any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s:\n got %#v\nwant %#v", what, got, want)
	}
}

// deliverErr fails t at once unless err is an error, and gives its text.
func deliverErr(t *testing.T, what string, err error) string {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: Deliver = nil, want an error", what)
	}
	return err.Error()
}

func deliverNudge() Args { return Args{Name: "b1", Kind: "nudge", Pane: "w:9"} }

// A blocked refusal over a clear pane: one idle report, with its session, resume command and the
// time from before the read, at TELL_HERDR_WAIT; the line on stderr, the incident, and one prompt.
func TestDeliverBlockedClearReportsOnce(t *testing.T) {
	h := newDeliverHerdr()
	if err := Deliver(h.deps(), deliverNudge()); err != nil {
		t.Fatalf("Deliver = %v, want nil", err)
	}
	deliverEq(t, "reports", []deliverReport{{10 * time.Second, "w:9", iface.AgentReport{Source: "swarm", Agent: "claude",
		State: "idle", Seq: 1, Session: "sb", Argv: deliverArgv}}}, h.reports)
	deliverEq(t, "prompts taken", []string{"w:9"}, h.prompts)
	deliverEq(t, "stderr", []string{"b1: herdr listed it blocked, but its pane reads clear, so it was reported idle to herdr; sending again"}, h.said)
	deliverEq(t, "incidents", []string{"b1: stale-blocked: herdr listed it blocked with its pane clear; reported idle"}, h.incidents)
}

// A prompt raised just after the pane read outranks the idle report, whose --seq is from before it,
// so herdr refuses the second try too and the tell fails saying it was sent again.
func TestDeliverRaisedAfterReadKeepsBlocked(t *testing.T) {
	h := newDeliverHerdr()
	h.raise = true
	got := deliverErr(t, "raised", Deliver(h.deps(), deliverNudge()))
	deliverEq(t, "error", deliverRefused+"; it was sent again after its pane read clear and it was reported idle to herdr", got)
	deliverEq(t, "reports", 1, len(h.reports))
	deliverEq(t, "prompts taken", 0, len(h.prompts))
}

// An agent herdr answers for gets no report: a codex agent (even one whose session has a resume
// command), a name a codex agent took after a Claude one, a Claude agent with no session on record,
// a name with no line, and a line without 7 fields.
func TestDeliverHerdrOwnsNoReport(t *testing.T) {
	for name, agents := range map[string]string{
		"codex":                  "2026-10-27\tcode\tb1\tcodex\tgpt\thigh\tsb\n",
		"codex took the name":    deliverClaude + "2026-10-27\tcode\tb1\tcodex\tgpt\thigh\t-\n",
		"no session on record":   deliverNone,
		"no agents.tsv line":     "2026-10-27\tcode\tb2\tclaude\topus\thigh\tsb\n",
		"a line of other fields": "2026-10-27\tcode\tb1\tclaude\topus\tsb\n",
	} {
		h := newDeliverHerdr()
		h.agents = agents
		got := deliverErr(t, name, Deliver(h.deps(), deliverNudge()))
		deliverEq(t, name+": error", deliverRefused+"; its pane reads clear, but herdr answers for it (no Claude session with a resume command on record), so no idle report was sent", got)
		deliverEq(t, name+": reports", 0, len(h.reports))
		deliverEq(t, name+": incidents", 0, len(h.incidents))
	}
}

// A report herdr did not take within its bound fails HerdrIdle with 2, and the tell with its clause.
func TestDeliverReportCut(t *testing.T) {
	h := newDeliverHerdr()
	h.reportErr = context.DeadlineExceeded
	got := deliverErr(t, "cut", Deliver(h.deps(), deliverNudge()))
	deliverEq(t, "error", deliverRefused+"; its pane reads clear, but herdr did not take the idle report", got)
	if len(h.reports) != 1 {
		t.Fatalf("reports = %d, want 1", len(h.reports))
	}
	deliverEq(t, "report bound", 10*time.Second, h.reports[0].bound)
	deliverEq(t, "HerdrIdle", deliverCut, HerdrIdle(h.deps(), "b1", "w:9", 1))
}

// A pane that is not clear gets no report, and the refusal names what it shows.
func TestDeliverPaneNotClear(t *testing.T) {
	h := newDeliverHerdr()
	h.paneCode, h.paneWhy = 1, "its pane shows a prompt or dialog"
	got := deliverErr(t, "not clear", Deliver(h.deps(), deliverNudge()))
	deliverEq(t, "error", deliverRefused+"; its pane shows a prompt or dialog", got)
	deliverEq(t, "reports", 0, len(h.reports))
	deliverEq(t, "prompts taken", 0, len(h.prompts))
}

// A delivery from the queue goes to its own pane both tries, and Unblock reads the pane tell checked.
func TestDeliverQueuePane(t *testing.T) {
	h := newDeliverHerdr()
	if err := Deliver(h.deps(), Args{Name: "b1", Kind: "nudge", Pane: "w:9", Target: "w:7"}); err != nil {
		t.Fatalf("Deliver = %v, want nil", err)
	}
	deliverEq(t, "prompts taken", []string{"w:7"}, h.prompts)
	deliverEq(t, "panes read", []string{"w:9"}, h.reads)
}

// A failure that is no die passes through with its code, tried once.
func TestDeliverExitPassesThrough(t *testing.T) {
	tries := 0
	d := newDeliverHerdr().deps()
	d.Deliver = func(string) error { tries++; return &Exit{Code: 3} }
	var exit *Exit
	if err := Deliver(d, deliverNudge()); !errors.As(err, &exit) {
		t.Fatalf("Deliver = %v, want an *Exit", err)
	}
	deliverEq(t, "code", 3, exit.Code)
	deliverEq(t, "tries", 1, tries)
}

// The findings texts: not taken up counts as a round with what to do; sent counts as delivered; each
// puts the round's fields on the line. A nudge, and a findings tell herdr never sent, add neither.
func TestDeliverFindingsTexts(t *testing.T) {
	const notTaken = "b1: the brief was not taken up: herdr sent it the brief twice, and herdr reads it idle with no turn finished since; see herdr agent read b1"
	const mayNot = "b1: it may or may not have the brief: herdr sent it the brief once, then herdr reads it busy; it was not sent again, see herdr agent read b1"
	const unsent = "b1: herdr did not send it the brief (pane_not_found); see herdr agent read b1"
	cases := []struct {
		kind, why, want string
		rounds          int
	}{
		{"findings", notTaken, notTaken + "; the findings count as a round: read its pane (herdr agent read b1) and, if it shows they never arrived, send them again as a nudge (swarm.sh tell b1 nudge <file>), which is not a round", 1},
		{"findings", mayNot, mayNot + "; the findings count as delivered, a findings round of its build, so do not send them again", 1},
		{"findings", unsent, unsent, 0},
		{"nudge", notTaken, notTaken, 0},
	}
	for _, c := range cases {
		h := newDeliverHerdr()
		d := h.deps()
		d.Deliver = func(string) error { return errors.New(c.why) }
		what := c.kind + ": " + c.why
		got := deliverErr(t, what, Deliver(d, Args{Name: "b1", Kind: c.kind, Pane: "w:9"}))
		deliverEq(t, what, c.want, got)
		deliverEq(t, what+": rounds", c.rounds, h.rounds)
	}
}
