---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [lead-session-go, panes-runner-methods, prq-pr-lines-go, foundation-exit, port-lead-queue-agents]
needs: lead-session-go, panes-runner-methods and prq-pr-lines-go: they edit iface.AgentRunner and the herdr adapter first (shared touches part).; the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/iface.go:AgentRunner, internal/adapter/herdr/lists.go, internal/adapter/herdr/lists_test.go, scripts/test-map.tsv:internal/adapter/herdr lists row]
estimate_lines: 140
easy: false
---

# Go that nothing runs yet: the agent runner lists herdr's panes, workspaces and tabs

Needs lead-session-go, panes-runner-methods and prq-pr-lines-go, which edit iface.AgentRunner and the herdr adapter first. Moved out of where-switch so status-wiring, where-switch and swarms-switch each need it from wave 1. AgentRunner gains Panes, Workspaces and Tabs (bound): `herdr pane list`, `herdr workspace list` and bare `herdr tab list` from PATH under context.WithTimeout, as Agents (on main, internal/adapter/herdr/herdr.go:33) runs the agent list. Each gives stdout and an error that tells a cut (errors.Is context.DeadlineExceeded) from a failure, in internal/adapter/herdr/lists.go. Nothing calls them yet. No story before stage 3 adds them; workspaces-go's PaneList and WorkspaceList and close-records-go's TabList would be second copies (contradictions).

**Done when:**
- (1) Adapter tests with a stub herdr on PATH: each list returns its stdout, fails on herdr's failure, and is cut at its bound, the cut told apart from a failure. (2) On a worktree copy without .git each goes red with its bound dropped (the stub's 37 s sleep outlasts the test's own limit) and with a cut read as a failure. The PR quotes the FAIL lines. (3) gofmt -l . (empty), go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
