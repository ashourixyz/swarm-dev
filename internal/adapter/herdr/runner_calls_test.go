package herdr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// runnerCallsStub puts a herdr first on PATH that writes each argument on a line of its own to the
// file it gives, then runs script.
func runnerCallsStub(t *testing.T, script string) string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "args")
	stub(t, "herdr", `printf '%s\n' "$@" > '`+log+"'\n"+script)
	return log
}

// runnerCallsCase is one method of Panes, Shells or Starts, the argv bash passes herdr for it, and
// whether its bound is the fixed panesWait.
type runnerCallsCase struct {
	name  string
	call  func(Runner) iface.HerdrCall
	argv  []string
	fixed bool
}

func runnerCallsCases() []runnerCallsCase {
	return []runnerCallsCase{
		{"TabCreate", func(r Runner) iface.HerdrCall { _, c := r.TabCreate("w1", "/a b", "agents-2"); return c },
			[]string{"tab", "create", "--workspace", "w1", "--cwd", "/a b", "--label", "agents-2", "--no-focus"}, true},
		{"PaneSplit", func(r Runner) iface.HerdrCall { _, c := r.PaneSplit("w1-1", "down", "/a b"); return c },
			[]string{"pane", "split", "w1-1", "--direction", "down", "--cwd", "/a b", "--no-focus"}, true},
		{"PaneRename", func(r Runner) iface.HerdrCall { return r.PaneRename("w1-2", "build-x") },
			[]string{"pane", "rename", "w1-2", "build-x"}, true},
		{"TabRename", func(r Runner) iface.HerdrCall { return r.TabRename("t3", "lead-agents") },
			[]string{"tab", "rename", "t3", "lead-agents"}, true},
		{"TabClose", func(r Runner) iface.HerdrCall { return r.TabClose("t3") },
			[]string{"tab", "close", "t3"}, true},
		{"PaneRun", func(r Runner) iface.HerdrCall {
			return r.PaneRun("w1-2", `exec /usr/bin/env -i HERDR_ENV=1 HOME="$HOME" /bin/bash /x/launch.1`)
		}, []string{"pane", "run", "w1-2", `exec /usr/bin/env -i HERDR_ENV=1 HOME="$HOME" /bin/bash /x/launch.1`}, true},
		{"PaneWaitOutput", func(r Runner) iface.HerdrCall { return r.PaneWaitOutput("w1-2", "SWARM_ENV_READY 9.1", time.Minute) },
			[]string{"pane", "wait-output", "w1-2", "--match", "SWARM_ENV_READY 9.1", "--timeout", "60000"}, false},
		{"AgentStart", func(r Runner) iface.HerdrCall {
			return r.AgentStart(iface.AgentStartArgs{Name: "build-x", Kind: "claude", Pane: "w1-2", Timeout: time.Minute,
				Args: []string{"--session-id", "s-1", "--model", "opus"}})
		}, []string{"agent", "start", "build-x", "--kind", "claude", "--pane", "w1-2", "--timeout", "60000", "--",
			"--session-id", "s-1", "--model", "opus"}, false},
		{"ReportAgent", func(r Runner) iface.HerdrCall {
			return r.ReportAgent("w1-2", iface.AgentReport{Source: "swarm", Agent: "claude", State: "idle",
				Seq: 1765000000123456789, Session: "s-1", Argv: []string{"/x/resume", "claude", "--model", "opus"}})
		}, []string{"pane", "report-agent", "w1-2", "--source", "swarm", "--agent", "claude", "--state", "idle",
			"--seq", "1765000000123456789", "--agent-session-id", "s-1", "--", "/x/resume", "claude", "--model", "opus"}, true},
	}
}

// If a method changed herdr's arguments from bash's (bin/lib/agents.sh's next_pane, clean_env and
// start_agent), herdr would refuse it or do something else.
func TestRunnerCallsArgv(t *testing.T) {
	for _, c := range runnerCallsCases() {
		t.Run(c.name, func(t *testing.T) {
			log := runnerCallsStub(t, "exit 0")
			got := c.call(Runner{})
			if got.Err != nil || got.Exit != 0 {
				t.Fatalf("%s() = %+v; want exit 0 and no error", c.name, got)
			}
			argv, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			if want := strings.Join(c.argv, "\n") + "\n"; string(argv) != want {
				t.Errorf("%s ran herdr with\n%s\nwant\n%s", c.name, argv, want)
			}
		})
	}
}

// If a method dropped stderr, or mixed it into stdout, a caller could not quote herdr's reason in
// bash's die line, or read a code such as pane_not_found.
func TestRunnerCallsKeepStderrOnFailure(t *testing.T) {
	for _, c := range runnerCallsCases() {
		t.Run(c.name, func(t *testing.T) {
			runnerCallsStub(t, `echo out; echo pane_not_found >&2; exit 3`)
			got := c.call(Runner{})
			if got.Stdout != "out\n" || got.Stderr != "pane_not_found\n" || got.Exit != 3 || got.Err == nil {
				t.Errorf("%s() = %+v; want out on stdout, pane_not_found on stderr, exit 3 and an error", c.name, got)
			}
		})
	}
}

// If TabCreate or PaneSplit read the pane id from another key than next_pane's json does, a new pane
// would be lost; on a failure or JSON without that key, bash's pane is empty, and so is theirs.
func TestRunnerCallsPaneID(t *testing.T) {
	runnerCallsStub(t, `echo '{"result":{"root_pane":{"pane_id":"w1-5"},"pane":{"pane_id":"wrong"}}}'`)
	if pane, c := (Runner{}).TabCreate("w1", "/c", "l"); pane != "w1-5" || c.Err != nil {
		t.Errorf("TabCreate() = %q, %+v; want w1-5 and no error", pane, c)
	}
	runnerCallsStub(t, `echo '{"result":{"pane":{"pane_id":"w1-6"},"root_pane":{"pane_id":"wrong"}}}'`)
	if pane, c := (Runner{}).PaneSplit("w1-5", "right", "/c"); pane != "w1-6" || c.Err != nil {
		t.Errorf("PaneSplit() = %q, %+v; want w1-6 and no error", pane, c)
	}
	runnerCallsStub(t, `echo '{"result":{}}'`)
	if pane, _ := (Runner{}).TabCreate("w1", "/c", "l"); pane != "" {
		t.Errorf("TabCreate() on JSON with no pane id = %q; want empty", pane)
	}
	runnerCallsStub(t, `echo '{"result":{"pane":{"pane_id":"w1-7"}}}'; exit 1`)
	if pane, c := (Runner{}).PaneSplit("w1-5", "right", "/c"); pane != "" || c.Err == nil {
		t.Errorf("PaneSplit() on a failed herdr = %q, %+v; want empty and an error", pane, c)
	}
}

// If wait-output's or agent start's bound were not past the --timeout it passes herdr, a herdr still
// inside its own timeout would be killed, and the caller would lose herdr's own error.
func TestRunnerCallsBoundPastTimeout(t *testing.T) {
	timeout := 200 * time.Millisecond
	calls := map[string]func() iface.HerdrCall{
		"PaneWaitOutput": func() iface.HerdrCall { return Runner{}.PaneWaitOutput("w1-2", "m", timeout) },
		"AgentStart": func() iface.HerdrCall {
			return Runner{}.AgentStart(iface.AgentStartArgs{Name: "a", Kind: "claude", Pane: "w1-2", Timeout: timeout})
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			runnerCallsStub(t, `sleep 1; echo done`)
			if got := call(); got.Err != nil || got.Stdout != "done\n" {
				t.Errorf("%s() with a %s --timeout on a herdr that took 1 s = %+v; want done and no error", name, timeout, got)
			}
		})
	}
}

// If a method with no --timeout of its own ran herdr without its fixed bound, a hung herdr would hang
// next_pane or start_agent.
func TestRunnerCallsCutAtFixedBound(t *testing.T) {
	old := panesWait
	panesWait = cutBound
	t.Cleanup(func() { panesWait = old })
	for _, c := range runnerCallsCases() {
		if !c.fixed {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			runnerCallsStub(t, "echo early; exec sleep "+sleepSecs)
			timed(t, c.name, func() {
				got := c.call(Runner{})
				if !errors.Is(got.Err, context.DeadlineExceeded) || got.Stdout != "" || got.Exit != -1 {
					t.Errorf("%s() past its bound = %+v; want nothing, exit -1 and a cut", c.name, got)
				}
			})
		})
	}
}
