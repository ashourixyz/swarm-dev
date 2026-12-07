---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [runner-calls-go, wait-agent-runner, lead-session-go, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: runner-calls-go: the Panes, Shells and Starts methods this changes. wait-agent-runner: the Waits methods this changes. lead-session-go: ListAgents, which this changes.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/adapter/herdr/herdr.go:Runner, internal/adapter/herdr/panes.go:each method's context, internal/adapter/herdr/shells.go:each method's context, internal/adapter/herdr/starts.go:each method's context, internal/adapter/herdr/waits.go:each method's context, internal/adapter/herdr/agents.go:each method's context, internal/adapter/herdr/runner_stop_test.go]
estimate_lines: 220
easy: false
---

# The herdr runner can take a stop context and a process group, so a stopped upgrade ends its herdr calls

Needs runner-calls-go (Panes, Shells and Starts on herdr.Runner), wait-agent-runner (Waits: AgentWait, SendKeys, ProcessInfo) and lead-session-go (ListAgents), whose methods this changes. Adapter only: nothing sets the new fields until upg-wire. Today every herdr.Runner method makes its context from context.Background (internal/adapter/herdr/herdr.go:22,34), so a caller's stop cannot reach a call in flight. herdr.Runner gains three fields, each off at its zero value, so every caller that sets none behaves as now: Stop, a context each method derives its own context.WithTimeout from in place of context.Background, so the method's bound still holds and a cancelled Stop ends the call; Group, a process group id each start joins (Setpgid with that Pgid, so the upgrade's guard group holds every call); and Grace, which sends a call TERM when its context ends and KILL after Grace (cmd.Cancel and cmd.WaitDelay), as upgrade_end_group gives a call UPGRADE_KILL_SECONDS. No argv and no bound changes, so no method's rules are copied. Every method on herdr.Runner uses the fields, those in herdr.go included.

**Done when:**
- (1) Adapter tests with a stub herdr on PATH that sleeps and logs the signals it gets: with Stop cancelled mid-call, each method returns within Grace plus 1 s, and the stub logged TERM; a stub that ignores TERM is KILLed after Grace; with Group set, the stub's process group is that group; with no field set, each method's argv, bound and KILL at its bound are as before. (2) On a worktree copy without .git, the Stop case goes red with one method back on context.Background, and the Group case with the Setpgid dropped; the PR quotes the FAIL lines. (3) internal/layers' process-start and deadline checks, go vet ./... and go test ./... pass.
