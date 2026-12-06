---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [runner-calls-go, readers-exit, port-agent-starts]
needs: runner-calls-go: Starts.ReportAgent and its adapter in internal/adapter/herdr/starts.go.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/report_within.go, internal/adapter/herdr/report_within.go, internal/adapter/herdr/report_within_test.go, internal/adapter/herdr/starts.go:ReportAgent]
estimate_lines: 110
easy: false
---

# Report an agent idle to herdr within the caller's bound

Needs runner-calls-go's Starts.ReportAgent and its herdr adapter (internal/adapter/herdr/starts.go). herdr_idle reports within TELL_HERDR_WAIT, 10 s (agents.sh:2864-2880), but ReportAgent's bound is fixed at LEAD_AGENTS_HERDR_WAIT, 5 s. New file internal/iface/report_within.go: interface ReportsWithin, one method ReportAgentWithin(bound, source, agent, state, seq, session, argv). It goes in its own file, as runner-calls-go puts each interface, so iface.Starts and every Starts double stay as they are. herdr.Runner implements it in internal/adapter/herdr/report_within.go, its context made there from bound. ReportAgent calls it with LEAD_AGENTS_HERDR_WAIT, so the argv is built in one place. resume-starts-go's resumestart.Report takes its --seq from the clock, while herdr_idle's is the time from before its pane read, so tell calls this method itself.

**Done when:**
- (1) Adapter tests with a stub herdr on PATH: ReportAgentWithin's argv exactly as herdr_idle passes it (agents.sh:2877-2878); a stub that sleeps 2 s is cut with a 1 s bound and not with a 3 s one; ReportAgent still cuts at its 5 s. (2) On a worktree copy without .git, the tests go red with the bound ignored and with ReportAgent not calling ReportAgentWithin; the PR quotes the FAIL lines. (3) internal/layers' process-start and deadline checks pass; gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
