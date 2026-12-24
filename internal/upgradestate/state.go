// Package upgradestate is an agent's state as swarm.sh upgrade reads it, moved to Go from bash's
// upgrade_state, upgrade_sid, upgrade_session, upgrade_herdr_status and upgrade_api_stopped
// (bin/lib/lifecycle.sh), rule for rule. Only SidOf runs yet, in internal/upgradeclosed's closed check;
// the port-upgrade epic wires in the rest.
// herdr's and Claude Code's reads come in as funcs in Deps, each given the run's bound
// (UPGRADE_READ_MS); the files it reads (agents.tsv, the resume commands, the session logs) go
// through the store.
package upgradestate

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/closepanes"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/restart"
	"github.com/redscaresu/swarm-dev/internal/screen"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
)

// The states State gives.
const (
	StateIdle    = "idle"
	StateBusy    = "busy"
	StateGone    = "gone"
	StateUnknown = "unknown"
)

// StateHerdr is Session's word when no session is recorded anywhere, so herdr answers for the agent,
// as session_state printed it.
const StateHerdr = "herdr"

// herdr's agent_status words State reads.
const (
	stateHerdrIdle    = "idle"
	stateHerdrDone    = "done"
	stateHerdrWorking = "working"
)

// The keys of an agent in herdr's list, and of an entry in Claude Code's.
const (
	stateHerdrPane   = "pane_id"
	stateClaudeID    = "sessionId"
	stateClaudeState = "status"
)

// ErrCut is the error a read func gives when the bound cut its read off (within's 142).
var ErrCut = errors.New("the read ran past its bound")

// Deps is what State reads. Herdr is the round's copy of herdr's agent list (UPGRADE_HERDR), empty
// for none, which Sid then reads now through ReadHerdr. Each read func is given Bound
// (UPGRADE_READ_MS) and gives ErrCut when the bound cut it off; any other error is a failed read.
// Stderr takes the lines a cut read prints.
type Deps struct {
	Store     iface.Store
	AgentsLog string // agents.tsv
	ResumeDir string // RESUME_DIR, the resume commands
	Projects  string // CLAUDE_PROJECTS, the session logs
	Bound     time.Duration
	Herdr     []byte
	// ReadHerdr is `herdr agent list`, ReadPane `herdr agent read <pane> --source recent-unwrapped`
	// and ReadClaude `claude agents --json`.
	ReadHerdr  func(bound time.Duration) ([]byte, error)
	ReadPane   func(pane string, bound time.Duration) (string, error)
	ReadClaude func(bound time.Duration) ([]byte, error)
	Stderr     io.Writer
}

// State is upgrade_state: idle, busy, or gone or unknown for a session that will not come back on
// its own. It reads Session over Sid; herdr's fresh status (HerdrStatus) when no session is recorded
// anywhere. Claude Code's or herdr's idle, and herdr's done, are idle; busy or herdr's working is idle
// when the pane stopped on an API error (APIStopped) or the session's log ended its turn (over Sid,
// else agents.tsv's session), else busy; any other word, a waiting one too, is busy.
func (d Deps) State(name, pane string) string {
	sid := d.Sid(name, pane)
	s := d.Session(name, sid)
	if s == StateHerdr {
		s = StateHerdr + ":" + d.HerdrStatus(pane)
	}
	switch s {
	case StateIdle, StateHerdr + ":" + stateHerdrIdle, StateHerdr + ":" + stateHerdrDone:
		return StateIdle
	case StateGone, StateUnknown, StateHerdr + ":" + StateUnknown:
		return strings.TrimPrefix(s, StateHerdr+":")
	case StateBusy, StateHerdr + ":" + stateHerdrWorking:
		if sid == "" {
			sid = sessions.Sessions{Store: d.Store}.SessionID(d.AgentsLog, name)
		}
		if d.APIStopped(pane) || d.turnOver(sid) {
			return StateIdle
		}
	}
	return StateBusy
}

// turnOver is turn_over: sid's log under Projects ends its turn (sessiontail.Ended); false with no
// session or log.
func (d Deps) turnOver(sid string) bool {
	path := report.Logs{Store: d.Store}.SessionLog(d.Projects, sid, "")
	return path != "" && sessiontail.Ended(d.Store, path)
}

// Sid is upgrade_sid: SidOf over herdr's session for pane in the round's list (read now when the
// round has none), agents.tsv's session for name, and the session its resume command moved it to.
// A herdr list that cannot be read, or that the json expression raised on, lists none.
func (d Deps) Sid(name, pane string) string {
	list := d.Herdr
	if len(list) == 0 {
		var err error
		if list, err = d.ReadHerdr(d.Bound); err != nil {
			d.cut(err, "herdr agent list did not answer within %s, so this read of it failed")
			list = nil
		}
	}
	herdr, _, _ := panes.SessionForPane(list, pane) // an error reads as no session, as bash's || sid="" did
	rec := sessions.Sessions{Store: d.Store}.SessionID(d.AgentsLog, name)
	return SidOf(herdr, rec, func(rec string) (string, bool) { return restart.Session(d.Store, d.ResumeDir, rec) })
}

// SidOf is upgrade_sid's rule, which internal/upgradeclosed's closed check keeps too: herdr's session
// for the pane; with none (herdr 0.9.5), the one a /clear moved agents.tsv's session rec to (current,
// restart_session over its resume command), only when it differs from rec; else "", so agents.tsv's
// session stands.
func SidOf(herdr, rec string, current func(rec string) (string, bool)) string {
	if herdr != "" {
		return herdr
	}
	if rec == "" {
		return ""
	}
	if cur, ok := current(rec); ok && cur != rec {
		return cur
	}
	return ""
}

// Session is upgrade_session: Claude Code's status for session sid in its list, read now
// (ReadClaude), unknown when the read fails or gives no JSON list, or the entry has no status, and
// gone when the list has no such session. With no sid, it is session_state's word for agents.tsv's
// session over that same read (sessions.SessionState, waiting with ": <what>" after it), StateHerdr
// when none is recorded.
func (d Deps) Session(name, sid string) string {
	data, err := d.ReadClaude(d.Bound)
	if err != nil {
		d.cut(err, "claude agents --json did not answer within %s, so this read of an agent's state is unknown")
		data = nil // a failed read is no list, whatever it printed: unknown, never gone
	}
	if sid == "" {
		st, ok := sessions.SessionState(sessions.Sessions{Store: d.Store}.SessionID(d.AgentsLog, name), string(data))
		if !ok {
			return StateHerdr
		}
		if st.Why != "" {
			return st.Status + ": " + st.Why
		}
		return st.Status
	}
	v, err := pyjson.Decode(data)
	entries, isList := v.([]any)
	if err != nil || !isList {
		return StateUnknown
	}
	for _, e := range entries {
		o, ok := e.(pyjson.Object)
		if !ok {
			continue
		}
		if id, _ := o.Get(stateClaudeID); id != sid {
			continue
		}
		st, _ := o.Get(stateClaudeState)
		return statePrint(st, StateUnknown)
	}
	return StateGone
}

// HerdrStatus is upgrade_herdr_status: herdr's agent_status for the first agent in pane, from its
// list read now (ReadHerdr), never the round's copy; unknown when the read fails, the json expression
// raised on the list, or the status is empty.
func (d Deps) HerdrStatus(pane string) string {
	list, err := d.ReadHerdr(d.Bound)
	if err != nil {
		return StateUnknown
	}
	agents, err := panes.Agents(list)
	if err != nil {
		return StateUnknown
	}
	for _, e := range agents {
		a, ok := e.(pyjson.Object)
		if !ok {
			return StateUnknown // a.get on an agent that is no object raised
		}
		if p, _ := a.Get(stateHerdrPane); p != pane {
			continue
		}
		return statePrint(closepanes.HerdrStatus(a), StateUnknown) // the one reader of agent_status for close and upgrade
	}
	return StateUnknown
}

// statePrint is what bash read from Python's print(v or ...): Python's str() of a truthy v, its
// trailing newlines cut; none for a falsy v, or a string print refused as no UTF-8.
func statePrint(v any, none string) string {
	if !panes.Truthy(v) {
		return none
	}
	s := strings.TrimRight(panes.Str(v), "\n") // $( ) cut its trailing newlines
	if s == "" || !utf8.ValidString(s) {
		return none
	}
	return s
}

// APIStopped is upgrade_api_stopped: pane's text, read within the bound, ends its turn on an
// api-error or model-error stop (screen.Stop), and herdr says the agent is done or idle
// (HerdrStatus). A read the bound cuts off, or that fails, is no stop.
func (d Deps) APIStopped(pane string) bool {
	text, err := d.ReadPane(pane, d.Bound)
	if err != nil {
		return false
	}
	stop, _ := screen.Stop(strings.TrimRight(text, "\n")) // as $( ) gave pane_stop the text
	if stop.Kind != screen.KindAPIError && stop.Kind != screen.KindModelError {
		return false
	}
	st := d.HerdrStatus(pane)
	return st == stateHerdrDone || st == stateHerdrIdle
}

// cut prints line, with the bound as said, on Stderr when err is ErrCut.
func (d Deps) cut(err error, line string) {
	if errors.Is(err, ErrCut) && d.Stderr != nil {
		_, _ = fmt.Fprintf(d.Stderr, line+"\n", Said(d.Bound)) // a log that takes no line costs no answer
	}
}

// Said is upgrade_read_said: the bound as a line says it, to the millisecond, 20s or 2.500s.
func Said(bound time.Duration) string {
	ms := bound.Milliseconds()
	if ms%1000 == 0 {
		return fmt.Sprintf("%ds", ms/1000)
	}
	return fmt.Sprintf("%d.%03ds", ms/1000, ms%1000)
}
