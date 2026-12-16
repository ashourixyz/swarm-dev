package prompt

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// deliverHerdr answers the nth prompt with the nth of prompts and the nth agent get with the nth of gets
// (each the last from then on), and counts both.
type deliverHerdr struct {
	prompts, gets []iface.HerdrCall
	sent, read    int
	timeouts      []time.Duration
}

func (h *deliverHerdr) AgentPrompt(_, _ string, timeout time.Duration) iface.HerdrCall {
	h.sent++
	h.timeouts = append(h.timeouts, timeout)
	return h.prompts[min(h.sent, len(h.prompts))-1]
}

func (h *deliverHerdr) AgentGet(string) iface.HerdrCall {
	h.read++
	return h.gets[min(h.read, len(h.gets))-1]
}

// deliverStatus is herdr's reply naming a status; deliverCode its refusal with code, exit 1.
func deliverStatus(s string) iface.HerdrCall {
	return iface.HerdrCall{Stdout: `{"result":{"agent":{"agent_status":"` + s + `"}}}`}
}

func deliverCode(code string) iface.HerdrCall {
	return iface.HerdrCall{Stderr: `{"error":{"code":"` + code + `"}}`, Exit: 1, Err: errors.New("exit status 1")}
}

// deliverDown is herdr failing with nothing it could read.
var deliverDown = iface.HerdrCall{Stderr: "connection refused", Exit: 1, Err: errors.New("exit status 1")}

// The rows hold deliver_prompt's paths (bin/lib/agents.sh before this port) by what it sent, read, said
// and died with. If Deliver sent a prompt herdr sent once to an agent with no session again, dropped
// the warning, retried a refusal other than a start's not-found, took agent_blocked with one sent as a
// failure, or changed a die line's words (HerdrBlockedUnsent, SentNote's), a row goes red.
func TestDeliverPaths(t *testing.T) {
	timeout := deliverCode("timeout")
	idle := deliverStatus("idle")
	see := "; see herdr agent read a"
	for _, c := range []struct {
		name           string
		prompts, gets  []iface.HerdrCall
		session        Session
		took           bool
		retries        int
		sent, read     int
		err, said, nap string
	}{
		{name: "working in the reply", prompts: []iface.HerdrCall{deliverStatus("working")}, gets: []iface.HerdrCall{idle}, sent: 1, read: 1},
		{name: "agent_blocked before a send", prompts: []iface.HerdrCall{deliverCode("agent_blocked")}, gets: []iface.HerdrCall{idle}, sent: 1, read: 1,
			err: "a: " + HerdrBlockedUnsent + "; answer it, see herdr agent read a"},
		{name: "agent_blocked after one sent is taken", prompts: []iface.HerdrCall{timeout, deliverCode("agent_blocked")}, gets: []iface.HerdrCall{idle},
			session: Session{On: true, Resend: true}, sent: 2, read: 4},
		{name: "agent_blocked after one unread", prompts: []iface.HerdrCall{deliverDown, deliverCode("agent_blocked")}, gets: []iface.HerdrCall{idle}, sent: 2, read: 4,
			err: "a: it may or may not have the brief: herdr's reply to the brief could not be read once, then herdr refused the next: it is blocked on a question (agent_blocked); it was not sent again, see herdr agent read a"},
		{name: "sent then unread, then idle with no turn", prompts: []iface.HerdrCall{timeout, deliverDown}, gets: []iface.HerdrCall{idle},
			session: Session{On: true, Resend: true}, sent: 2, read: 7,
			err: "a: the brief was not taken up: herdr sent it the brief once, and its reply to the other try could not be read, and herdr reads it idle with no turn finished since" + see},
		{name: "sent to an agent with no session, idle with no turn: a warning, not sent again", prompts: []iface.HerdrCall{timeout}, gets: []iface.HerdrCall{idle}, sent: 1, read: 4,
			said: "warning: a: herdr sent it the brief once, and herdr did not show the turn start (it reads it idle with no turn finished since); it was not sent again, see herdr agent read a"},
		{name: "a claude session that took it", prompts: []iface.HerdrCall{timeout}, gets: []iface.HerdrCall{idle}, session: Session{On: true, Resend: true}, took: true, sent: 1, read: 2},
		{name: "no baseline", prompts: []iface.HerdrCall{timeout}, gets: []iface.HerdrCall{{Exit: 1, Err: errors.New("x")}, idle}, sent: 1, read: 4,
			err: "a: it may or may not have the brief: herdr sent it the brief once, then herdr reads it idle, with nothing from before the prompt to compare it with; it was not sent again, see herdr agent read a"},
		{name: "a refusal with nothing sent", prompts: []iface.HerdrCall{deliverCode("server_unavailable")}, gets: []iface.HerdrCall{idle}, sent: 1, read: 1,
			err: "a: herdr did not send it the brief (server_unavailable)" + see},
		{name: "a refusal after one unread", prompts: []iface.HerdrCall{deliverDown, deliverCode("pane_not_found")}, gets: []iface.HerdrCall{idle}, sent: 2, read: 4,
			err: "a: herdr's reply to the brief could not be read once, then could not send it again (pane_not_found)" + see},
		{name: "not found, retried with a fresh read, then working", prompts: []iface.HerdrCall{deliverCode("agent_not_found"), deliverCode("pane_not_found"), deliverStatus("working")},
			gets: []iface.HerdrCall{idle}, retries: 2, sent: 3, read: 3, nap: "3 6",
			said: "swarm: a: herdr found no agent to send the brief to, and sent nothing; sending it again in 3 s (retry 1 of 2)\nswarm: a: herdr found no agent to send the brief to, and sent nothing; sending it again in 6 s (retry 2 of 2)"},
		{name: "not found past the retries fails", prompts: []iface.HerdrCall{deliverCode("agent_not_found")}, gets: []iface.HerdrCall{idle}, retries: 1, sent: 2, read: 2, nap: "3",
			said: "swarm: a: herdr found no agent to send the brief to, and sent nothing; sending it again in 3 s (retry 1 of 1)",
			err:  "a: herdr did not send it the brief (agent_not_found)" + see},
		{name: "not found with no retries fails at once", prompts: []iface.HerdrCall{deliverCode("agent_not_found")}, gets: []iface.HerdrCall{idle}, sent: 1, read: 1,
			err: "a: herdr did not send it the brief (agent_not_found)" + see},
	} {
		h := &deliverHerdr{prompts: c.prompts, gets: c.gets}
		var said, naps []string
		d := DeliverDeps{
			Agents:  h,
			Nap:     func(s float64) error { naps = append(naps, strconv.FormatFloat(s, 'f', -1, 64)); return nil },
			Say:     func(l string) { said = append(said, l) },
			Session: func() Session { return c.session },
			Took:    func(Session) bool { return c.took },
		}
		err := Deliver(d, DeliverArgs{Name: "a", Target: "w:1", Text: "brief", Timeout: time.Second, Reads: 3, Retries: c.retries, Backoff: 3})
		got := ""
		if err != nil {
			got = err.Error()
		}
		// Settle naps settleNap before each read; only the retry naps are this test's.
		var retryNaps []string
		for _, n := range naps {
			if n != "5" {
				retryNaps = append(retryNaps, n)
			}
		}
		if got != c.err || h.sent != c.sent || h.read != c.read || strings.Join(said, "\n") != c.said || strings.Join(retryNaps, " ") != c.nap {
			t.Errorf("%s: Deliver = %q, sent %d, read %d, said %q, napped %q;\nwant %q, sent %d, read %d, said %q, napped %q",
				c.name, got, h.sent, h.read, said, retryNaps, c.err, c.sent, c.read, c.said, c.nap)
		}
		for _, to := range h.timeouts {
			if to != time.Second {
				t.Errorf("%s: a prompt waited %s; want the timeout it was given, 1s", c.name, to)
			}
		}
	}
}

// If the once form waited, or took herdr's failure for a send, a row goes red.
func TestDeliverOnce(t *testing.T) {
	h := &deliverHerdr{prompts: []iface.HerdrCall{{}}}
	if err := DeliverOnce(h, "a", "w:1", "/goal x"); err != nil || h.sent != 1 || h.timeouts[0] != 0 {
		t.Errorf("DeliverOnce = %v, sent %d with %v; want nil, one send with no wait", err, h.sent, h.timeouts)
	}
	h = &deliverHerdr{prompts: []iface.HerdrCall{deliverDown}}
	want := "a: herdr could not send it the prompt; see herdr agent read a"
	if err := DeliverOnce(h, "a", "w:1", "/goal x"); err == nil || err.Error() != want {
		t.Errorf("DeliverOnce on a failed herdr = %v; want %q", err, want)
	}
}

// SentNote's words are what tell_deliver and start_unclear match; FirstLine is awk's `NF { print; exit }`.
func TestSentNoteAndFirstLine(t *testing.T) {
	for _, c := range []struct {
		sent, unread int
		want         string
	}{
		{0, 0, "herdr sent it nothing"},
		{1, 0, "herdr sent it the brief once"},
		{2, 0, "herdr sent it the brief twice"},
		{0, 2, "herdr's reply to the brief could not be read twice"},
		{1, 1, "herdr sent it the brief once, and its reply to the other try could not be read"},
	} {
		if got := SentNote(c.sent, c.unread); got != c.want {
			t.Errorf("SentNote(%d, %d) = %q; want %q", c.sent, c.unread, got, c.want)
		}
	}
	for in, want := range map[string]string{"\n \t\n  Rerun it\nmore\n": "  Rerun it", "": "", " \n\t": "", "x\r\n": "x\r", "last": "last"} {
		if got := FirstLine([]byte(in)); got != want {
			t.Errorf("FirstLine(%q) = %q; want %q", in, got, want)
		}
	}
}
