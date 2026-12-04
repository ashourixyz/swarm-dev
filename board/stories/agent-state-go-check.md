---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared. It names internal/resend statusOf from go-resend-rows (https://github.com/redscaresu/swarm-dev/pull/1226, open), which it allows before it lands.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/layers/agentstatus_test.go, internal/layers/testdata/agentstatus]
estimate_lines: 170
easy: false
---

# A Go check fails a read of herdr's agent status outside its allowlisted Go functions

No deps. The Go half of tests/agent_state_test.sh's rule (docs/port/tests.tsv:22 go_check), in a new internal/layers file that walks the module's non-test Go files as walk_test.go does. A string literal whose value is exactly agent_status, or a struct tag whose JSON key is agent_status, may sit only in these functions. internal/panes herdrState (panes-records-go). internal/herdrwait agentStatus and paneEvent (herdr-events-binary). internal/resend statusOf (go-resend-rows, https://github.com/redscaresu/swarm-dev/pull/1226), the Go of resend_pass's rows, which the bash test allows as resend_pass (agent_state_test.sh:44). internal/stuckrows listedStatus (session-mtime-binary), the Go of prompt_lines' row program, which reads herdr's status (lifecycle.sh:4141) and which the bash test allows as prompt_lines (:45). The match is exact, never a substring: a longer literal such as pane.agent_status_changed (herdr_events.py:114), or a JSON string in a fixture, is no read. A call of panes.AgentState with a literal nil session may sit only in cmd/swarm's tidyPanes. Builders of those stories must use these names. No Go file outside tests names agent_status on main (internal/eventsoutcome/compare_test.go:80 is a test), so the check passes there, and on PR 1226's branch. Fixtures under internal/layers/testdata show each finding. The bash test is unchanged. panes-py-delete adds the check that each allowed function exists, and drops the bash test's panes.py arm.

**Done when:**
- (1) go test./internal/layers/ passes on main and on PR 1226's head. (2) It fails, naming file, line and function, on a testdata fixture that reads agent_status in another function, on one with an agent_status struct tag outside the allowed functions, and on one that calls AgentState(a, n, nil) outside tidyPanes. It passes on a fixture for each allowed function, and on one with pane.agent_status_changed in another function. (3) With the match loosened to a substring, the pane.agent_status_changed fixture goes red, shown on a worktree copy without.git. (4) go test -v./internal/layers/ prints what the check covers.
