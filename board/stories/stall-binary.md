---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [panes-tests-outside, sign-tests-outside, lib-tests-frame, helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: internal/eventsoutcome is on main. panes-tests-outside: the stall checks in events_tail_stall_test.sh, unsent_brief_test.sh, wait_pr_test.sh and watch_opened_test.sh, driving swarm.sh. sign-tests-outside: stall_scene. lib-tests-frame: binary_run's frame in the tests that source bin/lib and reach stall_py, through wait_agent and agent_stalled.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/stall/stall.go, internal/stall/stall_test.go, cmd/swarm/stall.go, bin/ported/_stall, bin/lib/stall.py, bin/lib/stall_py.py, bin/lib/agents.sh:stall.py header, bin/lib/agents.sh:story_rows, bin/lib/agents.sh:stall_py, bin/lib/agents.sh:agent_stalled comment, bin/lib/lifecycle.sh:ladder_step comment, docs/port/copies.tsv:stall.py row, docs/port/swarm-names.tsv:SWARM_STORY_ROWS row, tests/diff_fixtures_stall.sh, tests/speed_list.txt:stall line, bin/swarm.sh:_stall in READ_ONLY_COMMANDS, tests/events_test.sh:_stall in RO_EXPECTED, tests/nopy_list.txt:fx_stall_body line]
estimate_lines: 250
easy: false
---

# stall_py runs the binary, and stall.py and stall_py.py are gone

Needs the stall checks rewritten from outside by panes-tests-outside, and stall_scene from sign-tests-outside for the fixtures. Uses internal/eventsoutcome (on main). New rules package internal/stall: stall.py's story_for, epoch, sign_time, last_seen and stall_age (:1-34). The outcome is read through eventsoutcome, and time through clock.Real (stall.py read time.time, not clock.py). Entry _stall in cmd/swarm/stall.go takes stall_py.py's two forms over EVENTS_LOG: `story <name>`, with the story rows on stdin in place of SWARM_STORY_ROWS, and `age <slug> <name> <sign>...`. agents.sh's stall_py runs it in place of python3. Delete stall.py and stall_py.py, copies.tsv's events_outcome→stall.py row and swarm-names.tsv's SWARM_STORY_ROWS row. Fix the comments naming stall.py: agents.sh's stall.py header block (:78-103), story_rows and agent_stalled's docs, and lifecycle.sh's ladder_step (:1405). Marker bin/ported/_stall. _stall writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181). The tests that source bin/lib alone and reach stall_py have binary_run's frame from lib-tests-frame, so they need no edit here; one this PR finds without it gets the frame the same way, named in the PR.

**Done when:**
- (1) The checks panes-tests-outside rewrote pass, and go red on a worktree copy without.git with the Go's sign_time counting a first-green line, and with last_seen dropping a tailed row. (2) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_stall.sh, built with stall_scene, that run `swarm.sh wait <agent> --stall` with an events.tsv holding each kind sign_time skips, a refused tell, a board-pr line, an ISO and an epoch time, and an agent named <slug>-done2. (3) tests/nopy_list.txt gains fx_stall_body with python3: it runs `swarm.sh _stall` on `age` over an events.tsv holding each kind sign_time skips, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_stall, so both trees match. tests/nopy_test.sh passes. (4) tests/events_test.sh passes.
