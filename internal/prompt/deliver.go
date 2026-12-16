package prompt

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// HerdrBlockedUnsent is Deliver's words when herdr refused a prompt before sending anything because it
// reads the agent blocked (agent_blocked). bin/lib/agents.sh keeps the same words as
// HERDR_BLOCKED_UNSENT, which tell_deliver matches in Deliver's message to clear a stale block: change
// both or neither.
const HerdrBlockedUnsent = "herdr did not send it the brief: it is blocked on a question (agent_blocked)"

// The codes of herdr's refusals that Deliver tells apart in Once's verdict.
const (
	codeBlocked       = "agent_blocked"
	codeAgentNotFound = "agent_not_found"
	codePaneNotFound  = "pane_not_found"
)

// Session is deliver_baseline's read of an agent started with a Claude session on record (agents.tsv),
// taken before each send. On is set when there is a session to read: its log's size then (Mark) and the
// prompt's line to look for in it (Line). Resend is set when the session read idle before the send, so
// its busy or waiting is the prompt's work and the prompt may go again when nothing shows; LogOnly when
// it read anything else, so only its log can say. The zero Session has no session to read.
type Session struct {
	On              bool
	Mark, Line      string
	Resend, LogOnly bool
}

// DeliverDeps are Deliver's reads and writes: herdr, the scaled sleep (clock.Nap), a line on stderr
// (Say), the agent's Claude session read before each send (Session), and whether that session shows it
// took the prompt (Took, session_took).
type DeliverDeps struct {
	Agents  iface.Prompts
	Nap     func(seconds float64) error
	Say     func(line string)
	Session func() Session
	Took    func(Session) bool
}

// DeliverArgs are deliver_prompt's: the agent's name and pane, the prompt's text as $(cat) gives it,
// herdr's wait for it to be taken up (PROMPT_TIMEOUT_MS), and the caller's SETTLE_READS, BRIEF_RETRIES
// and START_BACKOFF.
type DeliverArgs struct {
	Name, Target, Text      string
	Timeout                 time.Duration
	Reads, Retries, Backoff int
}

// DeliverOnce is deliver_prompt's once form: send the prompt a single time, with no wait, for the caller
// to confirm, and fail only when herdr does.
func DeliverOnce(agents iface.Prompts, name, target, text string) error {
	if c := agents.AgentPrompt(target, text, 0); c.Exit != 0 || c.Err != nil {
		return errors.New(name + ": herdr could not send it the prompt; see herdr agent read " + name)
	}
	return nil
}

// Deliver is deliver_prompt: send the prompt and confirm the agent took it, nil once it did. It reads
// the agent (Info, and d.Session) before the send, then sends it (Once) up to twice. herdr's working or
// blocked is taken; agent_blocked with nothing sent fails at once (HerdrBlockedUnsent), and with one
// sent is taken; any other refusal fails at once, but a start's agent_not_found or pane_not_found with
// nothing sent so far, which goes again up to a.Retries times, each after a longer nap and a fresh
// read. A send herdr made (Sent) or may have (Unread) is settled (Settle): taken ends it, unsure fails,
// and "again" (no turn since) sends it again only when herdr sent nothing or the session read idle
// before (Resend); else it succeeds with a warning that herdr did not show the turn start. Each error
// is deliver_prompt's die line, without its "swarm: ".
func Deliver(d DeliverDeps, a DeliverArgs) error {
	see := "see herdr agent read " + a.Name
	var status, before, verdict string
	var s Session
	baseline := func() {
		status, before = Info(d.Agents.AgentGet(a.Target))
		s = d.Session()
	}
	baseline()
	sent, unread, nf := 0, 0, 0
	for try := 1; try <= 2; try++ {
		reply := Once(d.Agents.AgentPrompt(a.Target, a.Text, a.Timeout))
		for nf < a.Retries && sent+unread == 0 && (reply == codeAgentNotFound || reply == codePaneNotFound) {
			nf++
			d.Say("swarm: " + a.Name + ": herdr found no agent to send the brief to, and sent nothing; sending it again in " +
				strconv.Itoa(a.Backoff*nf) + " s (retry " + strconv.Itoa(nf) + " of " + strconv.Itoa(a.Retries) + ")")
			// bin/swarm.sh checked the scale at startup, and bash's nap carried on past a failed sleep too.
			_ = d.Nap(float64(a.Backoff * nf))
			baseline()
			reply = Once(d.Agents.AgentPrompt(a.Target, a.Text, a.Timeout))
		}
		switch reply {
		case working, blocked:
			return nil
		case Sent:
			sent++
		case Unread:
			unread++
		case codeBlocked:
			if sent > 0 {
				return nil // blocked on a question about the one herdr sent
			}
			if unread > 0 {
				return errors.New(a.Name + ": it may or may not have the brief: " + SentNote(0, unread) +
					", then herdr refused the next: it is blocked on a question (agent_blocked); it was not sent again, " + see)
			}
			return errors.New(a.Name + ": " + HerdrBlockedUnsent + "; answer it, " + see)
		default:
			if sent+unread == 0 {
				return errors.New(a.Name + ": herdr did not send it the brief (" + reply + "); " + see)
			}
			return errors.New(a.Name + ": " + SentNote(sent, unread) + ", then could not send it again (" + reply + "); " + see)
		}
		verdict = Settle(deliverSettleDeps(d, s), SettleArgs{Target: a.Target, Status: status, Completion: before, Reads: a.Reads})
		switch {
		case verdict == Taken:
			return nil
		case strings.HasPrefix(verdict, again):
			if sent > 0 && !s.Resend {
				d.Say("warning: " + a.Name + ": " + SentNote(sent, unread) + ", and herdr did not show the turn start (it reads it " +
					strings.TrimPrefix(verdict, again) + " with no turn finished since); it was not sent again, " + see)
				return nil
			}
		default:
			return errors.New(a.Name + ": it may or may not have the brief: " + SentNote(sent, unread) + ", then " +
				strings.TrimPrefix(verdict, unsure) + "; it was not sent again, " + see)
		}
	}
	return errors.New(a.Name + ": the brief was not taken up: " + SentNote(sent, unread) + ", and herdr reads it " +
		strings.TrimPrefix(verdict, again) + " with no turn finished since; " + see)
}

// deliverSettleDeps are Settle's reads for one send: d's herdr and nap, and s's session when it has one.
func deliverSettleDeps(d DeliverDeps, s Session) SettleDeps {
	sd := SettleDeps{Agents: d.Agents, Nap: d.Nap}
	if s.On {
		sd.Took = func() bool { return d.Took(s) }
	}
	return sd
}

// SentNote is sent_note: what Deliver knows went out, the prompts herdr sent and those whose reply could
// not be read (sent or not, no one knows).
func SentNote(sent, unread int) string {
	switch {
	case sent > 0 && unread > 0:
		return "herdr sent it the brief once, and its reply to the other try could not be read"
	case sent > 0:
		return "herdr sent it the brief " + countWord(sent)
	case unread > 0:
		return "herdr's reply to the brief could not be read " + countWord(unread)
	}
	return "herdr sent it nothing"
}

// countWord is count_word: once for 1, else twice.
func countWord(n int) string {
	if n == 1 {
		return "once"
	}
	return "twice"
}

// FirstLine is `awk 'NF { print; exit }'` over a prompt file's bytes, as $(...) gives it: its first line
// holding anything but spaces and tabs, "" when none does.
func FirstLine(data []byte) string {
	for l := range strings.SplitSeq(string(data), "\n") {
		if strings.Trim(l, " \t") != "" {
			return l
		}
	}
	return ""
}
