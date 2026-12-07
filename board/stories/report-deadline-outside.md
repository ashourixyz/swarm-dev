---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [next-tests-outside, foundation-exit, port-lead-queue-agents]
needs: next-tests-outside: it rewrites tests/report_deadline_test.sh's two next checks and moves its docs/port/tests.tsv row to port-status (shared file).; the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [tests/report_deadline_test.sh:report_start to report_skipped checks, tests/report_deadline_test.sh:status wrappers check, tests/report_deadline_test.sh:status TERM check]
estimate_lines: 240
easy: false
---

# report_deadline_test.sh's status checks drive swarm.sh status from outside

Needs next-tests-outside, which rewrites tests/report_deadline_test.sh's next checks and moves its row to port-status, still lib. P2 step 1, tests only. The other checks source bin/lib/merge.sh and call report_start, report_read, report_skipped and status_reads, which status-switch deletes. Rewrite them through `swarm.sh status`, with SWARM_REPORT_SECONDS set and slow herdr, gh, git and claude stubs, reading stdout, the last skipped line and TMPDIR: a read in time keeps its output and leaves no skip file (:44-48); a read cut at the report's deadline, not at REPORT_SECONDS from its own start (:52-60); a section due after the deadline skipped at once, its heading saying so (:65-67); the skipped line naming each cut read once, in order, as report_wrappers names it (:69, :156); no skip file left once status ends (:70, :85). New check: a TERM to status during the herdr agent list status makes itself (a stub that execs a 37 s sleep, its pid noted) makes status exit 143 within 2 s and leave no skip file, and the stub is gone by the report's deadline. On the bash, within's alarm ends it at the deadline, since the TERM reaches status alone; on the Go, status-signals-go's catch kills it at once. Both pass the check. Keep as they are: the within signal checks (:91-111) and report_read with no report_start (:89), which test bash that next-arms' `_next-reads` and lqa-arms' `_lead-reads` keep, and the $( ) checks (:72-84), which go with report_skipped in status-switch. Keep each check's name and the timing slack (:9-12).

**Done when:**
- (1) The rewritten checks and the TERM check pass on the bash, and the file calls report_start, report_skipped and status_reads only in the $( ) checks it keeps. (2) On a worktree copy without .git: the cut check goes red when report_read bounds a read by REPORT_SECONDS from its own start; the skipped-line check when a read cut twice is named twice; the TERM check when status_report sets no EXIT trap (the skip file is left). The PR quotes the FAIL lines. (3) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
