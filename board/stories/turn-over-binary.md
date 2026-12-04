---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [session-tail-go, store-session-reads, go-report-logs, helpers-shared-base, helpers-shared-report]
needs: go-report-logs (not started, no PR): report.SessionLog. session-tail-go: internal/sessiontail and its reader interface. store-session-reads: Store.ReadTail.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/sessiontail/ended.go, internal/sessiontail/ended_test.go, cmd/swarm/turn_over.go, bin/ported/_turn-over, bin/lib/log_turn_over.py, bin/lib/lifecycle.sh:turn_over, bin/lib/lifecycle.sh:upgrade_session comment, docs/port/copies.tsv:log_turn_over.py row, bin/swarm.sh:_turn-over in READ_ONLY_COMMANDS, tests/events_test.sh:_turn-over in RO_EXPECTED, tests/diff_fixtures_turn_over.sh, tests/nopy_list.txt:fx_turn_over_body line, tests/speed_list.txt:turn_over line]
estimate_lines: 140
easy: false
---

# turn_over runs the binary, and log_turn_over.py is gone

Needs internal/sessiontail from session-tail-go, Store.ReadTail from store-session-reads and report.SessionLog from go-report-logs (not started, no PR). Ended goes in internal/sessiontail/ended.go, log_turn_over.py's rule (:4-23), over the package's reader interface. Over the log's last megabyte, the last assistant or user entry that is not a sidechain's must be an assistant message, not synthetic, with stop_reason end_turn. Entry _turn-over <projects> <session> in cmd/swarm/turn_over.go exits 0 or 1. lifecycle.sh's turn_over runs it in place of python3. Delete log_turn_over.py and copies.tsv's report→log_turn_over.py row, and fix the comments naming it in turn_over's and upgrade_session's docs. Marker bin/ported/_turn-over. _turn-over writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181).

**Done when:**
- (1) Unit tests: ended on end_turn; not ended on a tool_use, a later user prompt, a synthetic message, an entry before the last megabyte, an unreadable log; a sidechain entry skipped. (2) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_turn_over.sh that run `swarm.sh tell` to an agent over those logs (tell_state reads turn_over). (3) The fixtures go red on a worktree copy without.git with Ended taking a synthetic message. (4) tests/nopy_list.txt gains fx_turn_over_body with python3: it runs `swarm.sh _turn-over` on a log that ends on end_turn, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_turn-over, so both trees match. tests/nopy_test.sh passes. (5) tests/events_test.sh passes.
