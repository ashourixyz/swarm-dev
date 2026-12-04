---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [sessions-go, lib-tests-frame, helpers-shared-base, helpers-shared-report]
needs: sessions-go: internal/sessions.SessionID and SessionState. lib-tests-frame: binary_run's frame in the tests that source bin/lib and reach session_state, through deliver_prompt in agent_liveness_test.sh's dp().; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [cmd/swarm/session_state.go, bin/ported/_session-id, bin/ported/_session-state, bin/lib/agents.sh:recorded_session, bin/lib/agents.sh:session_state, bin/lib/agents.sh:recorded_session comment, bin/lib/agents.sh:session_state comment, docs/port/sites.tsv:recorded_session row, docs/port/sites.tsv:session_state row, docs/port/swarm-names.tsv:SWARM_LIST_OK row, bin/swarm.sh:_session-id in READ_ONLY_COMMANDS, tests/events_test.sh:_session-id in RO_EXPECTED, bin/swarm.sh:_session-state in READ_ONLY_COMMANDS, tests/events_test.sh:_session-state in RO_EXPECTED, tests/diff_fixtures_session_state.sh, tests/nopy_list.txt:fx_session_state_body line, tests/nopy_list.txt:fx_session_id_body line, tests/speed_list.txt:session_state line]
estimate_lines: 170
easy: false
---

# recorded_session and session_state run the binary

Needs SessionID and SessionState from sessions-go. Entries _session-id <agents.tsv> <name> and _session-state <agents.tsv> <name> go in cmd/swarm/session_state.go. _session-state reads the listing on stdin, and takes its read's failure as an argument in place of SWARM_LIST_OK. Each prints what its inline program prints (agents.sh:883-907): the id or nothing; herdr, or the state with `: <why>`. agents.sh's recorded_session and session_state run them in place of python3, and keep `|| true`, `|| out=""` and unknown for an empty answer. Delete both sites.tsv rows and swarm-names.tsv's SWARM_LIST_OK row. Fix recorded_session's and session_state's docs, which name panes.py's session_id and session_state (agents.sh:881,894). Markers bin/ported/_session-id and _session-state. _session-id and _session-state write nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181). The tests that source bin/lib alone and reach session_state have binary_run's frame from lib-tests-frame, so they need no edit here; one this PR finds without it gets the frame the same way, named in the PR.

**Done when:**
- (1) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_session_state.sh that run `swarm.sh tell` and `swarm.sh close` with claude and herdr stubs: a busy, an idle, and a waiting session whose waitingFor is longer than WHY_MAX; a codex agent (herdr); no listing (unknown); a gone session. (2) The fixtures go red on a worktree copy without.git with the Go's WHY_MAX cut removed. (3) tests/nopy_list.txt gains fx_session_state_body with python3: it runs `swarm.sh _session-state` on a waiting session's listing on stdin, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_session-state, so both trees match. tests/nopy_test.sh passes. It gains fx_session_id_body the same way, for `swarm.sh _session-id` on the two-line agents.tsv. (4) tests/events_test.sh passes.
