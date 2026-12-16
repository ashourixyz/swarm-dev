package prompt

import (
	"errors"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// settleCall is a herdr reply: what it printed on stdout and stderr, and its exit.
func settleCall(out, errOut string, exit int) iface.HerdrCall {
	c := iface.HerdrCall{Stdout: out, Stderr: errOut, Exit: exit}
	if exit != 0 {
		c.Err = errors.New("exit status")
	}
	return c
}

// The replies and verdicts here were recorded from bash's prompt_once and agent_info (bin/lib/agents.sh
// before this port) over a stub herdr printing them. If Once or Info read another line than the last
// JSON object, took a warning line for one, counted a reply herdr failed on with no JSON as sent, or
// split a status or completion_seq otherwise, a row goes red.
func TestOnceAndInfoOverBashReplies(t *testing.T) {
	cut := iface.HerdrCall{Exit: -1, Err: errors.New("herdr agent prompt cut at its bound")}
	for _, c := range []struct {
		name       string
		call       iface.HerdrCall
		once, info string
	}{
		{"a warning line before the JSON", settleCall("warning: herdr is old\n{\"result\":{\"agent\":{\"agent_status\":\"working\"}}}\n", "", 0), "working", "- -"},
		{"server_binary_stale before the JSON", settleCall("server_binary_stale: restart it\n{\"result\":{\"agent\":{\"agent_status\":\"blocked\"}}}\n", "", 0), "blocked", "- -"},
		{"agent_blocked", settleCall("", "{\"error\":{\"code\":\"agent_blocked\",\"message\":\"m\"}}\n", 1), "agent_blocked", "- -"},
		{"a timeout with no status", settleCall("", "{\"error\":{\"code\":\"timeout\"}}\n", 1), Sent, "- -"},
		{"no JSON and exit 1", settleCall("", "herdr: connection refused\n", 1), Unread, "- -"},
		{"no JSON and exit 0", settleCall("", "", 0), Sent, "- -"},
		{"a cut herdr", cut, Unread, "- -"},
		{"idle", settleCall("{\"result\":{\"agent\":{\"agent_status\":\"idle\"}}}\n", "", 0), Sent, "idle -"},
		{"a result that is no object, exit 1", settleCall("{\"result\":[1]}\n", "", 1), Unread, "- -"},
		{"a result that is no object, exit 0", settleCall("{\"result\":[1]}\n", "", 0), Sent, "- -"},
		{"a completion_seq", settleCall("{\"result\":{\"agent\":{\"agent_status\":\"idle\",\"completion_seq\":42}}}", "", 0), Sent, "idle 42"},
		{"a null completion_seq", settleCall("{\"result\":{\"agent\":{\"agent_status\":\"done\",\"completion_seq\":null}}}", "", 0), Sent, "done None"},
		{"a status with a space", settleCall("{\"result\":{\"agent\":{\"agent_status\":\"a b\",\"completion_seq\":7}}}", "", 0), Sent, "a b 7"},
		{"an empty status", settleCall("{\"result\":{\"agent\":{\"agent_status\":\"\"}}}", "", 0), Sent, "- -"},
		{"an empty completion_seq", settleCall("{\"result\":{\"agent\":{\"agent_status\":\"idle\",\"completion_seq\":\"\"}}}", "", 0), Sent, "idle -"},
		{"a later object with neither", settleCall("{\"error\":{\"code\":\"pane_not_found\"}}\n{\"x\":1}\n", "", 1), Unread, "- -"},
		{"a status with a colon", settleCall("{\"result\":{\"agent\":{\"agent_status\":\"working:x\"}}}", "", 0), "working", "working:x -"},
		{"scalars that are no strings", settleCall("{\"result\":{\"agent\":{\"agent_status\":true,\"completion_seq\":1.5}}}", "", 0), Sent, "True 1.5"},
		{"pane_not_found", settleCall("", "{\"error\":{\"code\":\"pane_not_found\"}}", 1), "pane_not_found", "- -"},
		{"agent_not_found", settleCall("", "{\"error\":{\"code\":\"agent_not_found\"}}", 1), "agent_not_found", "- -"},
		{"server_unavailable", settleCall("", "{\"error\":{\"code\":\"server_unavailable\"}}", 1), "server_unavailable", "- -"},
	} {
		if got := Once(c.call); got != c.once {
			t.Errorf("%s: Once = %q; want %q", c.name, got, c.once)
		}
		if s, seq := Info(c.call); s+" "+seq != c.info {
			t.Errorf("%s: Info = %q %q; want %q", c.name, s, seq, c.info)
		}
	}
}

// settleAgents is a herdr whose agent get gives each of replies in turn, then no answer.
type settleAgents struct {
	replies []string
	gets    int
}

func (a *settleAgents) AgentPrompt(string, string, time.Duration) iface.HerdrCall {
	return iface.HerdrCall{}
}

func (a *settleAgents) AgentGet(string) iface.HerdrCall {
	a.gets++
	if a.gets > len(a.replies) {
		return settleCall("", "", 1)
	}
	return settleCall(a.replies[a.gets-1], "", 0)
}

// settleReply is herdr agent get's reply for status and completion_seq, "" for none.
func settleReply(status, seq string) string {
	if status == "" {
		return ""
	}
	if seq == "" {
		return `{"result":{"agent":{"agent_status":"` + status + `"}}}`
	}
	return `{"result":{"agent":{"agent_status":"` + status + `","completion_seq":` + seq + `}}}`
}

// If Settle gave another verdict than prompt_settle for a read sequence, made more reads than
// prompt_settle (two missed reads in a row end them; one in between does not), or slept other than 5 s
// before each read, a row goes red.
func TestSettleVerdicts(t *testing.T) {
	idle, done, work, miss := settleReply("idle", ""), settleReply("done", "9"), settleReply("working", ""), ""
	for _, c := range []struct {
		name           string
		status, before string
		reads          []string
		took           bool
		want           string
		gets           int
	}{
		{"working", "idle", "-", []string{idle, work}, false, Taken, 2},
		{"blocked", "idle", "-", []string{settleReply("blocked", "")}, false, Taken, 1},
		{"a turn finished since", "idle", "-", []string{done}, false, Taken, 1},
		{"the session took it", "idle", "-", []string{idle}, true, Taken, 1},
		{"idle throughout", "idle", "-", []string{idle, idle, idle}, false, "again idle", 3},
		{"done with the same turn", "done", "9", []string{done, done, done}, false, "again done", 3},
		{"two missed reads end it", "idle", "-", []string{idle, miss, miss, idle}, false, "unsure herdr gave no status for it", 3},
		{"one missed read between two does not", "idle", "-", []string{idle, miss, idle}, false, "again idle", 3},
		{"no baseline", "-", "-", []string{idle, idle, idle}, false, "unsure herdr reads it idle, with nothing from before the prompt to compare it with", 3},
		{"no baseline and a turn", "unknown", "-", []string{done, done, done}, false, "unsure herdr reads it done, with nothing from before the prompt to compare it with", 3},
		{"idle before, done after with no seq", "idle", "-", []string{settleReply("done", ""), settleReply("done", ""), settleReply("done", "")}, false, "unsure herdr reads it done with no turn finished since", 3},
		{"unclear", "idle", "-", []string{settleReply("unclear", ""), settleReply("unclear", ""), settleReply("unclear", "")}, false, "unsure herdr reads it unclear with no turn finished since", 3},
	} {
		agents, naps := &settleAgents{replies: c.reads}, 0
		deps := SettleDeps{Agents: agents, Nap: func(s float64) error {
			if s != settleNap {
				t.Errorf("%s: Nap(%v); want Nap(%d)", c.name, s, settleNap)
			}
			naps++
			return nil
		}}
		if c.took {
			deps.Took = func() bool { return true }
		}
		got := Settle(deps, SettleArgs{Target: "w1-2", Status: c.status, Completion: c.before, Reads: 3})
		if got != c.want || agents.gets != c.gets || naps != c.gets {
			t.Errorf("%s: Settle = %q after %d reads and %d naps; want %q after %d", c.name, got, agents.gets, naps, c.want, c.gets)
		}
	}
}

// If Settle read past two missed reads in a row with reads to spare, a herdr that is down would hold
// deliver_prompt for every read SETTLE_READS allows.
func TestSettleStopsOnTwoMisses(t *testing.T) {
	agents := &settleAgents{}
	got := Settle(SettleDeps{Agents: agents, Nap: func(float64) error { return nil }}, SettleArgs{Status: "idle", Completion: "-", Reads: 10})
	if got != "unsure herdr gave no status for it" || agents.gets != 2 {
		t.Errorf("Settle over a herdr that never answers = %q after %d reads; want no status after 2", got, agents.gets)
	}
}

// If FableReads dropped start_agent's fable rule, read the setting backwards, or applied it to
// another model, a fable brief would be sent again too soon, or a set timeout ignored.
func TestFableReads(t *testing.T) {
	t60 := Timeouts{PromptMs: 60000, SlowMs: 600000}
	set := Timeouts{PromptMs: 60000, SlowMs: 600000, Set: true}
	for _, c := range []struct {
		model string
		t     Timeouts
		want  int
	}{
		{"fable", t60, 48}, // (600000/2 - 60000) / 5000
		{"fable", set, 12},
		{"opus", t60, 12},
		{"fable", Timeouts{PromptMs: 5000, SlowMs: 19999}, 0}, // (9999 - 5000) / 5000, truncated as bash does
	} {
		if got := FableReads(c.model, 12, c.t); got != c.want {
			t.Errorf("FableReads(%s, 12, %+v) = %d; want %d", c.model, c.t, got, c.want)
		}
	}
}
