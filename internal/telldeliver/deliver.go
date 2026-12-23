// Package telldeliver is tell_deliver, tell_unblock and herdr_idle (bin/lib/agents.sh, until
// tell-switch): tell's delivery of a prompt in up to two tries, with a stale blocked cleared between
// them by an idle report to herdr. The binary's tell entry (cmd/swarm/tell.go) fills its Deps.
package telldeliver

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/tells"
)

// kindFindings is the tell kind whose delivery counts as a review round.
const kindFindings = "findings"

// The clauses Unblock gives: its report went, or why none did.
const (
	deliverReported  = "reported"
	deliverHerdrOwns = "its pane reads clear, but herdr answers for it (no Claude session with a resume command on record), so no idle report was sent"
	deliverNotTaken  = "its pane reads clear, but herdr did not take the idle report"
)

// HerdrIdle's codes past 0: name is no Claude session with a resume command on record, or herdr did not
// take the report within tells.HerdrWait.
const (
	deliverNoSession = 1
	deliverCut       = 2
)

// The texts Deliver adds: the second try's note, its stderr line and incident, and the findings texts.
const (
	deliverSentAgain  = "it was sent again after its pane read clear and it was reported idle to herdr"
	deliverStale      = "stale-blocked: herdr listed it blocked with its pane clear; reported idle"
	deliverNotTakenUp = "the brief was not taken up: herdr sent it the brief"
	deliverSent       = "herdr sent it the brief"
)

// Exit is a delivery's failure that is no swarm die: tell exits with Code, its stderr already said.
type Exit struct{ Code int }

func (e *Exit) Error() string { return "exit " + strconv.Itoa(e.Code) }

// Deps are tell_deliver's reads and writes, each a func the wiring fills.
type Deps struct {
	// Deliver is deliver_prompt for the tell, to target (TELL_PANE) when it is set, else to the pane
	// that holds the name: nil once taken, its warnings on stderr; else its die line without "swarm: ",
	// or an *Exit for a failure that is no die.
	Deliver func(target string) error
	// Say writes a line on stderr.
	Say func(line string)
	// Now is the clock: Unblock's --seq is its nanoseconds.
	Now func() time.Time
	// PaneClear is tells.Reads.PaneClear: 0 with "" when pane's input box is clear, else the clause.
	PaneClear func(pane string) (int, string)
	// AgentsLog is agents.tsv's bytes.
	AgentsLog func() ([]byte, error)
	// Argv is the bytes of <resume dir>/<session>.argv, an error when it is no file.
	Argv func(session string) ([]byte, error)
	// RestartSession is restart_session (internal/restart's Session): the session id session's resume command resumes.
	RestartSession func(session string) (string, error)
	// Report is ReportAgentWithin: herdr pane report-agent pane with r, cut at bound.
	Report func(bound time.Duration, pane string, r iface.AgentReport) iface.HerdrCall
	// Incident is the `_record-incident` arm: an incident on name with outcome.
	Incident func(name, outcome string)
	// RoundFields is tell_round_fields: round= and verdict=findings on the tell's line.
	RoundFields func()
}

// Args are tell_deliver's: the agent's name, the tell's kind, the pane tell checked (Unblock's), and
// TELL_PANE, the pane a delivery from the queue goes to ("" for none).
type Args struct {
	Name, Kind, Pane, Target string
}

// Deliver is tell_deliver: deliver the prompt (d.Deliver) up to twice, nil once it went. A failure that
// is no die (*Exit) is returned as it is. When the first try is refused as blocked with nothing sent
// (prompt.HerdrBlockedUnsent) and Unblock reports the agent idle, it says so, logs a stale-blocked
// incident and tries once more; a refusal says what Unblock found. A findings tell herdr sent also says
// what to do, with the round's fields on its line. The error is the die's message without "swarm: ".
func Deliver(d Deps, a Args) error {
	var why, note string
	for try := 1; try <= 2; try++ {
		err := d.Deliver(a.Target)
		if err == nil {
			return nil
		}
		if exit := (*Exit)(nil); errors.As(err, &exit) {
			return err
		}
		why = err.Error()
		if try != 1 || !strings.Contains(why, prompt.HerdrBlockedUnsent) {
			break
		}
		if note = Unblock(d, a.Name, a.Pane); note != deliverReported {
			break
		}
		note = deliverSentAgain
		d.Say(a.Name + ": herdr listed it blocked, but its pane reads clear, so it was reported idle to herdr; sending again")
		d.Incident(a.Name, deliverStale)
	}
	if note != "" {
		why += "; " + note
	}
	return errors.New(deliverFindings(d, a, why))
}

// deliverFindings is the die's text for a.Kind: a findings tell herdr sent says whether it counts as a
// round and what to do, and puts the round's fields on the line.
func deliverFindings(d Deps, a Args, why string) string {
	if a.Kind != kindFindings {
		return why
	}
	switch {
	case strings.Contains(why, deliverNotTakenUp):
		d.RoundFields()
		return why + "; the findings count as a round: read its pane (herdr agent read " + a.Name +
			") and, if it shows they never arrived, send them again as a nudge (swarm.sh tell " + a.Name +
			" nudge <file>), which is not a round"
	case strings.Contains(why, deliverSent):
		d.RoundFields()
		return why + "; the findings count as delivered, a findings round of its build, so do not send them again"
	}
	return why
}

// Unblock is tell_unblock: after herdr refused a prompt to name as blocked, take the time, read pane
// once (PaneClear) and, with it clear, report the agent idle with that time as --seq (HerdrIdle), so a
// blocked report from a prompt raised after the read wins. It gives "reported", or why no report went,
// as a clause for Deliver's message.
func Unblock(d Deps, name, pane string) string {
	seen := d.Now().UnixNano()
	if code, found := d.PaneClear(pane); code != 0 {
		return found
	}
	switch HerdrIdle(d, name, pane, seen) {
	case 0:
		return deliverReported
	case deliverNoSession:
		return deliverHerdrOwns
	}
	return deliverNotTaken
}

// HerdrIdle is herdr_idle: report name idle on pane to herdr, as hooks/agent-state.sh does on Stop, with
// the session that its last agents.tsv line's resume command resumes (RestartSession) and the command,
// seq as --seq, within tells.HerdrWait. It gives 1 when that line is not a Claude session with such a
// command (codex), 2 when herdr did not take the report.
func HerdrIdle(d Deps, name, pane string, seq int64) int {
	kind, session := deliverLastAgent(d, name)
	if kind != "claude" {
		return deliverNoSession
	}
	data, err := d.Argv(session)
	if err != nil {
		return deliverNoSession
	}
	id, err := d.RestartSession(session)
	if err != nil {
		return deliverNoSession
	}
	// bash's while-read loop drops the text after the last newline.
	argv := strings.Split(string(data), "\n")
	argv = argv[:len(argv)-1]
	call := d.Report(tells.HerdrWait, pane, iface.AgentReport{Source: "swarm", Agent: "claude", State: "idle",
		Seq: seq, Session: id, Argv: argv})
	if call.Err != nil || call.Exit != 0 {
		return deliverCut
	}
	return 0
}

// deliverLastAgent is the kind and session of name's last 7-field agents.tsv line, "" for none or an
// unreadable file.
func deliverLastAgent(d Deps, name string) (kind, session string) {
	data, err := d.AgentsLog()
	if err != nil {
		return "", ""
	}
	for l := range strings.SplitSeq(string(data), "\n") {
		if f := strings.Split(l, "\t"); len(f) == 7 && f[2] == name {
			kind, session = f[3], f[6]
		}
	}
	return kind, session
}
