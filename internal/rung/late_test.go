package rung

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prompt"
)

// lateTestWarn and lateTestWarnRestart are the warnings bash's rung_late printed for s1's opus and
// sonnet builders with SLOW_PROMPT_TIMEOUT_MS=300000. Every case's stderr and exit below was recorded
// at 3bea47106 by a script that sources bin/lib/lifecycle.sh with stubs (agent_name b-<slug>,
// agent_field giving the case's pane for `b-s1 pane_id`, prompt_settle logging its arguments and
// SETTLE_READS and printing the case's verdict) and runs rung_late per case. The PR quotes the script.
const (
	lateTestWarn        = "step-up: warning: s1's opus builder has not shown it took up its brief; its pane is kept and read again for 300s before it is closed\n"
	lateTestWarnRestart = "restart: warning: s1's sonnet builder has not shown it took up its brief; its pane is kept and read again for 300s\n"
	lateTestPane        = "w1:p2"
	lateTestSlowMs      = 300000
	lateTestReads       = 60 // rung_late's SETTLE_READS, as prompt_settle was given it
)

// lateTestAgents is herdr for Settle: each AgentGet of target gives reply, counted.
type lateTestAgents struct {
	reply   iface.HerdrCall
	targets []string
}

func (a *lateTestAgents) AgentPrompt(string, string, time.Duration) iface.HerdrCall {
	return iface.HerdrCall{}
}

func (a *lateTestAgents) AgentGet(target string) iface.HerdrCall {
	a.targets = append(a.targets, target)
	return a.reply
}

// lateTestStatus is herdr agent get's reply for an agent with status s and no turn finished.
func lateTestStatus(s string) iface.HerdrCall {
	return iface.HerdrCall{Stdout: `{"result":{"agent":{"agent_status":"` + s + `"}}}`}
}

// lateTestNoReply is a herdr agent get that failed with no JSON: Settle's unsure after two.
var lateTestNoReply = iface.HerdrCall{Exit: 1, Stderr: "herdr: server_unavailable\n"}

func TestLate(t *testing.T) {
	cases := []struct {
		name, model, stderr, who, pane string
		reply                          iface.HerdrCall
		want                           int
		err                            string
		reads                          int // AgentGet calls Settle made; -1 for none
	}{
		{name: "agent_blocked", model: "opus", stderr: "herdr: agent_blocked, may or may not have the brief", pane: lateTestPane, want: 1, reads: -1},
		{name: "other", model: "opus", stderr: "could not read its pane", pane: lateTestPane, want: 1, reads: -1},
		{name: "no pane", model: "opus", stderr: "it may or may not have the brief", want: 1, reads: -1},
		{name: "may or may not", model: "opus", stderr: "x may or may not have the brief y", pane: lateTestPane,
			reply: lateTestStatus("working"), want: 0, err: lateTestWarn, reads: 1},
		{name: "sent", model: "opus", stderr: "herdr sent it the brief", pane: lateTestPane,
			reply: lateTestStatus("working"), want: 0, err: lateTestWarn, reads: 1},
		{name: "unread", model: "opus", stderr: "the reply to the brief could not be read", pane: lateTestPane,
			reply: lateTestStatus("blocked"), want: 0, err: lateTestWarn, reads: 1},
		{name: "again idle", model: "opus", stderr: "herdr sent it the brief", pane: lateTestPane,
			reply: lateTestStatus("idle"), want: 1, err: lateTestWarn, reads: lateTestReads},
		{name: "unsure", model: "opus", stderr: "herdr sent it the brief", pane: lateTestPane,
			reply: lateTestNoReply, want: 2, err: lateTestWarn + "step-up: s1's opus builder: herdr gave no status for it\n", reads: 2},
		{name: "unsure restart", model: "sonnet", stderr: "herdr sent it the brief", who: "restart", pane: lateTestPane,
			reply: lateTestNoReply, want: 2, err: lateTestWarnRestart + "restart: s1's sonnet builder: herdr gave no status for it\n", reads: 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			agents := &lateTestAgents{reply: c.reply}
			var errOut strings.Builder
			var asked []string
			d := LateDeps{
				Settle: prompt.SettleDeps{Agents: agents, Nap: func(float64) error { return nil }},
				Pane:   func(slug string) string { asked = append(asked, slug); return c.pane },
				SlowMs: lateTestSlowMs,
				Err:    &errOut,
			}
			got := Late(d, LateArgs{Slug: "s1", Model: c.model, Stderr: c.stderr, Who: c.who})
			if got != c.want {
				t.Errorf("Late = %d, want %d", got, c.want)
			}
			if errOut.String() != c.err {
				t.Errorf("stderr:\n%q\nwant\n%q", errOut.String(), c.err)
			}
			if c.reads < 0 {
				if len(agents.targets) != 0 {
					t.Errorf("Settle read herdr %d times, want none", len(agents.targets))
				}
				return
			}
			if !slices.Equal(asked, []string{"s1"}) {
				t.Errorf("Pane asked for %q, want [s1]", asked)
			}
			want := slices.Repeat([]string{lateTestPane}, c.reads)
			if !slices.Equal(agents.targets, want) {
				t.Errorf("Settle read %q, want %d reads of %s", agents.targets, c.reads, lateTestPane)
			}
		})
	}
}
