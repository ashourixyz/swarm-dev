---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/panes.go, internal/iface/shells.go, internal/iface/starts.go, internal/adapter/herdr/panes.go, internal/adapter/herdr/shells.go, internal/adapter/herdr/starts.go, internal/adapter/herdr/runner_calls_test.go]
estimate_lines: 270
easy: false
---

# The agent runner opens panes, runs a shell line, starts an agent and reports its resume command

No deps in this epic. Adapter only: nothing calls it yet; next-pane-go, clean-env-go, resume-starts-go and start-agent-go do. Each interface in its own file, so no story edits iface.AgentRunner but start-agent-go, which embeds them. internal/iface/panes.go: Panes (TabCreate, PaneSplit, PaneRename, TabRename, TabClose, PaneClose). internal/iface/shells.go: Shells (PaneRun, PaneWaitOutput with its --timeout). internal/iface/starts.go: Starts (AgentStart with kind, pane, --timeout and the agent's args; ReportAgent with source, agent, state, seq, session and argv). Implemented on herdr.Runner in internal/adapter/herdr/panes.go, shells.go and starts.go, each start under context.WithTimeout made in the function: wait-output and agent start get their --timeout plus a fixed margin; the rest a short fixed bound (LEAD_AGENTS_HERDR_WAIT, 5 s, where bash has `within`). Each returns herdr's stdout, its stderr text and exit apart, so callers keep bash's messages. tab create and pane split return the new pane id as bash's json reads it.

**Done when:**
- (1) Adapter tests with a stub herdr on PATH: each method's argv exactly as bash passes it (bin/lib/agents.sh:356-364, :555-558, :785-787, :806), the pane id read from tab create's and pane split's JSON, and stderr kept on a failure. (2) A test fails when wait-output's or agent start's bound is not past the --timeout it passes, and one when a stub that sleeps past a fixed bound is not cut. (3) On a worktree copy without .git, those tests go red with the margin dropped and with stderr discarded; the PR quotes the FAIL lines. (4) internal/layers' process-start and deadline checks pass.
