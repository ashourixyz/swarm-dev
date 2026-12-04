---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [sessions-go, go-report-logs, helpers-shared-base, helpers-shared-report]
needs: go-report-logs (not started, no PR): report.SessionLog. sessions-go: internal/sessions.IsPrompt and SessionID.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/sessions/restart.go, internal/sessions/restart_test.go, cmd/swarm/restart_took.go, bin/ported/_restart-took, bin/lib/lifecycle.sh:restart_took, docs/port/sites.tsv:restart_took rows, docs/port/copies.tsv:restart_took row, bin/swarm.sh:_restart-took in READ_ONLY_COMMANDS, tests/events_test.sh:_restart-took in RO_EXPECTED, tests/diff_fixtures_restart.sh, tests/nopy_list.txt:fx_restart_took_body line, tests/speed_list.txt:restart_took line]
estimate_lines: 190
easy: false
---

# restart_took reads the session log through the binary

Needs IsPrompt and SessionID from sessions-go and report.SessionLog from go-report-logs (not started, no PR). lifecycle.sh's restart_took (:1249-1256) runs entry _restart-took in cmd/swarm/restart_took.go in place of python3. Its scan goes in internal/sessions/restart.go: whether the session log holds a user prompt (IsPrompt, not a sidechain's): its brief, or a later one. Delete restart_took's sites.tsv rows and copies.tsv's report row for restart_took. Fix its doc, which names panes.py's is_prompt (lifecycle.sh:1249). Marker bin/ported/_restart-took. _restart-took writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181).

**Done when:**
- (1) Unit tests: a log with the brief as a user prompt, one with a later prompt only, one with a sidechain prompt only, one with no log. (2) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_restart.sh that run `swarm.sh restart <slug>` with herdr and claude stubs: a log with a user prompt (the last session reopens) and one without (a fresh builder with a handover brief). (3) The fixtures go red on a worktree copy without.git with the scan taking a sidechain prompt. (4) tests/nopy_list.txt gains fx_restart_took_body with python3: it runs `swarm.sh _restart-took` on a log with the brief as a user prompt, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_restart-took, so both trees match. tests/nopy_test.sh passes. (5) tests/events_test.sh passes.
