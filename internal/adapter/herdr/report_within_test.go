package herdr

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// reportWithinRep is herdr_idle's report: swarm, claude, idle, its pane read's time in ns, the
// session and the resume command read from its .argv file.
var reportWithinRep = iface.AgentReport{Source: "swarm", Agent: "claude", State: "idle", Seq: 1765000000123456789,
	Session: "s-1", Argv: []string{"/x/resume dir/resume", "claude", "--model", "opus"}}

// reportWithinArgv is the argv herdr_idle passes herdr (bin/lib/agents.sh:2355-2356) for
// reportWithinRep on w1-2, one argument to a line as runnerCallsStub logs it.
const reportWithinArgv = "pane\nreport-agent\nw1-2\n--source\nswarm\n--agent\nclaude\n--state\nidle\n" +
	"--seq\n1765000000123456789\n--agent-session-id\ns-1\n--\n/x/resume dir/resume\nclaude\n--model\nopus\n"

// reportWithinCheckArgv fails the test unless the stub herdr logged reportWithinArgv.
func reportWithinCheckArgv(t *testing.T, what, log string) {
	t.Helper()
	argv, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if string(argv) != reportWithinArgv {
		t.Errorf("%s ran herdr with\n%s\nwant\n%s", what, argv, reportWithinArgv)
	}
}

// reportWithinBounds runs call on a herdr that takes 2 s: a 1 s bound must cut it, and a 3 s one
// must not.
func reportWithinBounds(t *testing.T, what string, call func(time.Duration) iface.HerdrCall) {
	t.Helper()
	runnerCallsStub(t, "sleep 2; echo done")
	if got := call(time.Second); !errors.Is(got.Err, context.DeadlineExceeded) || got.Exit != -1 {
		t.Errorf("%s with a 1 s bound on a herdr that took 2 s = %+v; want a cut and exit -1", what, got)
	}
	if got := call(3 * time.Second); got.Err != nil || got.Stdout != "done\n" {
		t.Errorf("%s with a 3 s bound on a herdr that took 2 s = %+v; want done and no error", what, got)
	}
}

// If ReportAgentWithin changed herdr_idle's arguments, herdr would refuse the report or record
// another command to resume the agent.
func TestReportWithinArgv(t *testing.T) {
	log := runnerCallsStub(t, "exit 0")
	if got := (Runner{}).ReportAgentWithin(runBound, "w1-2", reportWithinRep); got.Err != nil || got.Exit != 0 {
		t.Fatalf("ReportAgentWithin() = %+v; want exit 0 and no error", got)
	}
	reportWithinCheckArgv(t, "ReportAgentWithin", log)
}

// If ReportAgentWithin ignored its bound, tell's report would be cut at another bound than
// TELL_HERDR_WAIT's: a herdr inside the bound would be cut, or one past it would hold the tell.
func TestReportWithinBound(t *testing.T) {
	reportWithinBounds(t, "ReportAgentWithin", func(bound time.Duration) iface.HerdrCall {
		return Runner{}.ReportAgentWithin(bound, "w1-2", reportWithinRep)
	})
}

// If ReportAgent did not report through ReportAgentWithin at panesWait, start_agent's report would
// run another argv, or be cut at another bound than LEAD_AGENTS_HERDR_WAIT's 5 s.
func TestReportWithinReportAgentAtPanesWait(t *testing.T) {
	if panesWait != 5*time.Second {
		t.Fatalf("panesWait = %s; want LEAD_AGENTS_HERDR_WAIT's 5s", panesWait)
	}
	log := runnerCallsStub(t, "exit 0")
	if got := (Runner{}).ReportAgent("w1-2", reportWithinRep); got.Err != nil || got.Exit != 0 {
		t.Fatalf("ReportAgent() = %+v; want exit 0 and no error", got)
	}
	reportWithinCheckArgv(t, "ReportAgent", log)
	old := panesWait
	t.Cleanup(func() { panesWait = old })
	reportWithinBounds(t, "ReportAgent", func(bound time.Duration) iface.HerdrCall {
		panesWait = bound
		return Runner{}.ReportAgent("w1-2", reportWithinRep)
	})
}

// If ReportAgent built its argv and ran herdr itself, as it did before ReportAgentWithin, the tests
// above could not tell, yet the argv would live in two places and could drift apart. starts.go's
// ReportAgent must call ReportAgentWithin and never panesRun.
func TestReportWithinReportAgentDelegates(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "starts.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]bool{}
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv != nil && fn.Name.Name == "ReportAgent" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					switch f := c.Fun.(type) {
					case *ast.Ident:
						calls[f.Name] = true
					case *ast.SelectorExpr:
						calls[f.Sel.Name] = true
					}
				}
				return true
			})
		}
	}
	if !calls["ReportAgentWithin"] || calls["panesRun"] {
		t.Errorf("starts.go's ReportAgent calls %v; want ReportAgentWithin and no panesRun", calls)
	}
}
