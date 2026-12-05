---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [flowq-rows-scene, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: flowq-rows-scene: flow_rows_scene, whose outcomes rows reach the rows sections; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_flow_cmd.sh, tests/speed_list.txt:flow_lead line]
estimate_lines: 160
easy: false
---

# Tests-only: differential fixtures for flow's own rules: its flags and dates, no agents log, the lead session and --no-cache

Needs flow_rows_scene from flowq-rows-scene. Tests only. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
The planned flow fixtures run good flags over a scene. flow_report's own rules (bin/lib/reports.sh:487-509) have no oracle. New tests/diff_fixtures_flow_cmd.sh:
- fx_flow_args: --since 2026-02-30, --until 9999-12-31, --since 2026-13-01, a bad --epic, a flag with no value and an unknown flag: each exit 1 with FLOW_USAGE;
- fx_flow_no_agents: no agents.tsv, so the rows are empty, with SWARM_FLOW_SECTIONS naming two sections split by two spaces;
- fx_flow_lead: HERDR_ENV=1 and HERDR_PANE_ID set, FX_HERDR answering `herdr agent list` with that pane's agent_session, over a section that counts the lead's session (the PR names it); a second case whose agent list is not JSON gives no lead;
- fx_flow_no_cache: --no-cache over flow_rows_scene, so the gh cache is read from gh again and rewritten.
tests/speed_list.txt gains flow_lead.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> fx_flow_args fx_flow_no_agents fx_flow_lead fx_flow_no_cache is clean, and each fixture names its gh and herdr calls.
- (2) fx_flow_lead's stdout differs from the same run with HERDR_ENV unset in the lead's row. The PR quotes both.
- (3) On a worktree copy without .git, fx_flow_args goes red against main when the python3 date check is dropped, and fx_flow_lead goes red when flow_report passes no lead. The PR quotes the diffs.
- (4) scripts/select-tests.sh --run passes.
