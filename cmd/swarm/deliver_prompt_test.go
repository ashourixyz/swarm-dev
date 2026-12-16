package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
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

// deliverPromptRun runs the entry with h, a claude that prints listing (failing when it is ""), and
// frame f, and gives its exit, stdout and stderr.
func deliverPromptRun(h *deliverPromptHerdr, f frame, listing string, args ...string) (int, string, string) {
	var out, errs bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}, frame: f}
	d := deliverPromptDeps{agents: h, nap: func(float64) error { return nil }, claude: func() ([]byte, error) {
		if listing == "" {
			return nil, errors.New("claude failed")
		}
		return []byte(listing), nil
	}}
	return deliverPrompt(c, d), out.String(), errs.String()
}

// If the entry read its arguments otherwise, sent another text than $(cat) gives or with another wait
// than the frame's PROMPT_TIMEOUT_MS, sent a prompt file it could not read, let the once form wait, or
// lost the die line (stderr and the die file), a row goes red.
func TestDeliverPromptEntry(t *testing.T) {
	dir := t.TempDir()
	file, die := filepath.Join(dir, "brief.md"), filepath.Join(dir, "die")
	if err := os.WriteFile(file, []byte("Build it.\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := frame{dieFile: die, env: map[string]string{frameEnvPromptTimeoutMs: "15000"}}
	working := iface.HerdrCall{Stdout: `{"result":{"agent":{"agent_status":"working"}}}`}
	down := iface.HerdrCall{Stderr: "connection refused", Exit: 1, Err: errors.New("exit status 1")}
	for _, c := range []struct {
		name  string
		reply iface.HerdrCall
		args  []string
		code  int
		sends string
		die   string
	}{
		{"a brief taken", working, []string{"a", file, "w:1", "", "", "3", "0", "3"}, 0, "w:1|Build it.|15s", ""},
		{"once sends with no wait", iface.HerdrCall{}, []string{"a", file, "w:1", "once", "", "3", "0", "3"}, 0, "w:1|Build it.|0s", ""},
		{"once on a failed herdr", down, []string{"a", file, "w:1", "once", "", "3", "0", "3"}, 1, "w:1|Build it.|0s",
			"a: herdr could not send it the prompt; see herdr agent read a"},
		{"a refusal", iface.HerdrCall{Stderr: `{"error":{"code":"agent_blocked"}}`, Exit: 1, Err: errors.New("x")}, []string{"a", file, "w:1", "", "", "3", "0", "3"}, 1,
			"w:1|Build it.|15s", "a: " + prompt.HerdrBlockedUnsent + "; answer it, see herdr agent read a"},
		{"a missing file", working, []string{"a", file + ".none", "w:1", "", "", "3", "0", "3"}, 1, "", "_deliver-prompt: reading the prompt: "},
		{"seven arguments", working, []string{"a", file, "w:1", "", "", "3", "0"}, exitUsage, "", "_deliver-prompt takes "},
		{"reads that are no number", working, []string{"a", file, "w:1", "", "", "x", "0", "3"}, exitUsage, "", "_deliver-prompt: the prompt timeout 15000, reads x"},
	} {
		_ = os.Remove(die)
		h := &deliverPromptHerdr{reply: c.reply}
		code, out, errs := deliverPromptRun(h, f, "[]", c.args...)
		written, _ := os.ReadFile(die)
		if code != c.code || out != "" || strings.Join(h.sends, "\n") != c.sends || !strings.HasPrefix(string(written), c.die) ||
			c.die != "" && !strings.HasPrefix(errs, "swarm: "+c.die) {
			t.Errorf("%s: _deliver-prompt = %d %q, sent %q, stderr %q, die file %q; want %d, sent %q, die %q",
				c.name, code, out, h.sends, errs, written, c.code, c.sends, c.die)
		}
	}
}

// The session read, deliver_baseline's: if an agent's claude line, Claude Code's idle (or anything
// else, or a failed listing), its log's size, or the prompt file's first non-blank line for an empty
// <line> stopped deciding whether the brief goes again, a row goes red. Each brief herdr times out
// on, to an agent herdr reads idle throughout.
func TestDeliverPromptSession(t *testing.T) {
	agents, projects, log := tookProject(t, "0123456789\n")
	file := filepath.Join(t.TempDir(), "tell.md")
	if err := os.WriteFile(file, []byte("\n  \nRerun the flaky test\nmore\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := frame{agentsLog: agents, claudeProjects: projects, env: map[string]string{frameEnvPromptTimeoutMs: "5000"}}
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
		code, _, errs := deliverPromptRun(h, f, c.listing, "a", file, "w:1", "", c.line, "1", "0", "3")
		if len(h.sends) != c.sends || strings.Contains(errs, "warning: a: herdr sent it the brief once") != c.warned {
			t.Errorf("%s: _deliver-prompt = %d, sent %d, stderr %q; want %d sent, warned %v", c.name, code, len(h.sends), errs, c.sends, c.warned)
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
