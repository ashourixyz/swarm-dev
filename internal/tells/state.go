// This file holds tell_state and pane_clear (bin/lib/agents.sh): the agent's state as tell and its check
// read it, and whether its pane's input box is clear for a prompt.

package tells

import (
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/screen"
)

// read_state's words State reads: busy, which it may read as idle.
const (
	stateBusy = "busy"
	stateIdle = "idle"
)

// PaneClear's exit codes past 0, as pane_clear's: the pane shows something, or could not be read.
const (
	PaneNotClear   = 1
	PaneUnreadable = 2
)

// The clauses PaneClear gives for tell's refusal.
const (
	stateShows      = "its pane shows "
	stateUnreadable = "its pane could not be read"
)

// Reads is what State and PaneClear read through, each a func the wiring fills.
type Reads struct {
	// ReadState is read_state: agentnames.ReadState for the name.
	ReadState func(name string) string
	// APIStopped is api_stopped: whether the agent in pane stopped on an API error (the `_api-stopped`
	// arm until its rule is Go).
	APIStopped func(name, pane string) bool
	// Session is recorded_session: the agent's Claude session id as agents.tsv recorded it
	// (sessions.SessionID), "" for none.
	Session func(name string) string
	// Ended is turn_over's read of a session: sessiontail.Ended over its log.
	Ended func(session string) bool
	// Status is list_field <name> agent_status over the agent list the caller read: herdr's status
	// for this project's agent called name, "" for none.
	Status func(list []byte, name string) string
	// Between is between_turns for a tell's delivery: herdr reads the agent done or idle (status, or a
	// fresh read when it is "") with only swarm.sh waits live, or tasks launched stall_minutes or more ago
	// (bgtasks' BetweenPast), which Claude Code takes a prompt beside.
	Between func(name, status string) bool
	// ReadPane is the runner's ReadPane: herdr agent read <pane> --source recent-unwrapped, within bound.
	ReadPane func(pane string, bound time.Duration) (text string, cut bool, err error)
}

// State is tell_state: ReadState's word for name, with busy read as idle once its turn is over though
// background shells keep its session busy. That is the first of: it stopped on an API error in pane, its
// recorded session's log ends on a reply that ended the turn, or between_turns holds with herdr's
// status for it from list, the agent list the caller read (turn_idle). Any other word is kept.
func (r Reads) State(name, pane string, list []byte) string {
	s := r.ReadState(name)
	if s == stateBusy && (r.APIStopped(name, pane) || r.turnIdle(name, list)) {
		return stateIdle
	}
	return s
}

// turnIdle is turn_idle: name's recorded session ended its turn, or between_turns holds.
func (r Reads) turnIdle(name string, list []byte) bool {
	if session := r.Session(name); session != "" && r.Ended(session) {
		return true
	}
	return r.Between(name, r.Status(list, name))
}

// PaneClear is pane_clear: one read of pane's screen within HerdrWait, and 0 with "" when Claude Code's
// input box is empty with nothing over it (screen.ClearWhy). Otherwise PaneNotClear with "its pane shows "
// and ClearWhy's clause, or PaneUnreadable with "its pane could not be read" when herdr failed, ran past
// the bound or printed only newlines. The text goes to ClearWhy as bash's here-string gave it: its
// trailing newlines cut and one put back.
func (r Reads) PaneClear(pane string) (int, string) {
	text, _, err := r.ReadPane(pane, HerdrWait)
	text = strings.TrimRight(text, "\n")
	if err != nil || text == "" {
		return PaneUnreadable, stateUnreadable
	}
	if why := screen.ClearWhy(text + "\n"); why != "" {
		return PaneNotClear, stateShows + why
	}
	return 0, ""
}
