package herdr

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// If AgentPrompt or AgentGet changed herdr's arguments from bash's (prompt_once, deliver_prompt's once
// form and agent_info in bin/lib/agents.sh), herdr would refuse them or do something else.
func TestPromptsArgv(t *testing.T) {
	cases := map[string]struct {
		call func() iface.HerdrCall
		argv []string
	}{
		"wait": {func() iface.HerdrCall { return Runner{}.AgentPrompt("w1-2", "do it\nnow", time.Minute) },
			[]string{"agent", "prompt", "w1-2", "do it", "now", "--wait", "--until", "working", "--until", "blocked", "--timeout", "60000"}},
		"once": {func() iface.HerdrCall { return Runner{}.AgentPrompt("w1-2", "/goal x", 0) },
			[]string{"agent", "prompt", "w1-2", "/goal x"}},
		"get": {func() iface.HerdrCall { return Runner{}.AgentGet("build-x") }, []string{"agent", "get", "build-x"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			log := runnerCallsStub(t, "exit 0")
			got := c.call()
			if got.Err != nil || got.Exit != 0 {
				t.Fatalf("%s = %+v; want exit 0 and no error", name, got)
			}
			argv, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			if want := strings.Join(c.argv, "\n") + "\n"; string(argv) != want {
				t.Errorf("%s ran herdr with\n%s\nwant\n%s", name, argv, want)
			}
		})
	}
}

// If the waiting prompt's bound were not past the --timeout it passes herdr, a herdr still inside its
// own timeout would be killed, and prompt_once would read no reply where herdr had one.
func TestPromptsBoundPastTimeout(t *testing.T) {
	runnerCallsStub(t, `sleep 1; echo done`)
	timeout := 200 * time.Millisecond
	if got := (Runner{}).AgentPrompt("w1-2", "x", timeout); got.Err != nil || got.Stdout != "done\n" {
		t.Errorf("AgentPrompt() with a %s --timeout on a herdr that took 1 s = %+v; want done and no error", timeout, got)
	}
}

// If the once form or AgentGet ran herdr without its fixed bound, a hung herdr would hang
// deliver_prompt or each of prompt_settle's reads.
func TestPromptsCutAtFixedBound(t *testing.T) {
	old := panesWait
	panesWait = cutBound
	t.Cleanup(func() { panesWait = old })
	calls := map[string]func() iface.HerdrCall{
		"once": func() iface.HerdrCall { return Runner{}.AgentPrompt("w1-2", "x", 0) },
		"get":  func() iface.HerdrCall { return Runner{}.AgentGet("w1-2") },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			runnerCallsStub(t, "echo early; exec sleep "+sleepSecs)
			timed(t, name, func() {
				if got := call(); !errors.Is(got.Err, context.DeadlineExceeded) || got.Stdout != "" || got.Exit != -1 {
					t.Errorf("%s past its bound = %+v; want nothing, exit -1 and a cut", name, got)
				}
			})
		})
	}
}
