---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [panes-screen-go, lib-tests-frame, helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared. panes-screen-go: internal/screen.UsageLimit, InputBox, StuckKind, BoxPrompt and MidCommand. lib-tests-frame: binary_run's frame in the tests that source bin/lib and reach usage_state, through wait_agent.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/screen/clear.go, internal/screen/clear_test.go, cmd/swarm/pane_screen.go, bin/ported/_usage-limit, bin/ported/_pane-clear, bin/lib/agents.sh:usage_state, bin/lib/agents.sh:pane_clear, bin/lib/agents.sh:usage_state comment, bin/lib/agents.sh:pane_clear comment, docs/port/sites.tsv:usage_state row, docs/port/sites.tsv:pane_clear row, bin/swarm.sh:_usage-limit in READ_ONLY_COMMANDS, tests/events_test.sh:_usage-limit in RO_EXPECTED, bin/swarm.sh:_pane-clear in READ_ONLY_COMMANDS, tests/events_test.sh:_pane-clear in RO_EXPECTED, tests/diff_fixtures_screen.sh, tests/nopy_list.txt:fx_pane_clear_body line, tests/nopy_list.txt:fx_usage_limit_body line, tests/speed_list.txt:pane_clear line]
estimate_lines: 200
easy: false
---

# usage_state and pane_clear read the pane screen through the binary

Needs UsageLimit, InputBox, StuckKind, BoxPrompt and MidCommand from panes-screen-go. Entries _usage-limit and _pane-clear go in cmd/swarm/pane_screen.go. Each reads the screen on stdin, and prints and exits as the inline programs at agents.sh:1463-1468 and :2822-2834 do. _pane-clear's why clause (a prompt or dialog, a login stop, an API error stop, manual mode, a running command, no input box, text in the input box) goes in internal/screen/clear.go. agents.sh's usage_state and pane_clear run them in place of python3. pane_clear keeps its herdr read, and its 2 for a pane that could not be read. Delete both sites.tsv rows. Fix usage_state's and pane_clear's docs, which name panes.py's usage_limit and stuck_kind (agents.sh:1461,2811). Markers bin/ported/_usage-limit and _pane-clear. _usage-limit and _pane-clear write nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181). The tests that source bin/lib alone and reach usage_state have binary_run's frame from lib-tests-frame, so they need no edit here; one this PR finds without it gets the frame the same way, named in the PR.

**Done when:**
- (1) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_screen.sh that run `swarm.sh tell <agent>` and `swarm.sh wait <agent>` with herdr stubs over tests/fixtures/panes screens and usage-limit screens: each why clause, a clear box, the live usage dialog, the waiting line. (2) The fixtures go red on a worktree copy without.git with the Go reading a suggestion in the box as clear. (3) tests/nopy_list.txt gains fx_pane_clear_body with python3: it runs `swarm.sh _pane-clear` on a screen with text in the input box on stdin, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_pane-clear, so both trees match. tests/nopy_test.sh passes. It gains fx_usage_limit_body the same way, for `swarm.sh _usage-limit` on the live usage dialog. (4) tests/events_test.sh passes.
