// Package goal holds the rules for the /goal swarm.sh sends a builder.
package goal

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// The kinds Send takes: the /goal after a builder's brief, or after the findings a tell sent it.
const (
	KindBrief    = "brief"
	KindFindings = "findings"
)

// The session states Send's wait ends on: busy, waiting (a prefix, as `waiting: <for>`), and ran, which
// Send gives an idle session with own work since the brief.
const (
	stateBusy    = "busy"
	stateIdle    = "idle"
	stateWaiting = "waiting"
	stateRan     = "ran"
)

// The goal-entry kinds Send's poll reads past or fails on (goalentry.Entry's): pasted, and refused's
// prefix with the reason after it.
const (
	entryPasted  = "pasted"
	entryRefused = "refused:"
	refusedLead  = "refused: "
)

// msPerSecond turns PROMPT_TIMEOUT_MS into the whole seconds bash's $((PROMPT_TIMEOUT_MS / 1000)) gives.
const msPerSecond = 1000

// napSeconds is how long Send naps between reads, before the scale: bash's `nap 1`.
const napSeconds = 1

// SendDeps are Send's reads and writes: the builder's session state as session_state prints it (State),
// its newest own work as session_mtime reads it, false for none (Mtime), the once delivery of the /goal
// message it is given (Deliver, deliver_prompt's once mode, whose error is its die line), the newest
// goal entry since the brief or the tell as goal_entry prints it, "" for none (Entry), the scaled sleep
// (Nap, clock.Nap) and the real clock (Now, clock.Real), which the deadlines read as bash's SECONDS did.
type SendDeps struct {
	State   func() string
	Mtime   func() (int64, bool)
	Deliver func(msg string) error
	Entry   func() string
	Nap     func(seconds float64) error
	Now     func() time.Time
}

// SendArgs are send_goal's: the story's slug, its builder's agent name, KindBrief or KindFindings, the
// goal file's condition, the since epoch (to the sub-second, as tell's findings pass it), and
// PROMPT_TIMEOUT_MS.
type SendArgs struct {
	Slug, Name, Kind, Condition string
	Since                       float64
	TimeoutMs                   int
}

// Send is send_goal (bin/lib/build.sh): nil once the builder's /goal set. It first waits up to the
// timeout's whole seconds for the session to read busy or, for the brief, idle with own work at or after
// Since (a short first turn took the brief), and fails with nothing sent when it reads waiting (a dialog,
// where Enter could approve what auto mode flagged) or neither by the deadline. It then delivers the /goal
// (Message of the condition) once and polls the session log as long again for a goal entry: none, or a
// pasted one, waits on, since a goal_status may still follow a queued paste. A refusal, a paste or no
// entry at the deadline fails. Each error is send_goal's die line, without its "swarm: ", and says the
// brief or the findings were delivered, so they are not sent again.
func Send(d SendDeps, a SendArgs) error {
	pre, post, want := a.Slug+": the brief was delivered, but", "; do not send it again", "read busy, or idle with work since the brief,"
	if a.Kind == KindFindings {
		pre, post, want = a.Slug+": the findings were delivered, but", "; do not send them again", "read busy"
	}
	secs := a.TimeoutMs / msPerSecond
	bound := strconv.Itoa(secs) + "s"
	state, err := sendWait(d, a, secs)
	if err != nil {
		return err
	}
	switch {
	case state == stateBusy || state == stateRan:
	case strings.HasPrefix(state, stateWaiting):
		return errors.New(pre + " its builder is waiting on " + agentnames.WaitingFor(state) +
			", so no /goal was sent; answer it (herdr agent read " + a.Name + ")" + post)
	default:
		return errors.New(pre + " its session did not " + want + " within " + bound + " (" + state + "), so no /goal was sent" + post)
	}
	if err := d.Deliver(Message(a.Condition)); err != nil {
		return err
	}
	entry, err := sendPoll(d, secs)
	if err != nil {
		return err
	}
	switch {
	case entry == entryPasted:
		return errors.New(pre + " its /goal was pasted as text, not run: its session log shows it queued as a prompt and no goal set; its builder is still open" + post)
	case strings.HasPrefix(entry, entryRefused):
		return errors.New(pre + " Claude Code refused its /goal (" + strings.TrimPrefix(entry, refusedLead) + "); its builder is still open" + post)
	case entry == "":
		return errors.New(pre + " its session log shows no goal set for its condition " + bound + " after the /goal; its builder is still open" + post)
	}
	return nil
}

// sendWait reads the session state until it reads busy, ran or waiting, or secs have passed, napping
// between reads, and gives the last state read. Only the brief reads an idle session with own work at
// or after Since as ran: a findings /goal must go mid-turn.
func sendWait(d SendDeps, a SendArgs, secs int) (string, error) {
	deadline := d.Now().Add(time.Duration(secs) * time.Second)
	for {
		state := d.State()
		if state == stateIdle && a.Kind == KindBrief {
			if t, ok := d.Mtime(); ok && float64(t) >= a.Since {
				state = stateRan
			}
		}
		if state == stateBusy || state == stateRan || strings.HasPrefix(state, stateWaiting) || !d.Now().Before(deadline) {
			return state, nil
		}
		if err := d.Nap(napSeconds); err != nil {
			return "", err
		}
	}
}

// sendPoll reads the goal entry until it is one but pasted, or secs have passed, napping between reads,
// and gives the last entry read.
func sendPoll(d SendDeps, secs int) (string, error) {
	deadline := d.Now().Add(time.Duration(secs) * time.Second)
	for {
		entry := d.Entry()
		if entry != "" && entry != entryPasted || !d.Now().Before(deadline) {
			return entry, nil
		}
		if err := d.Nap(napSeconds); err != nil {
			return "", err
		}
	}
}
