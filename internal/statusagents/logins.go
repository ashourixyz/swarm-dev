package statusagents

// logins.go is the agents the Agents section calls auth, as data: status lists each under Waiting on you.
// The section's own row takes its auth from loginState too, so the two cannot differ.

import (
	"errors"
	"fmt"
	"time"

	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// ErrSessionList is a session list that is no JSON list, such as the "" of a claude that failed: no
// session's state is known, so nor is any login.
var ErrSessionList = errors.New("claude agents gave no session list")

// Login is an agent stopped on an expired login: its name, its pane, and the time of the log entry that
// failed, the zero time when that entry has none.
type Login struct {
	Agent, Pane string
	At          time.Time
}

// Logins is each agent whose Agents row is auth, in the rows' order. It reads no pane. Its error is a
// list it could not read (ErrNoList, ErrSessionList) or one Report gives, and then there is no answer.
func Logins(d Deps, in Input) ([]Login, error) {
	l, err := readLists(d, in)
	if err != nil {
		return nil, err
	}
	if v, err := pyjson.Decode([]byte(in.Sessions)); err != nil {
		return nil, ErrSessionList
	} else if _, ok := v.([]any); !ok {
		return nil, ErrSessionList
	}
	r := newReporter(d, in)
	var out []Login
	for _, rec := range l.records {
		a := l.agents[rec.Pane]
		name, err := agentName(a, rec)
		if err != nil {
			return nil, err
		}
		sid := r.sess.SessionID(in.Log, name)
		s, has := sessions.SessionState(sid, in.Sessions)
		state, at, err := r.loginState(a, rec.Pane, name, sid, s, has)
		if err != nil {
			return nil, err
		}
		if state == stateAuth {
			out = append(out, Login{Agent: name, Pane: rec.Pane, At: at})
		}
	}
	return out, nil
}

// loginState is panes.AgentState, except that an idle session whose login expired is stateAuth, with the
// time of the entry that failed. It reads no pane. A herdr status that is no string, which AgentState
// gives as "", is an error, as status_report.py raised on it.
func (r reporter) loginState(a pyjson.Object, pane, name, sid string, s sessions.State, hasSession bool) (string, time.Time, error) {
	var word *panes.Session
	if hasSession {
		word = &panes.Session{Word: s.Status}
	}
	state, _ := panes.AgentState(a, name, word)
	if state == "" {
		return "", time.Time{}, fmt.Errorf("herdr's agent in pane %s has a status that is no string", pane)
	}
	if state != panes.Idle || !hasSession {
		return state, time.Time{}, nil
	}
	at, expired, err := r.sess.LoginExpiredAt(sid)
	if err != nil || !expired {
		return state, time.Time{}, err
	}
	return stateAuth, at, nil
}
