// This file holds bash's rung_late (bin/lib/lifecycle.sh, v0.48.7): the late read of a new rung whose
// start failed, or did not show the turn start, in a way that says the brief may have gone out. The
// step-up's rung and restart's Settle run it in process (cmd/swarm/step_up.go's stepUpLate).

package rung

import (
	"fmt"
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/startretry"
)

// lateNotTaken is Late's verdict on a brief not taken up: start_rung closes the pane.
const lateNotTaken = 1

// lateBlocked is herdr's code for an agent that refused the prompt: no late read helps it.
const lateBlocked = "agent_blocked"

// lateStepUp is the caller Late names when Who is empty: start_rung's step-up.
const lateStepUp = "step-up"

// lateReadMs is how many ms each of the late read's reads stands for: rung_late's SETTLE_READS is
// SLOW_PROMPT_TIMEOUT_MS / 5000.
const lateReadMs = 5000

// lateMsPerSecond turns SLOW_PROMPT_TIMEOUT_MS into the seconds the warning names.
const lateMsPerSecond = 1000

// lateFresh and lateNoTurn are a fresh agent as Settle reads it before the prompt: idle, no turn.
const (
	lateFresh  = "idle"
	lateNoTurn = "-"
)

// lateAgainIdle is Settle's verdict on an agent still idle with no turn since.
const lateAgainIdle = "again " + lateFresh

// lateUnsure is the prefix of Settle's unsure verdict, which the message drops.
const lateUnsure = "unsure "

// LateDeps is what Late needs: Settle's reads (its Took nil, as rung_late names no session), the
// pane of the story's agent (agent_field "$(agent_name <slug>)" pane_id, "" for none),
// SLOW_PROMPT_TIMEOUT_MS, and where its messages go.
type LateDeps struct {
	Settle prompt.SettleDeps
	Pane   func(slug string) string
	SlowMs int
	Err    io.Writer
}

// LateArgs are rung_late's: the story, the new builder's model, the start's stderr, and who calls
// (step-up, start_rung's, when empty; restart, internal/restart's Settle, whose pane is never closed here).
type LateArgs struct {
	Slug, Model, Stderr, Who string
}

// Late is rung_late: when Stderr says the brief may have gone out (startretry.Unclear) and herdr did
// not refuse it as agent_blocked, it warns on d.Err and reads the agent's pane once more, as a fresh
// agent (idle, no turn), SlowMs/lateReadMs times. StartLateTaken when that read finds it took the
// brief; lateNotTaken on any other Stderr, with no pane, or when it is again idle; StartLateUnsure,
// the read's why said on d.Err, when the read is unsure.
func Late(d LateDeps, a LateArgs) int {
	if strings.Contains(a.Stderr, lateBlocked) || !startretry.Unclear(a.Stderr) {
		return lateNotTaken
	}
	pane := d.Pane(a.Slug)
	if pane == "" {
		return lateNotTaken
	}
	who, closing := a.Who, ""
	if who == "" {
		who = lateStepUp
	}
	if who == lateStepUp {
		closing = " before it is closed"
	}
	_, _ = fmt.Fprintf(d.Err, "%s: warning: %s's %s builder has not shown it took up its brief; its pane is kept and read again for %ds%s\n",
		who, a.Slug, a.Model, d.SlowMs/lateMsPerSecond, closing)
	v := prompt.Settle(d.Settle, prompt.SettleArgs{Target: pane, Status: lateFresh, Completion: lateNoTurn, Reads: d.SlowMs / lateReadMs})
	switch v {
	case prompt.Taken:
		return StartLateTaken
	case lateAgainIdle:
		return lateNotTaken
	}
	_, _ = fmt.Fprintf(d.Err, "%s: %s's %s builder: %s\n", who, a.Slug, a.Model, strings.TrimPrefix(v, lateUnsure))
	return StartLateUnsure
}
