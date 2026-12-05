---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [go-report-merged, go-report-findings, helpers-shared-base, helpers-shared-sections]
needs: go-report-merged (helpers-shared-gh-cache, https://github.com/ashourixyz/swarm-dev/pull/1250, itself over https://github.com/ashourixyz/swarm-dev/pull/1227, https://github.com/ashourixyz/swarm-dev/pull/1242 and https://github.com/ashourixyz/swarm-dev/pull/1249): report.MergedPRs, with report.GH and the gh cache it takes. go-report-findings (https://github.com/ashourixyz/swarm-dev/pull/1228): report.FindingRows. ReworkFrom, ReworkOf, ReworkSettled and ReworkDays are on main (internal/report/rework.go).; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/outcomesjoin/rework.go, internal/outcomesjoin/rework_test.go]
estimate_lines: 200
easy: false
---

# Go that nothing runs yet: outcomes_join.py's rework column

Needs MergedPRs from go-report-merged and FindingRows from go-report-findings. Go that nothing runs yet (P10; oj-switch switches it). internal/outcomesjoin gains the rework column, rule for rule (:247-272, :292-296):
- the judged PRs: merged builds with a merge time that parses, from ReworkFrom(SWARM_REWORK_SINCE, passed in) on;
- MergedPRs over their days, to REWORK_DAYS + 1 after the last, and the stderr line when gh fails;
- the PRs cut by the oldest PR of a gh list at its limit;
- ReworkOf over the escaped findings;
- each row's value: 1 once reworked, 0 once REWORK_DAYS have passed, empty on an unmerged PR, an earlier build on the same PR, a cut PR or a gh failure.
gh is reached only through what MergedPRs takes. A Go test over a scripted gh and a cache folder, as go-report-merged's test has, pins each case in a Go table to outcomes_join.py's column, so it starts no python3: a reworked PR, one inside REWORK_DAYS, one before the window, one older than a full list's oldest, two builds on one PR, gh down.

**Done when:**
- (1) The Go test passes over those cases, each value as the Python gave it; the PR quotes the run. (2) On a worktree copy without .git it goes red when a 0 is written inside REWORK_DAYS, and when both builds on one PR get the value. The PR quotes the FAIL lines. (3) go test ./... and scripts/select-tests.sh --run pass.
