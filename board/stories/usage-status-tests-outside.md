---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: tests only.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [tests/usage_estimate_test.sh, tests/status_time_limit_test.sh:merge.sh source, tests/status_time_limit_test.sh:read count checks]
estimate_lines: 210
easy: false
---

# The usage estimate and status time-limit tests drive swarm.sh from outside, bar the fixed-clock cases

Tests only, against the bash; no file under bin/ changes. tests/usage_estimate_test.sh runs bin/lib/usage_estimate.py by its path with --now (:12,:44). Split it in two. (a) What a person sees moves to one `swarm.sh wait --lead 0` poll with usage_warn_percent set, over fixture session logs and a reading, reading the usage: line and LEAD_DIR's usage-at, usage-pending and usage-warned: calibrated and uncalibrated, a malformed reading warned at most once per --every, the warned week held, a message id logged twice counted once. These polls use the real clock, so each time sits clear of the week's edge. A case with a reading sets its reset days ahead. A case with none dates its turns a minute before the poll, and its week starts Monday 00:00 UTC, so when the run starts within 2 minutes of that edge, either side, it sleeps past it first. (b) The cases that need a fixed clock stay direct on usage_estimate.py, in one block: the reset boundary at 0.250 s and 0.100 s before it and 0.100 s after it, with the pending-to-warned move (:100-111), and the exact fractional estimates of the JSON form. usage-go puts them in Go tests and usage-estimate-binary deletes the block. tests/status_time_limit_test.sh sources bin/lib/merge.sh for REPORT_SECONDS and within (:40-41): write the bound as a constant with a comment, cap the run with perl's alarm, and rename the checks that name status_report.py to name the Agents rows' read.

**Done when:**
- (1) status_time_limit_test.sh sources no bin/lib/*.sh and names no bin/lib/*.py file. usage_estimate_test.sh names usage_estimate.py only in its fixed-clock block. (2) Both pass on the bash. (3) On a worktree copy without.git: the wait --lead cases go red with usage_estimate.py counting a message id twice and with it ignoring usage-warned's week; the status test's one-read check goes red when status_report.py's pane read ignores SWARM_REPORT_END.
