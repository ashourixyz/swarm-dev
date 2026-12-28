---
kind: code
status: ready
epic: port-frame
port: true
depends_on: []
touches: [cmd/swarm/next.go:next-reads agent kinds, cmd/swarm/status.go:next-reads call, cmd/swarm/status_arms.go:next-reads call, cmd/swarm/where.go:next-reads call, cmd/swarm/note_wake.go:next-reads call, bin/lib/merge.sh:next_bridge_reads agent kinds, "tests/agent_state_test.sh:arm-next-agents-go cases", "tests/diff_fixtures_next.sh:arm-next-agents-go cases", "tests/diff_fixtures_notes.sh:arm-next-agents-go cases", "tests/diff_fixtures_ready_tell.sh:arm-next-agents-go cases", "tests/diff_fixtures_stacked.sh:arm-next-agents-go cases", "tests/diff_fixtures_status.sh:arm-next-agents-go cases", "tests/diff_fixtures_status_body.sh:arm-next-agents-go cases", "tests/diff_fixtures_where_body.sh:arm-next-agents-go cases", "tests/nopy_list.txt:arm-next-agents-go cases", "tests/report_deadline_test.sh:arm-next-agents-go cases", "tests/status_section_budget_test.sh:arm-next-agents-go cases"]
estimate_lines: 240
easy: false
---

# Next, status and where read an agent's pane, stop and state in process

`_next-reads` runs bash's next_bridge_reads (bin/lib/merge.sh:490). This story takes its agent kinds: report, fields, stop, between, builder-state and status-agents (called from cmd/swarm/next.go:401,410, status.go:278, status_arms.go:54, where.go:45 and note_wake.go:159). Nearly every helper is a one-line start of the binary already. Keep the report deadline: a read due at or past it is not run, and is named on the skipped line. The arm stays for the board kinds, which arm-next-board-go takes.

Constraints: every line, exit code, file, log line and call order stays as the bash gives it, on success and on each failure: the Go does what the arm does, in process, with no bash start. A read the bash bounds keeps its bound. The arm, and each bash function only it used, are deleted in the same PR, so each rule keeps one implementation. A bash function another bash caller still uses stays, and the PR names that caller. Line numbers are from the v0.49.1 tree. When the build needs a file outside `touches`, the PR says so and the lead adds it.

Filed on 2026-12-27 from stage3-exit's step 4 record: no story named this arm, and frame-go-wire stops on any bash arm still live.

**Done when:**
- (1) next_bridge_reads has none of the six kinds, and no Go file asks for one. (2) The differential fixtures that reach the arm are clean against the base, with one added for each path none reached. (3) On a worktree copy without .git, each rule named above, broken in the Go, turns a test red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
