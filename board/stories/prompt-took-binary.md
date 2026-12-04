---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [sessions-go, store-session-reads, go-report-logs, lib-tests-frame, helpers-shared-base, helpers-shared-report]
needs: go-report-logs (not started, no PR): report.SessionLog. sessions-go: internal/sessions.SessionID, SessionState and IsPrompt. store-session-reads: Store.ReadFrom. lib-tests-frame: binary_run's frame in the tests that source bin/lib and reach session_mark, through deliver_prompt in agent_liveness_test.sh's dp().; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/sessions/took.go, internal/sessions/took_test.go, cmd/swarm/session_took.go, bin/ported/_session-mark, bin/ported/_session-took, bin/lib/agents.sh:session_took comment, bin/lib/agents.sh:session_mark, bin/lib/agents.sh:session_took, docs/port/sites.tsv:session_mark rows, docs/port/sites.tsv:session_took rows, docs/port/copies.tsv:session_mark row, docs/port/copies.tsv:session_took row, bin/swarm.sh:_session-mark in READ_ONLY_COMMANDS, tests/events_test.sh:_session-mark in RO_EXPECTED, bin/swarm.sh:_session-took in READ_ONLY_COMMANDS, tests/events_test.sh:_session-took in RO_EXPECTED, tests/diff_fixtures_took.sh, tests/nopy_list.txt:fx_session_took_body line, tests/nopy_list.txt:fx_session_mark_body line, tests/speed_list.txt:session_took line]
estimate_lines: 250
easy: false
---

# session_mark and session_took read the session log through the binary

Needs SessionID, SessionState and IsPrompt from sessions-go, Store.ReadFrom from store-session-reads and report.SessionLog from go-report-logs (not started, no PR). Entries _session-mark and _session-took go in cmd/swarm/session_took.go. _session-mark prints the byte size of the agent's main log, or 0 with none (agents.sh:1235-1241). _session-took follows session_took's rule (agents.sh:1249-1270): it succeeds when the listing shows busy or waiting (unless logonly), else when a user prompt past <mark>, not a sidechain's, holds <line> whitespace aside. That scan goes in internal/sessions/took.go. agents.sh's session_mark and session_took run them in place of python3, with the listing still piped in. Delete both functions' sites.tsv rows and their copies.tsv report rows. Fix session_took's doc, which names panes.py's is_prompt (agents.sh:1246). Markers bin/ported/_session-mark and _session-took. _session-mark and _session-took write nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181). The tests that source bin/lib alone and reach session_mark have binary_run's frame from lib-tests-frame, so they need no edit here; one this PR finds without it gets the frame the same way, named in the PR.

**Done when:**
- (1) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_took.sh that run `swarm.sh tell <agent>` with claude and herdr stubs: a busy listing; an idle one with the prompt in the log past the mark; the prompt only before the mark; a tool result holding the line; a sidechain prompt; logonly; no log. (2) The fixtures go red on a worktree copy without.git with the Go reading from byte 0, and with IsPrompt taking a <task-notification>. (3) tests/nopy_list.txt gains fx_session_took_body with python3: it runs `swarm.sh _session-took` on an idle listing and a log with the prompt past the mark, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_session-took, so both trees match. tests/nopy_test.sh passes. It gains fx_session_mark_body the same way. (4) tests/events_test.sh passes.
