package herdrwait

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// pane is the pane every fake herdr here answers for.
const pane = "w:7"

// testDeadline is how long a wait here may run when it should end on its own before that.
const testDeadline = 3 * time.Second

// hang is how long a test lets a wait run before calling it stuck.
const hang = 5 * time.Second

// answer is what the fake herdr does with one request: the lines it sends, then, once they are read,
// eof to close the connection, busy to send busyLine at once on every read for ever, or neither to
// send nothing more, so a read times out at its deadline.
type answer struct {
	lines []string
	eof   bool
	busy  bool
}

// busyLine is another pane's close, which every pane's subscription to pane.closed gets.
var busyLine = `{"event": "pane_closed", "data": {"type": "pane_closed", "pane_id": "w:8", "workspace_id": "w"}}`

// fakeHerdr answers each connection's first line by its method, and counts the agent.get reads.
type fakeHerdr struct {
	iface.AgentRunner
	dialErr   error
	subscribe answer
	get       func(n int) answer // n counts the agent.get reads from 1
	mu        sync.Mutex
	gets      int
}

func (h *fakeHerdr) Events(socket string, deadline time.Time) (iface.EventStream, error) {
	if h.dialErr != nil {
		return nil, h.dialErr
	}
	return &fakeConn{h: h}, nil
}

func (h *fakeHerdr) getCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.gets
}

// fakeConn is one connection to the fake herdr.
type fakeConn struct {
	h      *fakeHerdr
	answer answer
}

func (c *fakeConn) Send(line []byte, deadline time.Time) error {
	req, err := pyjson.Decode(line)
	if err != nil {
		return err
	}
	method, _ := req.(pyjson.Object).Get("method")
	switch method {
	case "events.subscribe":
		c.answer = c.h.subscribe
	case "agent.get":
		c.h.mu.Lock()
		c.h.gets++
		n := c.h.gets
		c.h.mu.Unlock()
		c.answer = c.h.get(n)
	default:
		return fmt.Errorf("the fake herdr has no method %v", method)
	}
	return nil
}

func (c *fakeConn) ReadLine(deadline time.Time) ([]byte, error) {
	if len(c.answer.lines) > 0 {
		line := c.answer.lines[0]
		c.answer.lines = c.answer.lines[1:]
		return []byte(line), nil
	}
	switch {
	case c.answer.busy:
		return []byte(busyLine), nil
	case c.answer.eof:
		return nil, fmt.Errorf("herdr closed the connection: %w", io.EOF)
	}
	time.Sleep(time.Until(deadline))
	return nil, fmt.Errorf("read: %w", os.ErrDeadlineExceeded)
}

func (c *fakeConn) Close() error { return nil }

// The lines the fake herdr sends.
const (
	ack        = `{"id": "swarm-wait", "result": {"type": "subscription_started"}}`
	otherIdle  = `{"event": "pane.agent_status_changed", "data": {"pane_id": "w:8", "workspace_id": "w", "agent_status": "idle"}}`
	ownIdle    = `{"event": "pane.agent_status_changed", "data": {"pane_id": "w:7", "workspace_id": "w", "agent_status": "idle"}}`
	ownBlocked = `{"event": "pane.agent_status_changed", "data": {"pane_id": "w:7", "workspace_id": "w", "agent_status": "blocked"}}`
	ownClosed  = `{"event": "pane_closed", "data": {"type": "pane_closed", "pane_id": "w:7", "workspace_id": "w"}}`
	ownExited  = `{"event": "pane.exited", "data": {"pane_id": "w:7", "workspace_id": "w"}}`
)

// status is agent.get's reply with the agent in state.
func status(state string) answer {
	return answer{lines: []string{`{"id": "swarm-get", "result": {"agent": {"pane_id": "w:7", "agent_status": "` + state + `"}}}`}}
}

// statuses is an agent.get that answers the nth read with states[n-1], and the last state after.
func statuses(states ...string) func(int) answer {
	return func(n int) answer { return status(states[min(n, len(states))-1]) }
}

// run is Wait on h for pane with deadline from now, failing the test when it has not ended by hang.
func run(t *testing.T, h *fakeHerdr, deadline time.Duration) (string, error) {
	t.Helper()
	type result struct {
		word string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		word, err := Wait(h, "/fake/h.sock", pane, time.Now().Add(deadline))
		done <- result{word, err}
	}()
	select {
	case r := <-done:
		return r.word, r.err
	case <-time.After(hang):
		t.Fatalf("the wait still runs after %v, past its %v deadline", hang, deadline)
		return "", nil
	}
}

// If the wait took another pane's event, or the event without agent.get's word, the word would be
// wrong; if it stopped reading at agent.get's first working, it would time out.
func TestWaitSettlesOnConfirmedEvent(t *testing.T) {
	h := &fakeHerdr{subscribe: answer{lines: []string{ack, otherIdle, ownBlocked}}, get: statuses("working", "blocked")}
	word, err := run(t, h, testDeadline)
	if word != Blocked || err != nil || h.getCount() != 2 {
		t.Errorf("Wait = %q, %v after %d agent.get read(s); want blocked after 2", word, err, h.getCount())
	}
}

// If agent.get's own word did not count, an agent already blocked when the wait subscribed would wait
// for an event that never comes.
func TestWaitTakesTheStateAlreadyHeld(t *testing.T) {
	h := &fakeHerdr{subscribe: answer{lines: []string{ack}}, get: statuses("blocked")}
	if word, err := run(t, h, testDeadline); word != Blocked || err != nil {
		t.Errorf("Wait = %q, %v; want blocked", word, err)
	}
}

// If the wait dropped gone on a close or an exit, in either envelope, or on herdr's not-found codes,
// a closed pane would hold it to the deadline.
func TestWaitGone(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    *fakeHerdr
	}{
		{"pane_closed, the lifecycle envelope", &fakeHerdr{subscribe: answer{lines: []string{ack, otherIdle, ownClosed}}, get: statuses("working")}},
		{"pane.exited", &fakeHerdr{subscribe: answer{lines: []string{ack, ownExited}}, get: statuses("working")}},
		{"agent.get's agent_not_found", &fakeHerdr{subscribe: answer{lines: []string{ack}}, get: func(int) answer {
			return answer{lines: []string{`{"id": "swarm-get", "error": {"code": "agent_not_found", "message": "not found"}}`}}
		}}},
		{"events.subscribe's pane_not_found", &fakeHerdr{subscribe: answer{lines: []string{
			`{"id": "swarm-wait", "error": {"code": "pane_not_found", "message": "pane w:7 not found"}}`,
		}}, get: statuses("working")}},
	} {
		if word, err := run(t, tc.h, testDeadline); word != Gone || err != nil {
			t.Errorf("%s: Wait = %q, %v; want gone", tc.name, word, err)
		}
	}
}

// If the wait took a settle event without agent.get's word, an idle event queued before the agent
// went back to work would end it on idle.
func TestWaitStaleEventNeedsAgentGet(t *testing.T) {
	h := &fakeHerdr{subscribe: answer{lines: []string{ack, ownIdle}}, get: statuses("working")}
	word, err := run(t, h, 400*time.Millisecond)
	if word != "" || err != nil || h.getCount() < 2 {
		t.Errorf("Wait = %q, %v after %d agent.get read(s); want the timeout, after the event's read", word, err, h.getCount())
	}
}

// If the wait stopped reading agent.get after it first lagged the event, it would time out on an
// agent that is blocked.
func TestWaitRereadsALaggingAgentGet(t *testing.T) {
	h := &fakeHerdr{subscribe: answer{lines: []string{ack, ownBlocked}}, get: statuses("working", "working", "blocked")}
	if word, err := run(t, h, testDeadline); word != Blocked || err != nil {
		t.Errorf("Wait = %q, %v; want blocked", word, err)
	}
}

// If each line of the stream put off the next agent.get, one busy with other panes' events would hold the
// wait on a blocked agent whose agent.get lags to the deadline.
func TestWaitRereadsUnderABusyStream(t *testing.T) {
	h := &fakeHerdr{subscribe: answer{lines: []string{ack, ownBlocked}, busy: true}, get: statuses("working", "working", "blocked")}
	if word, err := run(t, h, testDeadline); word != Blocked || err != nil {
		t.Errorf("Wait = %q, %v; want blocked", word, err)
	}
}

// If agent.get cut off by the deadline voided the event, a blocked agent whose herdr is slow would
// time out.
func TestWaitKeepsTheEventWhenAgentGetIsLate(t *testing.T) {
	h := &fakeHerdr{subscribe: answer{lines: []string{ack, ownBlocked}}, get: func(n int) answer {
		if n == 1 {
			return status("working")
		}
		return answer{}
	}}
	if word, err := run(t, h, 500*time.Millisecond); word != Blocked || err != nil {
		t.Errorf("Wait = %q, %v; want blocked", word, err)
	}
}

// If the read loop left the deadline to each read's timeout, a stream busy with other panes' events
// would hold the wait for ever: every read has a line at once.
func TestWaitBusyStreamEndsAtTheDeadline(t *testing.T) {
	h := &fakeHerdr{subscribe: answer{lines: []string{ack}, busy: true}, get: statuses("working")}
	if word, err := run(t, h, 300*time.Millisecond); word != "" || err != nil {
		t.Errorf("Wait = %q, %v; want the timeout", word, err)
	}
}

// A silent stream times out at the deadline: no word and no error, so the caller exits 3, not 2.
func TestWaitSilentStreamTimesOut(t *testing.T) {
	h := &fakeHerdr{subscribe: answer{lines: []string{ack}}, get: statuses("working")}
	if word, err := run(t, h, 300*time.Millisecond); word != "" || err != nil {
		t.Errorf("Wait = %q, %v; want the timeout", word, err)
	}
}

// If a failure read as the timeout, the caller would stop where it should poll herdr agent wait.
func TestWaitFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    *fakeHerdr
	}{
		{"no socket", &fakeHerdr{dialErr: errors.New("dial unix: no such file"), get: statuses("working")}},
		{"herdr closes the connection before it answers", &fakeHerdr{subscribe: answer{eof: true}, get: statuses("working")}},
		{"the stream ends", &fakeHerdr{subscribe: answer{lines: []string{ack, otherIdle}, eof: true}, get: statuses("working")}},
		{"a refused subscription", &fakeHerdr{subscribe: answer{lines: []string{
			`{"id": "swarm-wait", "error": {"code": "invalid_request", "message": "invalid request"}}`,
		}}, get: statuses("working")}},
		{"an answer that is not JSON", &fakeHerdr{subscribe: answer{lines: []string{"not json"}}, get: statuses("working")}},
		{"agent.get with no status", &fakeHerdr{subscribe: answer{lines: []string{ack}}, get: func(int) answer {
			return answer{lines: []string{`{"id": "swarm-get", "result": {"agent": {}}}`}}
		}}},
	} {
		if word, err := run(t, tc.h, testDeadline); word != "" || err == nil {
			t.Errorf("%s: Wait = %q, %v; want an error", tc.name, word, err)
		}
	}
}

// If paneEvent took another pane's event, a line that is no event, or an event name that is not a
// string, the wait would end on the wrong pane's state or fail on a keepalive.
func TestPaneEvent(t *testing.T) {
	for _, tc := range []struct {
		line string
		ev   event
		ok   bool
	}{
		{ownBlocked, event{status: Blocked}, true},
		{ownClosed, event{gone: true}, true},
		{ownExited, event{gone: true}, true},
		{`{"event": "pane_exited", "data": {"pane_id": "w:7"}}`, event{gone: true}, true},
		{`{"event": "pane.agent_status_changed", "data": {"pane_id": "w:7", "agent_status": 5}}`, event{}, true},
		{otherIdle, event{}, false},
		{busyLine, event{}, false},
		{"", event{}, false},
		{"not json", event{}, false},
		{"[]", event{}, false},
		{`{"event": "keepalive"}`, event{}, false},
		{`{"id": "late", "result": {}}`, event{}, false},
		{`{"event": ["pane_closed"], "data": {"pane_id": "w:7"}}`, event{}, false},
		{`{"event": "pane.focused", "data": {"pane_id": "w:7"}}`, event{}, false},
	} {
		if ev, ok := paneEvent([]byte(tc.line), pane); ev != tc.ev || ok != tc.ok {
			t.Errorf("paneEvent(%q) = %+v, %v; want %+v, %v", tc.line, ev, ok, tc.ev, tc.ok)
		}
	}
}

// If MillisLeft gave 0 past the deadline, the caller's herdr agent wait --timeout 0 would wait with
// no bound; if it rounded up, the poll would outlast the step.
func TestMillisLeft(t *testing.T) {
	if got := MillisLeft(time.Now().Add(-time.Second)); got != 1 {
		t.Errorf("MillisLeft past the deadline = %d; want 1", got)
	}
	if got := MillisLeft(time.Now().Add(10 * time.Second)); got < 9000 || got >= 10000 {
		t.Errorf("MillisLeft 10 s ahead = %d; want under 10000 and near it", got)
	}
}
