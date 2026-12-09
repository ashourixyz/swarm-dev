package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// herdrEventsHerdr answers the subscription with ack, and every agent.get with get. A nil dial error
// dials.
type herdrEventsHerdr struct {
	iface.AgentRunner
	dialErr error
	ack     string
	get     string
}

func (h herdrEventsHerdr) Events(string, time.Time) (iface.EventStream, error) {
	if h.dialErr != nil {
		return nil, h.dialErr
	}
	return &herdrEventsConn{h: h}, nil
}

// herdrEventsConn sends its one answer line, then nothing, so a later read times out at its deadline.
type herdrEventsConn struct {
	h    herdrEventsHerdr
	line string
}

func (c *herdrEventsConn) Send(line []byte, _ time.Time) error {
	c.line = c.h.ack
	if strings.Contains(string(line), `"agent.get"`) {
		c.line = c.h.get
	}
	return nil
}

func (c *herdrEventsConn) ReadLine(deadline time.Time) ([]byte, error) {
	if c.line == "" {
		time.Sleep(time.Until(deadline))
		return nil, fmt.Errorf("read: %w", os.ErrDeadlineExceeded)
	}
	line := c.line
	c.line = ""
	if line == "eof" {
		return nil, io.EOF
	}
	return []byte(line), nil
}

func (c *herdrEventsConn) Close() error { return nil }

func herdrEventsRun(runner iface.AgentRunner, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	return herdrEventsCmd(c, runner), out.String(), errs.String()
}

const (
	herdrEventsAck     = `{"id": "swarm-wait", "result": {"type": "subscription_started"}}`
	herdrEventsBlocked = `{"id": "swarm-get", "result": {"agent": {"agent_status": "blocked"}}}`
	herdrEventsWorking = `{"id": "swarm-get", "result": {"agent": {"agent_status": "working"}}}`
)

// bash's herdr_step reads only these, as the numbers 2 and 3, so the test writes them out: if the
// entry swapped them, a failed stream would end the step as a timeout and never poll herdr agent
// wait; if it printed nothing on 2, the poll would wait the whole step, not what is left of it.
func TestHerdrEventsExitCodes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		herdr  herdrEventsHerdr
		code   int
		stdout string // "<ms>" for a number of milliseconds under the timeout
	}{
		{"the agent is blocked", herdrEventsHerdr{ack: herdrEventsAck, get: herdrEventsBlocked}, 0, "blocked\n"},
		{"the timeout", herdrEventsHerdr{ack: herdrEventsAck, get: herdrEventsWorking}, 3, ""},
		{"no socket", herdrEventsHerdr{dialErr: errors.New("no socket")}, 2, "<ms>"},
		{"the stream closes at once", herdrEventsHerdr{ack: "eof"}, 2, "<ms>"},
	} {
		code, out, errs := herdrEventsRun(tc.herdr, "/fake/h.sock", "w:7", "300")
		if tc.stdout == "<ms>" {
			ms, err := strconv.Atoi(strings.TrimSuffix(out, "\n"))
			if err == nil && ms > 0 && ms <= 300 {
				out = "<ms>"
			}
		}
		if code != tc.code || out != tc.stdout || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.stdout)
		}
	}
}

// A wrong number of arguments, or a timeout that is no number, stops in one line with exitUsage and
// dials nothing.
func TestHerdrEventsUsage(t *testing.T) {
	dial := herdrEventsHerdr{dialErr: errors.New("dialed")}
	for _, args := range [][]string{{}, {"/s", "w:7"}, {"/s", "w:7", "1", "x"}, {"/s", "w:7", "soon"}} {
		code, out, errs := herdrEventsRun(dial, args...)
		if code != exitUsage || out != "" || strings.Count(errs, "\n") != 1 || !strings.Contains(errs, "_herdr-events") {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want %d, nothing, one line", args, code, out, errs, exitUsage)
		}
	}
}
