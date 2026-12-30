package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prompt"
)

// deliverPromptHerdr answers every prompt with reply, appending onPrompt to log first when set, and
// every agent get idle; it records each prompt's target, text and wait.
type deliverPromptHerdr struct {
	reply         iface.HerdrCall
	log, onPrompt string
	sends         []string
}

func (h *deliverPromptHerdr) AgentPrompt(target, text string, timeout time.Duration) iface.HerdrCall {
	h.sends = append(h.sends, target+"|"+text+"|"+timeout.String())
	if h.onPrompt != "" {
		f, err := os.OpenFile(h.log, os.O_APPEND|os.O_WRONLY, 0)
		if err == nil {
			_, _ = f.WriteString(h.onPrompt)
			_ = f.Close()
		}
	}
	return h.reply
}

func (h *deliverPromptHerdr) AgentGet(string) iface.HerdrCall {
	return iface.HerdrCall{Stdout: `{"result":{"agent":{"agent_status":"idle"}}}`}
}

// deliverPromptRun delivers a with h, a claude that prints listing (failing when it is ""), frame f and
// line, the prompt's line to find in the session's log, and gives its stderr and error.
func deliverPromptRun(h *deliverPromptHerdr, f frame, listing, line string, a prompt.DeliverArgs) (string, error) {
	var errs bytes.Buffer
	c := &call{stderr: &errs, store: store.Files{}, frame: f}
	d := deliverPromptDeps{agents: h, nap: func(float64) error { return nil }, claude: func() ([]byte, error) {
		if listing == "" {
			return nil, errors.New("claude failed")
		}
		return []byte(listing), nil
	}}
	err := prompt.Deliver(deliverPromptWith(c, d, a.Name, line), a)
	return errs.String(), err
}

// If a delivery sent another text or with another wait than it was given, let the once form wait, or lost
// the error its caller dies with, a row goes red.
func TestDeliverPromptSends(t *testing.T) {
	a := prompt.DeliverArgs{Name: "a", Target: "w:1", Text: "Build it.", Timeout: 15 * time.Second, Reads: 3, Backoff: 3}
	working := iface.HerdrCall{Stdout: `{"result":{"agent":{"agent_status":"working"}}}`}
	down := iface.HerdrCall{Stderr: "connection refused", Exit: 1, Err: errors.New("exit status 1")}
	for _, c := range []struct {
		name  string
		reply iface.HerdrCall
		once  bool
		sends string
		die   string
	}{
		{"a brief taken", working, false, "w:1|Build it.|15s", ""},
		{"once sends with no wait", iface.HerdrCall{}, true, "w:1|Build it.|0s", ""},
		{"once on a failed herdr", down, true, "w:1|Build it.|0s", "a: herdr could not send it the prompt; see herdr agent read a"},
		{"a refusal", iface.HerdrCall{Stderr: `{"error":{"code":"agent_blocked"}}`, Exit: 1, Err: errors.New("x")}, false,
			"w:1|Build it.|15s", "a: " + prompt.HerdrBlockedUnsent + "; answer it, see herdr agent read a"},
	} {
		h := &deliverPromptHerdr{reply: c.reply}
		var err error
		if c.once {
			err = prompt.DeliverOnce(h, a.Name, a.Target, a.Text)
		} else {
			_, err = deliverPromptRun(h, frame{}, "[]", a.Text, a)
		}
		if strings.Join(h.sends, "\n") != c.sends || (err != nil) != (c.die != "") || err != nil && !strings.HasPrefix(err.Error(), c.die) {
			t.Errorf("%s: the delivery ended %v, sent %q; want sent %q, die %q", c.name, err, h.sends, c.sends, c.die)
		}
	}
}

// The session read, deliver_baseline's: if an agent's claude line, Claude Code's idle (or anything
// else, or a failed listing), its log's size, or the prompt's first non-blank line stopped deciding whether the brief goes again, a row goes red. Each brief herdr times out
// on, to an agent herdr reads idle throughout.
func TestDeliverPromptSession(t *testing.T) {
	agents, projects, log := tookProject(t, "0123456789\n")
	const text = "\n  \nRerun the flaky test\nmore"
	f := frame{agentsLog: agents, claudeProjects: projects}
	timeout := iface.HerdrCall{Stderr: `{"error":{"code":"timeout"}}`, Exit: 1, Err: errors.New("x")}
	idle, busy := `[{"sessionId":"s1","status":"idle"}]`, `[{"sessionId":"s1","status":"busy"}]`
	took := `{"type":"user","message":{"content":"Rerun the flaky test"}}` + "\n"
	for _, c := range []struct {
		name, listing, onPrompt, line string
		sends                         int
		warned                        bool
	}{
		{"idle before, its log takes the file's first line", idle, took, "", 1, false},
		{"idle before, the line given", idle, `{"type":"user","message":{"content":"other"}}` + "\n", "other", 1, false},
		{"idle before and nothing since: sent again", idle, "", "", 2, false},
		{"busy before, nothing in its log: not sent again", busy, "", "", 1, true},
		{"busy before, its log has it", busy, took, "", 1, false},
		{"a failed listing reads as not idle", "", "", "", 1, true},
	} {
		if err := os.WriteFile(log, []byte("0123456789\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		h := &deliverPromptHerdr{reply: timeout, log: log, onPrompt: c.onPrompt}
		line := c.line
		if line == "" {
			line = prompt.FirstLine([]byte(text))
		}
		errs, err := deliverPromptRun(h, f, c.listing, line, prompt.DeliverArgs{Name: "a", Target: "w:1", Text: text, Timeout: 5 * time.Second, Reads: 1, Backoff: 3})
		if len(h.sends) != c.sends || strings.Contains(errs, "warning: a: herdr sent it the brief once") != c.warned {
			t.Errorf("%s: the delivery ended %v, sent %d, stderr %q; want %d sent, warned %v", c.name, err, len(h.sends), errs, c.sends, c.warned)
		}
	}
	for _, line := range []string{"2026-12-07\tcode\ta\tcodex\tgpt\thigh\t-\n", "2026-12-07\tcode\tb\tclaude\topus\thigh\ts1\n", "2026-12-07\tcode\ta\tclaude\topus\ts1\n"} {
		if err := os.WriteFile(agents, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		c := &call{store: store.Files{}, frame: f}
		if s := deliverPromptSession(c, deliverPromptDeps{claude: func() ([]byte, error) { return []byte(idle), nil }}, "a", "x"); s.On {
			t.Errorf("agents.tsv %q: a session to read, %+v; want none: no 7-field claude line names a", line, s)
		}
	}
}
