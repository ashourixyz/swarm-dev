---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [lead-session-go, upg-runner-ctx, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: lead-session-go: ListAgents in internal/adapter/herdr/agents.go, whose start AgentsFrom shares. upg-runner-ctx: the Runner fields and per-method contexts that agents.go's methods follow.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/hookherdr.go, internal/adapter/herdr/herdr.go:Agents, internal/adapter/herdr/agents_test.go:AgentsFrom cases]
estimate_lines: 100
easy: true
---

# The herdr adapter lists agents from the herdr the hooks name, under a bound, with no caller yet

Needs lead-session-go: the herdr adapter's bounded agent list, whose start AgentsFrom shares. It merged as Runner.Agents in internal/adapter/herdr/herdr.go:58-69, with its tests in agents_test.go; there is no ListAgents and no agents.go. upg-runner-ctx (merged): herdr.Runner's Group, Ctx, Pgid and Grace fields (herdr.go:17-32) and herdrStop, which each run applies. Adapter only, with no caller: hook-stop-switch uses it. lead-stop's bash ran the herdr HERDR_BIN_PATH names, else herdr on PATH, but the Go `_lead-stop` (#1601) runs Runner.Agents, which runs `herdr` from PATH (cmd/swarm/lead_stop.go:295-307), a difference hooks/lead-stop.sh:47-49 and lead_stop.go:112-114 name until the adapter catches up. New interface in its own file, internal/iface/hookherdr.go, so iface.AgentRunner stays as it is. AgentsFrom(program, bound) runs `<program> agent list` and gives its stdout. It and Agents share one start in herdr.go, which takes the program, so the list call is made in one place and keeps herdrStop's fields. The program is a variable, so that start line ends with `// no-timeout: <reason>`: the program is HERDR_BIN_PATH's herdr and the context on the line bounds it. agent-state needs no detached start here: its wrapper starts herdr itself (hooks/agent-state.sh:50).

**Done when:**
- (1) Adapter tests with a stub herdr at a path not on PATH: AgentsFrom runs the stub with `agent list`, gives its stdout and cuts one that sleeps past the bound; Agents still runs herdr from PATH with its argv and bound unchanged, and agents_test.go's cases pass. (2) On a worktree copy without .git, the tests go red with AgentsFrom's bound dropped and with AgentsFrom running herdr from PATH; the PR quotes the FAIL lines. (3) go test -v ./internal/layers/ passes, the no-timeout line with its reason; gofmt -l . prints nothing; go vet ./... and go test ./... pass.
