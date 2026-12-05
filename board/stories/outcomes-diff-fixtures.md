---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing: tests only, against the bash.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [tests/diff_fixtures_outcomes.sh, tests/speed_list.txt:outcomes line]
estimate_lines: 250
easy: false
---

# Tests-only: differential fixtures for swarm.sh outcomes, and for flow over outcomes' rows, that reach every rule of outcomes_rows.py and outcomes_join.py

Tests only. New tests/diff_fixtures_outcomes.sh, so each outcomes port has an oracle before it lands. A helper outcomes_scene builds one project:
- agents.tsv builders: an escalate build, a step-up pair, a retry, a name cut at 32 characters, a build with no session log;
- session logs under claude-config/projects that name pulls, one with a subagents/ folder, and an archived .jsonl.gz under .swarm/sessions;
- events.tsv: tells of each kind, close:<cause>, escalate, dialog, reset, drop, a step-up, review, review-agent and review-agent:next, unblock, conduct, report, a refused tell, a time that does not parse;
- findings.tsv: fixed, declined and escaped rows, and one kind fixed on 3 PRs today;
- a board git repo whose stories go ready and blocked, and where a merge deleted a `checks: <kind>` story. Its commits pin git's names and dates.
FX_GH answers the per-story `gh pr list --head` and rework's merged search; SWARM_DASH_NOW pins today. Fixtures: fx_outcomes, fx_outcomes_since (--since, which bounds rework), fx_outcomes_gh_down (every gh call fails), and fx_outcomes_flow. flow reads outcomes_report too (bin/lib/reports.sh:504), and diff_fixtures_flow.sh's fx_flow_sections runs on a project with no agents.tsv, so it never reaches it. fx_outcomes_flow runs `swarm.sh flow --since <day>` over outcomes_scene with SWARM_FLOW_SECTIONS naming sections that read outcomes' rows; the PR names them, and FX_CALLS names their gh calls. tests/speed_list.txt gains outcomes. Later fixtures (dataset's, the body fixtures) reuse outcomes_scene.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> fx_outcomes fx_outcomes_since fx_outcomes_gh_down fx_outcomes_flow is clean, and each fixture names its gh calls in FX_CALLS. (2) fx_outcomes' stdout holds a recurring block line with its check story and day, a held_min and a ready_wait_min value, a time_in_state split, a rework 1 and a rework 0, a step-up close_cause and a subagent cost; fx_outcomes_flow's stdout holds a value from a row. The PR quotes those lines. (3) On a worktree copy without .git, fx_outcomes and fx_outcomes_flow go red against main when outcomes_join.py's held() always returns "0". The PR quotes the diff. (4) tests/speed_run.sh runs the outcomes line. (5) scripts/select-tests.sh --run passes.
