---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/collected/collected.go, internal/collected/collected_test.go, scripts/test-map.tsv:internal/collected row]
estimate_lines: 150
easy: false
---

# Go that nothing runs yet: report_collected's rule, and the list of reports nobody collected

Refs https://github.com/ashourixyz/swarm-dev/issues/1524. next misses a conductor that has reported when its herdr read is cut at the 30-second limit (kc-co-google's reviewed PRs waited six hours on 2026-12-07). New rules package internal/collected, with no caller: next-uncollected-line and drive-entry-go call it. Collected(name, report time, events rows) is report_collected (bin/lib/merge.sh:2069-2080) rule for rule: an ok close of the conductor at or after the report's time, a close-when-idle line saying it closed it, or, with tried, any close. Uncollected(reports, events) lists each `.swarm/conduct-<epic>.report.md` with no such line; the caller passes the reports' names and times. next-conduct-go (port-next) takes this package in place of writing its own ReportCollected. No behaviour changes.

**Done when:**
- (1) go test ./internal/collected/ passes with cases: a report and no close; a report with an ok close after it; an ok close before it (a previous run's); a refused close (uncollected, and collected with tried); a close-when-idle closed line; the backlog conductor's report. (2) Its cases are recorded from report_collected's answers on the same rows (the PR says how). (3) go test -v ./internal/layers/ passes: the package starts no process and touches no file. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
