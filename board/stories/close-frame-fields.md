---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [frame-report-fields, frame-start-fields, story-frame-fields, writer-frame-fields, readers-exit, port-agent-starts]
needs: frame-report-fields and frame-start-fields: the exports and the accessor pattern this extends; story-frame-fields, writer-frame-fields: the same binary_run and frame lines; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/binary.sh:binary_run exports, cmd/swarm/frame.go:frame fields, cmd/swarm/frame_test.go:close fields case, tests/binary_dispatch_test.sh:close fields check]
estimate_lines: 110
easy: true
---

# binary_run hands the binary close's constants that bash still holds

Needs frame-report-fields' and frame-start-fields' exports and their accessor-fails-when-unset pattern: AGENT_NAME_MAX, AGENT_KINDS, BUILDER_ROLES, the backlog conductor's name, AGENTS_LOG, EVENTS_LOG, SESSIONS_DIR, CLAUDE_PROJECTS, STATE_DIR, RETIRED_LOG and LEAD_DIR come from them; story-frame-fields and writer-frame-fields edit the same lines. Bash keeps these after the port, so the Go reads them and never copies them: CLOSE_IDLE_SECONDS, CLOSE_CMD_SECONDS, CLOSE_IDLE_POLL and CLOSING_DIR (close_when_idle, the bash starter, prints them) and STEP_UP_PARTWAY and STEP_UP_BUSY (step-up's). binary_run exports each as SWARMDEV_<NAME>, empty values included. cmd/swarm/frame.go reads each. The cause words are not here: close-agent-go owns them in Go, and close-switch makes main's arm ask the binary. TIDY_BOARD_DAYS is not here: only tidy_board reads it, and tidy-switch deletes it with tidy_board, so the Go owns it. No swarm-names.tsv row changes: SWARM_CLOSE_IDLE_* are still read in lifecycle.sh only.

**Done when:**
- (1) A new check in tests/binary_dispatch_test.sh runs a stub binary through binary_run and sees each name with bash's value: SWARM_CLOSE_IDLE_SECONDS=7 gives 7, and unset gives 1200. A frame_test case reads each and fails on one unset. (2) With one export dropped, both go red on a worktree copy without .git; the PR quotes the FAIL lines. (3) go test ./... and scripts/select-tests.sh --run pass.
