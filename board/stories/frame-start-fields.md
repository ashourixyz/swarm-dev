---
kind: code
status: blocked
epic: port-agent-starts
risk: high
port: true
depends_on: [frame-report-fields, frame-board-fields, usage-estimate-binary, readers-exit]
needs: frame-report-fields: the same binary_run exports and frame fields, and its accessor pattern. frame-board-fields: binary_run's frame fields as it leaves them. usage-estimate-binary: binary_run with binary_exe split out.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/binary.sh:binary_run exports, bin/lib/agents.sh:PROMPT_TIMEOUT_MS, cmd/swarm/frame.go:frame fields, cmd/swarm/frame_test.go:start fields case, tests/binary_dispatch_test.sh:start fields check]
estimate_lines: 170
easy: false
---

# binary_run hands the binary the paths and limits an agent start uses

No deps in this epic. Uses frame-report-fields' exports and its accessor-fails-when-unset pattern (AGENTS_LOG, EVENTS_LOG, BUILDER_ROLES and AGENT_NAME_MAX come from it), and binary_run as frame-board-fields and usage-estimate-binary leave it. The `agent` entry runs from dispatch with no bash wrapper to pass values, so binary_run exports, as SWARMDEV_<NAME> with empty values included: STATE_DIR, PANE_DIR, LEAD_DIR, RESUME_DIR, VERSIONS_DIR, RETIRED_LOG, PANES_PER_TAB, HERDR_START_MS, ENV_READY_MS, PROMPT_TIMEOUT_MS, SLOW_PROMPT_TIMEOUT_MS, the default SETTLE_READS, PROMPT_TIMEOUT_SET (set beside PROMPT_TIMEOUT_MS at bin/lib/agents.sh:1070, the one file that names the setting, so no swarm-names.tsv row changes), AGENT_SHELL and the .claude.json path require_trusted reads (bin/lib/agents.sh:132); cmd/swarm/frame.go reads each. Bash computes; the Go only reads. No EV_CMD: the agent entry knows its own name, `_start-agent` takes the command as an argument, and EV_CMD is rewritten per command (bin/swarm.sh:1499-1513). PANE_WORKSPACE and OUTER_START_RETRY are per-call and stay out of the frame: they are `_start-agent` arguments (start-agent-go). No output changes. No SWARMDEV_ name needs a swarm-names.tsv row. risk high: every binary entry runs through binary_run.

**Done when:**
- (1) go test ./cmd/swarm/ reads each new field, and each accessor fails on its field unset. (2) tests/binary_dispatch_test.sh's wrapper-fixture check shows each reaches the binary, and RESUME_DIR follows CLAUDE_CONFIG_DIR; tests/port_swarm_names_test.sh passes. (3) On a worktree copy without .git, the dispatch check goes red with one export dropped, and the Go test with one accessor not failing on an unset field; the PR quotes the FAIL lines.
