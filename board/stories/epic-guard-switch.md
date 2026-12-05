---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [hld-go, plugin-repo-go, epic-guard-tests-outside, epic-ticket-go, stage-gate-go, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, epic-guard-reader, frame-board-fields]
needs: epic-guard-reader (the Go Reader that replaces board_read and merge_read); frame-board-fields (the board fields the frame hands Go); epic-guard-go: internal/epicguard; hld-go: Grants, wired into hld_ticket; plugin-repo-go: the `_reader` entry; epic-guard-tests-outside: the checks and fixtures this keeps; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/reader_epicguard.go, cmd/swarm/reader_epicguard_test.go, bin/lib/board.sh:raw_status to draft_lead_why, tests/nopy_list.txt:fx_reader_epicguard_body line, tests/diff_fixtures_epic_guard.sh:fx_reader_epicguard_body]
estimate_lines: 220
easy: false
---

# Bash's epic ticket and stage gate checks run the binary

Listed for the user: merge.sh:420 and :427 are merge_pr's board-PR checks. Uses internal/epicguard from epic-guard-go, wired to hld-go's Grants, and the `_reader` entry from plugin-repo-go. Forms epic-unticketed, stage-gate and draft-lead-why in cmd/swarm/reader_epicguard.go, keeping each exit code and text. bash epic_unticketed, stage_gate and draft_lead_why become one binary_run line each, and their helpers (raw_status, epic_heading, epic_ticket_agreed, epic_agreed_reused, epic_ticket_parent, hld_ticket, board_reader, epic_was_active, allowed_stage, stage_rows) are deleted where nothing in bash calls them, else forwarded. Body fixture fx_reader_epicguard_body runs the three forms on the binary directly, in config-port's pattern.

**Done when:**
- The three bash functions are one binary_run line each, and each helper is deleted or one binary_run line. tests/board_pr_test.sh, tests/merge_rules_test.sh, tests/next_test.sh and tests/lead_handler_test.sh pass. `tests/diff_run.sh --base origin/main HEAD` is clean for epic-guard-tests-outside's fixtures and fx_reader_epicguard_body. tests/nopy_list.txt has `reader_epicguard_body python3 awk sed perl` and tests/nopy_test.sh passes. The speed job's next_board row is within bounds. The PR body repeats epic-guard-tests-outside's mutation proofs on the Go.
