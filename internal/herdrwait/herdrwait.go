// Package herdrwait waits on herdr's event stream for one pane's agent: the rules of
// bash's herdr_events (bin/lib/agents.sh), which swarm.sh wait (cmd/swarm/wait.go) runs.
//
// Wait subscribes (events.subscribe) to the pane's pane.agent_status_changed and to pane.closed and
// pane.exited, then reads its agent (agent.get), so a state it already holds counts. It gives the
// first of idle, blocked or done, or gone when the pane closes, exits or is not found. Each request
// goes on a new connection and must be answered within ReplyBound and by the deadline. A settle event
// is confirmed by agent.get, read again every RecheckEvery until it agrees. A timeout at the deadline
// is the wait over: Wait gives no word and no error. Anything else (no socket, a refused request, the
// stream ended, a reply it cannot read, herdr too slow before the deadline) is an error, and the
// caller polls herdr agent wait for what is left.
package herdrwait

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The words a wait ends on.
const (
	Idle    = "idle"
	Blocked = "blocked"
	Done    = "done"
	Gone    = "gone"
)

// settled is the agent states a wait ends on; with Gone they are every word Wait gives.
var settled = []string{Idle, Blocked, Done}

// ReplyBound is how long herdr has to accept a connection and answer a request.
const ReplyBound = 5 * time.Second

// RecheckEvery is how often agent.get is read again while it does not show a settle event, which it
// can lag.
const RecheckEvery = time.Second

// minLeft is the least time any step is given, the deadline passed or not, so a line herdr has
// already sent is still read.
const minLeft = time.Millisecond

// agentGone is agent.get's error code for a pane herdr cannot find; subGone is events.subscribe's,
// for a pane that closed before the subscription.
const (
	agentGone = "agent_not_found"
	subGone   = "pane_not_found"
)

// The request ids, so herdr's replies can be told apart in its own logs.
const (
	getID  = "swarm-get"
	waitID = "swarm-wait"
)

// The events Wait reads, as herdr names them on the stream. A lifecycle event comes as pane_<x>, a
// subscription one as pane.<x>: paneEvent reads both.
const (
	statusEvent = "pane.agent_status_changed"
	closedEvent = "pane.closed"
	exitedEvent = "pane.exited"
	eventPrefix = "pane."
	lifePrefix  = "pane_"
)

// errNotObject is a reply that is not the JSON object a field is read from.
var errNotObject = errors.New("herdr's reply is not an object")

// waiter is one wait: the runner it dials through, herdr's socket, the pane and the deadline.
type waiter struct {
	runner   iface.AgentRunner
	socket   string
	pane     string
	deadline time.Time
}

// Wait waits on the stream at socket for pane's agent until deadline, which every request counts
// against. It gives idle, blocked, done or gone; "" with no error at the timeout; and an error on any
// other failure.
func Wait(runner iface.AgentRunner, socket, pane string, deadline time.Time) (string, error) {
	w := waiter{runner: runner, socket: socket, pane: pane, deadline: deadline}
	word, err := w.watch()
	return byDeadline(deadline, "", word, err)
}

// MillisLeft is the whole milliseconds left until deadline, never under one: what the caller polls
// for after Wait failed.
func MillisLeft(deadline time.Time) int64 {
	return max(deadline.Sub(clock.Real()), minLeft).Milliseconds()
}

// by is end, or minLeft from now when end is nearer than that.
func by(end time.Time) time.Time {
	return later(end, clock.Real().Add(minLeft))
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func sooner(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// isTimeout reports whether err is a step that ran out of time.
func isTimeout(err error) bool {
	var t interface{ Timeout() bool }
	return errors.As(err, &t) && t.Timeout()
}

// byDeadline is got and err as they are, but late with no error when err is a timeout and the
// deadline has passed. A timeout before the deadline is herdr too slow to answer, not the wait over,
// so it stays an error: the caller polls instead.
func byDeadline(deadline time.Time, late, got string, err error) (string, error) {
	if err != nil && isTimeout(err) && !clock.Real().Before(deadline) {
		return late, nil
	}
	return got, err
}

// request sends req on a new connection and gives the connection and herdr's reply, decoded, all
// within ReplyBound and by the deadline. On an error the connection is closed.
func (w waiter) request(req pyjson.Object) (iface.EventStream, any, error) {
	end := sooner(clock.Real().Add(ReplyBound), w.deadline)
	line, err := pyjson.Encode(req)
	if err != nil {
		return nil, nil, err
	}
	s, err := w.runner.Events(w.socket, by(end))
	if err != nil {
		return nil, nil, err
	}
	reply, err := func() (any, error) {
		if err := s.Send(line, by(end)); err != nil {
			return nil, err
		}
		got, err := s.ReadLine(by(end))
		if err != nil {
			return nil, err
		}
		return pyjson.Decode(got)
	}()
	if err != nil {
		_ = s.Close() // the error says what went wrong; a failed close adds nothing
		return nil, nil, err
	}
	return s, reply, nil
}

// field is key's value in v, which must be an object that has it.
func field(v any, key string) (any, error) {
	o, ok := v.(pyjson.Object)
	if !ok {
		return nil, fmt.Errorf("%w: reading %s", errNotObject, key)
	}
	got, ok := o.Get(key)
	if !ok {
		return nil, fmt.Errorf("herdr's reply has no %s", key)
	}
	return got, nil
}

// errorCode is the code of reply's error, "" when it has none. A reply that is not an object, or an
// error that is not one, is an error.
func errorCode(reply any) (string, error) {
	o, ok := reply.(pyjson.Object)
	if !ok {
		return "", errNotObject
	}
	e, ok := o.Get("error")
	if !ok {
		return "", nil
	}
	eo, ok := e.(pyjson.Object)
	if !ok {
		return "", fmt.Errorf("%w: its error", errNotObject)
	}
	code, _ := eo.Get("code")
	s, _ := code.(string)
	return s, nil
}

// get is the agent's status now (agent.get), as agentStatus reads its reply.
func (w waiter) get() (string, error) {
	req := pyjson.Object{
		{Key: "id", Value: getID}, {Key: "method", Value: "agent.get"},
		{Key: "params", Value: pyjson.Object{{Key: "target", Value: w.pane}}},
	}
	s, reply, err := w.request(req)
	if err != nil {
		return "", err
	}
	_ = s.Close() // the reply is read; a failed close loses nothing
	return agentStatus(reply)
}

// agentStatus is the agent status in reply, decoded from agent.get's reply or herdr agent wait's
// (AgentWaitStatus), or Gone when herdr finds no pane. A status that is not a string is "", which ends
// no wait.
func agentStatus(reply any) (string, error) {
	code, err := errorCode(reply)
	if err != nil {
		return "", err
	}
	if code == agentGone {
		return Gone, nil
	}
	v := reply
	for _, key := range []string{"result", "agent", "agent_status"} {
		if v, err = field(v, key); err != nil {
			return "", err
		}
	}
	status, _ := v.(string)
	return status, nil
}

// event is what one stream line says about the pane: gone when it closed or exited, and otherwise
// the agent status an agent_status_changed gave, "" when that is no string.
type event struct {
	gone   bool
	status string
}

// paneEvent reads one stream line for pane. ok is false for anything that is no event of the pane's:
// another pane's event, a blank line (herdr's keepalive), a line that is not JSON or not an event.
func paneEvent(line []byte, pane string) (ev event, ok bool) {
	v, err := pyjson.Decode(line)
	if err != nil {
		return event{}, false
	}
	o, isObj := v.(pyjson.Object)
	if !isObj {
		return event{}, false
	}
	d, _ := o.Get("data")
	data, isObj := d.(pyjson.Object)
	if !isObj {
		return event{}, false
	}
	if id, _ := data.Get("pane_id"); id != pane {
		return event{}, false
	}
	k, _ := o.Get("event")
	kind, _ := k.(string)
	if rest, cut := strings.CutPrefix(kind, lifePrefix); cut {
		kind = eventPrefix + rest
	}
	switch kind {
	case closedEvent, exitedEvent:
		return event{gone: true}, true
	case statusEvent:
		s, _ := data.Get("agent_status")
		status, _ := s.(string)
		return event{status: status}, true
	}
	return event{}, false
}

// ends reports whether word ends the wait.
func ends(word string) bool {
	return word == Gone || slices.Contains(settled, word)
}

// subscribe is the events.subscribe request for the pane's status changes and every close and exit.
func (w waiter) subscribe() pyjson.Object {
	subs := []any{
		pyjson.Object{{Key: "type", Value: statusEvent}, {Key: "pane_id", Value: w.pane}},
		pyjson.Object{{Key: "type", Value: closedEvent}},
		pyjson.Object{{Key: "type", Value: exitedEvent}},
	}
	return pyjson.Object{
		{Key: "id", Value: waitID}, {Key: "method", Value: "events.subscribe"},
		{Key: "params", Value: pyjson.Object{{Key: "subscriptions", Value: subs}}},
	}
}

// watch subscribes, reads the agent, then reads the stream until a word ends the wait or the
// deadline passes.
func (w waiter) watch() (string, error) {
	stream, ack, err := w.request(w.subscribe())
	if err != nil {
		return "", err
	}
	defer func() { _ = stream.Close() }() // the wait has its answer; a failed close changes nothing
	code, err := errorCode(ack)
	if err != nil {
		return "", err
	}
	if code == subGone {
		return Gone, nil
	}
	if _, err := field(ack, "result"); err != nil {
		return "", fmt.Errorf("herdr refused the subscription: %w", err)
	}
	now, err := w.get()
	if err != nil {
		return "", err
	}
	// said: the last settle event, while agent.get does not show it. An event queued before a read may
	// be stale (idle, then working again), so agent.get decides, read again at nextCheck, every
	// RecheckEvery, however busy the stream, until it agrees, a later event says otherwise, or the
	// deadline passes, when the event's word stands if agent.get has not answered.
	said, nextCheck := "", w.deadline
	// Other panes' close and exit events keep the stream busy, so the deadline is checked here, not
	// only by each read's timeout.
	for !ends(now) && clock.Real().Before(w.deadline) {
		end := w.deadline
		if said != "" {
			end = sooner(w.deadline, nextCheck)
		}
		line, err := stream.ReadLine(by(end))
		ev, ok := event{}, false
		if err == nil {
			ev, ok = paneEvent(line, w.pane)
		} else if !isTimeout(err) || said == "" || !clock.Real().Before(w.deadline) {
			return "", err
		}
		if ok && ev.gone {
			return Gone, nil
		}
		if ok {
			said = ""
			if slices.Contains(settled, ev.status) {
				said = ev.status
			}
			nextCheck = clock.Real()
		}
		if said != "" && !clock.Real().Before(nextCheck) {
			got, err := w.get()
			if now, err = byDeadline(w.deadline, said, got, err); err != nil {
				return "", err
			}
			nextCheck = clock.Real().Add(RecheckEvery)
		}
	}
	if ends(now) {
		return now, nil
	}
	return "", nil
}
