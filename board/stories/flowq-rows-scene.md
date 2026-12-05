---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [outcomes-diff-fixtures, helpers-shared-base, helpers-shared-sections]
needs: outcomes-diff-fixtures (helpers-reports, no PR yet): tests/diff_fixtures_outcomes.sh's outcomes_scene, with its agents.tsv builders, its board repo and the FX_GH stub that answers outcomes' gh calls.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [tests/diff_fixtures_flow_rows.sh]
estimate_lines: 150
easy: false
---

# Tests-only: a flow scene whose outcomes rows reach the rows sections, for their flow fixtures

Needs outcomes_scene from outcomes-diff-fixtures. Tests only. `swarm.sh flow` builds its rows from agents.tsv and calls gh through outcomes_report (bin/lib/reports.sh:504), so a flow fixture over a project with no builders runs the rows sections over no rows. tests/diff_fixtures_flow_rows.sh (new) holds flow_rows_scene, which builds outcomes_scene (one copy of the scene, not a second) and adds what the rows sections read: builds in two epics, one of them named all, a retried PR, two PRs whose phases tie, and a github.com PR dated in the window. Its FX_GH answers outcomes' calls and hands any other call to the stub a section's fixture names, that stub first; a call neither answers fails as gh does with no network. FX_CALLS names outcomes' calls. time_in_state, incidents, holds, idle_slots and ci_health's flow fixtures use it. fx_flow_rows_scene runs `swarm.sh flow --since <day> --until <past day>` over it with SWARM_FLOW_SECTIONS=time_in_state, and SWARM_DASH_NOW and TZ in FX_ENV.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> fx_flow_rows_scene is clean, and its stdout holds an all row and an epic row named all, each with prs above 0; the PR quotes them. (2) On a worktree copy without .git with outcomes_scene's builder lines left out of agents.tsv, those rows show prs 0; the PR quotes them. (3) scripts/select-tests.sh --run passes.
