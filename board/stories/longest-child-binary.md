---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [panes-runner-methods, lib-tests-frame, helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared. panes-runner-methods: AgentRunner.Processes. lib-tests-frame: binary_run's frame in the tests that source bin/lib and reach longest_child, through wait_agent.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/longestchild/longestchild.go, internal/longestchild/longestchild_test.go, cmd/swarm/longest_child.go, bin/ported/_longest-child, bin/lib/longest_child.py, bin/lib/agents.sh:longest_child, tests/diff_fixtures_longest.sh, tests/speed_list.txt:longest_child line, bin/swarm.sh:_longest-child in READ_ONLY_COMMANDS, tests/events_test.sh:_longest-child in RO_EXPECTED, tests/nopy_list.txt:fx_longest_child_body line]
estimate_lines: 240
easy: false
---

# longest_child runs the binary, and longest_child.py is gone

Needs AgentRunner.Processes from panes-runner-methods. New rules package internal/longestchild, longest_child.py's rule (:1-77). It reads the two ps reads (pid,ppid,etime,command and pid,comm), plus the process info and last own work that bash passes in. It takes the newest Bash tool shell under the pane's shell that runs a command and started no earlier than the last own work less SLACK. It then takes the oldest child at each step down to the leaf. It prints program names only, never arguments, and keeps the `none named (<why>)` lines as they are. Time comes through clock.Real: the Python read time.time, not clock.py. Entry _longest-child in cmd/swarm/longest_child.go. agents.sh's longest_child runs it in place of python3, and keeps its codex check and its fallback line. Delete bin/lib/longest_child.py, and fix the comments naming it in longest_child's doc. Marker bin/ported/_longest-child. _longest-child writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181). The tests that source bin/lib alone and reach longest_child have binary_run's frame from lib-tests-frame, so they need no edit here; one this PR finds without it gets the frame the same way, named in the PR.

**Done when:**
- (1) Unit tests: a hung sleep under make test under the tool shell names the sleep, under make; a background tool shell older than the last own work is not named; siblings started in one second take the newest pid; a command holding a token in its arguments prints only its program name; each none-named reason. (2) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_longest.sh that run `swarm.sh wait <agent> --stall` over a stub ps and herdr process info. (3) The tests go red on a worktree copy without.git with the Go printing a process's arguments, and with the SLACK test dropped. (4) tests/nopy_list.txt gains fx_longest_child_body with python3: it runs `swarm.sh _longest-child` on a stub ps with a hung sleep under make test under the tool shell, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_longest-child, so both trees match. tests/nopy_test.sh passes. (5) tests/events_test.sh passes.
