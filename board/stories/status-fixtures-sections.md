---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_status.sh, scripts/test-map.tsv:tests/diff_fixtures_status.sh row]
estimate_lines: 270
easy: false
---

# Differential fixtures for status's No agent, Agents fallbacks, Waiting on you, Next and its deadline cases

Needs no story. Tests only: new tests/diff_fixtures_status.sh, running `swarm.sh status` and `status --all`. The Agents rows are status-agents-binary's fixtures, so none here. Cases: outside herdr (both not-checked lines); HERDR_ENV=1 with herdr giving no agent list; an agent list and no pane list; a no-agent: line and a step-up failed: line as status rewrites them; an upgrade under way (the Upgrade block); Waiting on you with a question row (a LEAD_STUCK prompt row past question_minutes, herdr's list still showing the agent stopped, a session log with no work since), blocked stories counted without --all and listed with it, and nothing waiting; Next with an idle: line, and the step's own epic with none; a ready backlog story with no build, so Next's idle lines take the backlog conductor's name (idle_warned's backlog argument, bin/lib/board.sh:908), which status-switch's Go reads from the frame; the section-budget case (one section's read slow, the later sections skipped, as tests/status_section_budget_test.sh builds it); the time-limit case (the deadline passed before Waiting on you: `Waiting on you: skipped (over 1 s)`, `Next: skipped (over 1 s)` and the last skipped line). A stub that sleeps sleeps far past the deadline, so both trees cut it alike. Its scripts/test-map.tsv row.

**Done when:**
- (1) tests/diff_run.sh --base origin/main is clean on the new fixtures, both trees bash. (2) On a worktree copy without .git, tests/diff_run.sh against the unbroken tree reports the blocked fixture's difference with the blocked filter dropped (status_report's `--all` branch), and the budget fixture's with report_due always true. The PR quotes both. (3) scripts/select-tests.sh --run passes.
