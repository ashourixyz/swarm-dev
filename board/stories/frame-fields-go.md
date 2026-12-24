---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [frame-board-fields, frame-report-fields, frame-start-fields, writer-frame-fields, story-frame-fields, close-frame-fields, merge-frame-fields, ladder-go, restart-go, conduct-brief-go, loop-exit]
needs: frame-board-fields, frame-report-fields, frame-start-fields, writer-frame-fields, story-frame-fields, close-frame-fields, merge-frame-fields, ladder-go, restart-go, conduct-brief-go: each one's SWARMDEV_ names, accessors and bash rules.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/framefields/fields.go, internal/framefields/fields_test.go, docs/port/swarm-names.tsv:rows of the overrides Fields reads, scripts/test-map.tsv:internal/framefields row]
estimate_lines: 230
easy: false
---

# Go that nothing runs yet: every other value the frame hands the binary, computed in Go

Needs the stories that pass a frame value as SWARMDEV_<X>, each read by an accessor in cmd/swarm/frame.go: frame-board-fields (board in repo, board_rel), frame-report-fields (CLAUDE_PROJECTS, AGENTS_LOG, EVENTS_LOG, BUILDER_ROLES, AGENT_NAME_MAX, FINDING_REVIEWERS), frame-start-fields (STATE_DIR, PANE_DIR, LEAD_DIR, RESUME_DIR, VERSIONS_DIR, RETIRED_LOG, PANES_PER_TAB, the start timeouts, SETTLE_READS, AGENT_SHELL, the .claude.json path), writer-frame-fields (BOARD_PATHS, FINDING_KIND_RE, FINDING_KIND_MAX), story-frame-fields (PROJECT_BRIEF, STARTS_PER_REVIEW, CAP_ROUND), close-frame-fields (the CLOSE_ values, CLOSING_DIR, STEP_UP_PARTWAY, STEP_UP_BUSY), merge-frame-fields (MERGE_CI_SECONDS, MERGE_BASE_ROUNDS), ladder-go, restart-go and conduct-brief-go (their fields). New rules package internal/framefields, with its own package doc, so it shares no file or type with frame-build-go. Fields(in FieldsIn), with FieldsIn holding the project, the board, the parsed config.Config and the environment, gives each value by bash's rule, its SWARM_ override included, keyed by its SWARMDEV_ name, so frame-build-wire hands the accessors one lookup. Read each story's accessor and keep its name and type. Add internal/framefields/fields.go to the swarm-names row of each SWARM_ override it reads. Nothing runs it until frame-build-wire.

Re-read (2026-12-24, reread-port-frame, main dba9f730f): binary_frame_exec hands more than the list above (bin/lib/binary.sh:497-539). frame-report-fields (#1860) also handed SESSIONS_DIR, FINDINGS_LOG (<project>/.swarm/<FINDINGS_LOG_NAME>, empty when that is), AGENT_KINDS, NO_AGENT_STARTS, GH_CACHE and BACKLOG_CONDUCTOR. restart-go (#2724) handed LEAD_MANUAL and HERDR_LIST_WAIT. ladder-go and conduct-brief-go handed none. Fields gives each of these as well. Two of them have a rule of their own. SWARMDEV_BACKLOG_CONDUCTOR (conductor_name backlog, the `_conductor` rule) is set only for the entries BINARY_BACKLOG_ENTRIES names (:403-408) and unset for every other, so FieldsIn takes the entry's name. SWARMDEV_BOARD_PATHS is unset where board_paths is not defined, and empty for a board outside the repo (:527-528). SWARMDEV_SETTLE_READS is DEFAULT_SETTLE_READS (bin/lib/agents.sh:447), whatever SETTLE_READS a caller holds.

**Done when:**
- (1) go test ./internal/framefields/ gives every value above for a fixture project, with each SWARM_ override set and unset. (2) The PR body shows the base's SWARMDEV_ values, as binary_run exports them on the same project, beside Fields', name by name, with none missing. (3) On a worktree copy without .git, a case goes red with one override ignored and with one path built from the cwd; the PR quotes the FAIL lines. (4) go test ./... and tests/port_swarm_names_test.sh pass.
- go test ./internal/framefields/ has a case for SWARMDEV_BACKLOG_CONDUCTOR set for an entry BINARY_BACKLOG_ENTRIES names and unset for another, for FINDINGS_LOG empty with no FINDINGS_LOG_NAME, and for the eight names the re-read added. On a worktree copy without .git, the backlog case goes red with the name set for every entry; the PR quotes the FAIL lines.
