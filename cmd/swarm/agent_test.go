package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// agentTestRun runs entry run over args, keeping no die line, and gives its exit code and stderr.
func agentTestRun(run func(*call) int, args ...string) (int, string) {
	var stdout, stderr bytes.Buffer
	c := &call{args: args, stdout: &stdout, stderr: &stderr, store: store.Files{}}
	return run(c), stderr.String()
}

// _start-agent takes 9 to 12 arguments and refuses any other count with exitUsage, starting nothing.
func TestAgentStartUsage(t *testing.T) {
	for _, n := range []int{0, 8, 13} {
		code, stderr := agentTestRun(func(c *call) int { return agentStartCmd(c, nil) }, make([]string, n)...)
		if code != exitUsage || !strings.HasPrefix(stderr, "swarm: "+agentUsage) {
			t.Errorf("%d arguments: exit %d, stderr %q; want %d and the usage line", n, code, stderr, exitUsage)
		}
	}
}

// `swarm.sh agent` outside a herdr pane dies with require_herdr's line, starting nothing.
func TestAgentOutsideHerdr(t *testing.T) {
	t.Setenv("HERDR_ENV", "")
	code, stderr := agentTestRun(func(c *call) int { return agentCmd(c, nil) }, "t", "s")
	if code != 1 || stderr != "swarm: not running inside a herdr pane (HERDR_ENV != 1)\n" {
		t.Errorf("exit %d, stderr %q; want 1 and require_herdr's line", code, stderr)
	}
}

// A session id is a lower-case version 4 UUID, or the test pin when it is one; a pin of any other form
// is refused, so no session id names a file outside RESUME_DIR.
func TestAgentSession(t *testing.T) {
	got, err := agentSession(nil)
	if err != nil || !agentUUIDRE.MatchString(got) || got[14] != '4' || !strings.ContainsRune("89ab", rune(got[19])) {
		t.Errorf("minted %q (%v), want a version 4 UUID", got, err)
	}
	pin := "00000000-0000-4000-8000-000000000001"
	if got, err := agentSession([]string{agentPinVar + "=" + pin}); err != nil || got != pin {
		t.Errorf("pinned %q (%v), want %q", got, err, pin)
	}
	if _, err := agentSession([]string{agentPinVar + "=../x"}); err == nil {
		t.Error("a pin that is no UUID was taken")
	}
}
