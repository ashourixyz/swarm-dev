---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [lead-session-go, upg-runner-ctx, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: lead-session-go: ListAgents in internal/adapter/herdr/agents.go, whose start AgentsFrom shares. upg-runner-ctx: the Runner fields and per-method contexts that agents.go's methods follow.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/hookherdr.go, internal/adapter/herdr/agents.go:ListAgents, internal/adapter/herdr/agents_test.go:AgentsFrom cases]
estimate_lines: 100
easy: true
---

# The herdr adapter lists agents from the herdr the hooks name, under a bound, with no caller yet

Needs lead-session-go: ListAgents in internal/adapter/herdr/agents.go, whose start this shares. upg-runner-ctx: herdr.Runner's Stop, Group and Grace fields and each method's context, which agents.go's methods follow. Adapter only, with no caller: hook-stop-switch uses it. lead-stop runs the herdr HERDR_BIN_PATH names, else herdr on PATH (hooks/lead-stop.sh:128), but ListAgents runs `herdr` from PATH. New interface in its own file, internal/iface/hookherdr.go, so iface.AgentRunner stays as it is. AgentsFrom(program, bound) runs `<program> agent list` and gives its stdout. It and ListAgents share one start in agents.go, which takes the program, so the list call is made in one place. The program is a variable, so that start line ends with `// no-timeout: <reason>`: the program is HERDR_BIN_PATH's herdr and the context on the line bounds it. agent-state needs no detached start here: its wrapper starts herdr itself (hook-state-switch).

**Done when:**
- (1) Adapter tests with a stub herdr at a path not on PATH: AgentsFrom runs the stub with `agent list`, gives its stdout and cuts one that sleeps past the bound; ListAgents still runs herdr from PATH with its argv and bound unchanged. (2) On a worktree copy without .git, the tests go red with AgentsFrom's bound dropped and with AgentsFrom running herdr from PATH; the PR quotes the FAIL lines. (3) go test -v ./internal/layers/ passes, the no-timeout line with its reason; gofmt -l . prints nothing; go vet ./... and go test ./... pass.
