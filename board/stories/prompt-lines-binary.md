---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [panes-screen-go, lib-tests-frame, helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared. panes-screen-go: internal/screen.StuckKind and ManualMode. lib-tests-frame: binary_run's frame in the tests that source bin/lib and reach prompt_lines.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [cmd/swarm/stuck_kinds.go, bin/ported/_stuck-kinds, bin/lib/lifecycle.sh:prompt_lines kinds program, docs/port/sites.tsv:prompt_lines kinds program row, bin/swarm.sh:_stuck-kinds in READ_ONLY_COMMANDS, tests/events_test.sh:_stuck-kinds in RO_EXPECTED, tests/diff_fixtures_prompt_lines.sh, tests/nopy_list.txt:fx_stuck_kinds_body line, tests/speed_list.txt:prompt_lines line]
estimate_lines: 170
easy: false
---

# wait --lead's prompt: lines classify pane reads through the binary

Needs StuckKind and ManualMode from panes-screen-go. prompt_lines' kinds program (lifecycle.sh:4197-4211) becomes entry _stuck-kinds in cmd/swarm/stuck_kinds.go. For each pane read file it prints its stuck_kind, or manual-prompt for a prompt over the manual-mode footer, or - for none, with :m after it when the manual footer shows below the last reply. prompt_lines runs it in place of python3. It reads no agent_status: listedStatus, the one internal/stuckrows function agent-state-go-check allows, is session-mtime-binary's, which ports prompt_lines' row program with session_mtime.py. Both stories edit prompt_lines, so they build one at a time. Delete the kinds program's sites.tsv row. Fix prompt_lines' doc, which names panes.py's stuck_kind (lifecycle.sh:4024). Marker bin/ported/_stuck-kinds. _stuck-kinds writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181). The tests that source bin/lib alone and reach prompt_lines have binary_run's frame from lib-tests-frame, so they need no edit here; one this PR finds without it gets the frame the same way, named in the PR.

**Done when:**
- (1) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_prompt_lines.sh that run `wait --lead 0` polls with herdr and claude stubs over pane screens: a permission prompt, a prompt over the manual-mode footer (manual-prompt), a login stop, an API error stop while a wait names the agent, a command running with the manual footer below (:m), a clear pane, a herdr list that failed. (2) tests/nopy_list.txt gains fx_stuck_kinds_body with python3: it runs `swarm.sh _stuck-kinds` on two read files, a permission prompt and one over the manual footer, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_stuck-kinds, so both trees match. tests/nopy_test.sh passes. (3) The fixtures go red on a worktree copy without.git with :m dropped, and with manual-prompt read as prompt. (4) tests/events_test.sh passes.
