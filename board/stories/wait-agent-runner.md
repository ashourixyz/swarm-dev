---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [runner-calls-go, readers-exit]
needs: runner-calls-go: the per-file interface layout.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/waits.go, internal/adapter/herdr/waits.go, internal/adapter/herdr/waits_test.go]
estimate_lines: 170
easy: false
---

# The agent runner waits on an agent, sends keys to a pane and reads a pane's process info, each under a bound it is given

Reuses runner-calls-go's one-interface-a-file layout, so no line of iface.go's AgentRunner changes. Adapter only: nothing calls it until wait-agent-stall-wire and wait-agent-switch. No planned story adds these herdr calls (panes-runner-methods leaves process-info in bash, passed in). New internal/iface/waits.go: interface Waits with AgentWait(pane, timeoutMs, bound) (`herdr agent wait <pane> --timeout <ms>`: stdout, stderr and exit apart, since timed_out reads stderr for "timeout"), SendKeys(pane, keys, bound) (`herdr pane send-keys <pane> <keys>`) and ProcessInfo(pane, bound) (`herdr pane process-info --pane <pane>`: stdout). On herdr.Runner in internal/adapter/herdr/waits.go. Each method takes its bound from the caller and makes the context.WithTimeout itself, in the function that starts herdr, as panes-runner-methods' ReadPane(pane, bound) does, so internal/layers' deadline check passes with no no-timeout line. A bound that is not positive is refused. The callers pass wait-agent-call-bounds' values.

**Done when:**
- (1) Adapter tests with a stub herdr on PATH: each method's argv exactly as the bash passes it; AgentWait keeps stdout and stderr apart with its exit; each method is cut at its bound by a stub that sleeps past it, and says it was cut; a zero bound is refused. (2) On a worktree copy without .git, those tests go red with the WithTimeout dropped from one method and with AgentWait's stderr discarded; the PR quotes the FAIL lines. (3) internal/layers' process-start and deadline checks, go vet ./... and go test ./... pass.
