---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [sessions-go, lib-tests-frame, helpers-shared-base, helpers-shared-report]
needs: sessions-go: internal/sessions.LoginExpired and SessionID. lib-tests-frame: binary_run's frame in the tests that source bin/lib and reach login_expired, through wait_agent.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [cmd/swarm/login_expired.go, bin/ported/_login-expired, bin/lib/agents.sh:login_expired, docs/port/sites.tsv:login_expired row, bin/swarm.sh:_login-expired in READ_ONLY_COMMANDS, tests/events_test.sh:_login-expired in RO_EXPECTED, tests/diff_fixtures_login.sh, tests/nopy_list.txt:fx_login_expired_body line, tests/speed_list.txt:login_expired line]
estimate_lines: 210
easy: false
---

# login_expired runs the binary, and a review-agent start reads it there

Needs LoginExpired and SessionID from sessions-go. Entry _login-expired <agents.tsv> <name> <projects> in cmd/swarm/login_expired.go exits 0 when the agent's session stopped on an expired login, else 1, as the inline program does (agents.sh:924-935). agents.sh's login_expired runs it in place of python3. It keeps the projects folder unescaped, as sessions-go's LoginExpired does. Delete login_expired's sites.tsv row. Fix its doc, which names panes.py's login_expired (agents.sh:924). Marker bin/ported/_login-expired. _login-expired writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181). This story adds the epic's fixture of an agent start. A review agent whose earlier start was unclear and whose agent herdr lists idle reads session_took and then login_expired (build.sh:1298-1301): auth when the session stopped on an expired login, running when not. The tests that source bin/lib alone and reach login_expired have binary_run's frame from lib-tests-frame, so they need no edit here; one this PR finds without it gets the frame the same way, named in the PR.

**Done when:**
- (1) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_login.sh that run `swarm.sh wait <agent>` over an expired login, a login stop under a later automated prompt, a sidechain entry and a projects folder named with [. (2) It is clean too on fixtures that run the agent start `swarm.sh review-agent <slug> <PR URL>` with herdr, claude and gh stubs, its last start unclear and the brief in the session log: one whose session stopped on an expired login (auth) and one that did not (running). (3) The fixtures go red on a worktree copy without.git with LoginExpired taking a sidechain entry. (4) tests/nopy_list.txt gains fx_login_expired_body with python3: it runs `swarm.sh _login-expired` on a log whose last turn is an authentication_failed reply, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_login-expired, so both trees match. tests/nopy_test.sh passes. (5) tests/events_test.sh passes.
