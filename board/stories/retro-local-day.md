---
kind: code
status: blocked
epic: port-reports
fix: true
depends_on: [retro-port, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: retro-port: Go retro, whose WindowDay this changes; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/retro/reads.go:WindowDay, internal/retro/reads_test.go:WindowDay cases, internal/retro/testdata/reads.json:WindowDay case, tests/retro_findings_test.sh:local day check, tests/diff_fixtures_retro_cmd.sh:fx_retro_local_day, scripts/allow/stage-2/retro-local-day.md, docs/reference-logs.md:§ swarm.sh retro]
estimate_lines: 90
easy: true
---

# retro's window starts on the tag commit's day in local time, as the findings rows' days are

Needs retro's Go from retro-port. Folded from the v0.31.0 retro (2026-11-17) into the Go, after its command's port (P7). Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
This story file replaces the old board/stories/retro-local-day.md (status later, no epic: or fix:, 'Folded into the v0.32 Python rewrite'): the plan's write gives it epic: port-reports, fix: true and these Go touches, so the builder does not edit it. retro's window starts on the tag commit's day in the committer's timezone (`%cs`, bin/lib/reports.sh:568 before the port; the story cites :577). The findings rows carry local days, so the window can be a day off (#901, #903, #908). internal/retro's WindowDay reads `git log -1 --format=%ct` and takes that time's local date (report.LocalDay), so both the `from <day>` line and the open findings' since use it. The test is the story's own Done when case. A tag whose commit is dated 2026-11-18T01:00:00+13:00, run with TZ=UTC, and an out-of-scope decline dated 2026-11-17: the findings section lists it. With the change removed it does not. It goes in tests/retro_findings_test.sh and as fx_retro_local_day. internal/retro/testdata/reads.json's WindowDay case gets the new want, and says it no longer matches the bash. scripts/allow/stage-2/retro-local-day.md names the changed lines (P14). docs/reference-logs.md § swarm.sh retro says the day is local.

**Done when:**
- (1) The new check in tests/retro_findings_test.sh passes, and on a worktree copy without .git with the change removed it goes red. The PR quotes the FAIL line.
- (2) tests/diff_run.sh --base <base> <head> differs on fx_retro_local_day by exactly the lines scripts/allow/stage-2/retro-local-day.md names, and is clean on every other retro fixture.
- (3) The doc line in docs/reference-logs.md § swarm.sh retro says the window's day is the tag commit's local day.
- (4) go test ./... and scripts/select-tests.sh --run pass.
