---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [panes-screen-go, sessions-go, resend-pass-binary, helpers-shared-base, helpers-shared-report]
needs: resend-pass-binary (https://github.com/redscaresu/swarm-dev/pull/1230, open, helpers-shared-events): resend_pass running _resend-rows, and tests/diff_fixtures_resend.sh. panes-screen-go: internal/screen.UnsentBrief. sessions-go: internal/sessions.SessionID and TurnSince.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [cmd/swarm/resend_box.go, bin/ported/_resend-box, bin/lib/lifecycle.sh:resend_pass, bin/lib/lifecycle.sh:resend_pass comment, docs/port/sites.tsv:resend_pass row, tests/unsent_brief_test.sh:python3 stub, bin/swarm.sh:_resend-box in READ_ONLY_COMMANDS, tests/events_test.sh:_resend-box in RO_EXPECTED, tests/diff_fixtures_resend_box.sh, tests/nopy_list.txt:fx_resend_box_body line, tests/speed_list.txt:resend_box line]
estimate_lines: 170
easy: false
---

# resend_pass reads a paste left in the box through the binary

Needs UnsentBrief from panes-screen-go, and SessionID and TurnSince from sessions-go. It also needs resend_pass as resend-pass-binary leaves it (https://github.com/redscaresu/swarm-dev/pull/1230, open), which edits the same function. Entry _resend-box <agents.tsv> <name> <projects> <since> <slack> in cmd/swarm/resend_box.go reads the pane text on stdin, and exits 10, 11, 12 or 13 as the inline program at lifecycle.sh:5011-5018 does. resend_pass runs it in place of python3, and keeps its rc handling. Delete resend_pass's panes row in sites.tsv. Fix resend_pass's doc, which names panes.py's unsent_brief (lifecycle.sh:4878). tests/unsent_brief_test.sh's python3 stub crashes only a command that names unsent_brief (:45-50), so once the check runs the binary its crash check (:268-271) would fail. Move the crash onto the binary: a wrapper that SWARMDEV_BIN names, which fails _resend-box once while the crash file exists and runs the real binary otherwise. Marker bin/ported/_resend-box. _resend-box writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181).

**Done when:**
- (1) tests/diff_run.sh --base <base> is clean on resend-pass-binary's fixtures in tests/diff_fixtures_resend.sh, and on new ones in tests/diff_fixtures_resend_box.sh: a paste with a turn since, one with none, one with no session log (12), a submitted paste above the box. (2) The new fixtures go red on a worktree copy without.git with the Go reading a submitted paste as unsent. (3) tests/unsent_brief_test.sh passes, and its crash check goes red on a worktree copy without.git with the wrapper's crash removed. (4) tests/nopy_list.txt gains fx_resend_box_body with python3: it runs `swarm.sh _resend-box` on a pane with a paste and no turn since, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_resend-box, so both trees match. tests/nopy_test.sh passes. (5) tests/events_test.sh passes.
