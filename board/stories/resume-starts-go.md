---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [runner-calls-go, start-fixtures, readers-exit]
needs: runner-calls-go: iface Starts and Panes. start-fixtures: tests/diff_fixtures_start.sh's herdr stub functions.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/resumestart/resumestart.go, internal/resumestart/resumestart_test.go, cmd/swarm/resume_start.go, bin/ported/_resume-start, bin/lib/lifecycle.sh:restart_resume start, bin/lib/lifecycle.sh:upgrade_one start, docs/port/sites.tsv:time_ns rows, tests/diff_fixtures_resume_start.sh, tests/nopy_list.txt:resume_start_body line, scripts/test-map.tsv:internal/resumestart row]
estimate_lines: 250
easy: false
---

# restart and upgrade reopen a session through the binary

Uses runner-calls-go's Starts and Panes and start-fixtures' herdr stub. restart_resume (bin/lib/lifecycle.sh:1289-1303) and upgrade_one (:6923-6932) run their own `herdr agent start --resume` and `herdr pane report-agent`, each with a python3 time_ns seq. Rules package internal/resumestart: Report (report-agent with the time from internal/clock as its --seq; the one Go copy, which start-agent-go reuses for a fresh start) and Reopen (herdr agent start --kind claude --resume <id> <flags>): restart's form tries twice with nap 3, closes the pane and dies on the second failure, and a refused report closes the pane and dies; upgrade's form tries once with its --timeout and only warns on a refused report. Every message as today. Entry `_resume-start restart|upgrade <name> <pane> <session> <timeout-ms> <flags-file> <argv-file>`, the flags and resume argv one per line; both bash sites become one binary_run line each, and the two python3 time_ns sites go (P13). restart's and upgrade's orchestration stays bash for port-close and port-upgrade. A body fixture tests/diff_fixtures_resume_start.sh calls start-fixtures' stub functions.

**Done when:**
- (1) tests/restart_test.sh and tests/upgrade_test.sh pass. (2) tests/diff_run.sh is clean on tests/diff_fixtures_resume_start.sh: a restart that reopens its session, one whose first start fails and second succeeds, one refused twice, one whose report is refused, and an upgrade whose report is refused; tests/nopy_test.sh passes with `resume_start_body python3 awk sed perl`. (3) On a worktree copy without .git, the fixture differs with restart's second try dropped and with a refused report not closing the pane; the PR quotes both. (4) internal/layers' deadline check passes.
