---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [flowq-body-fixture, flowq-rows-scene, helpers-shared-base, helpers-shared-sections]
needs: flowq-body-fixture: flow_body and the test-map row. flowq-rows-scene: flow_rows_scene, the agents.tsv builders and gh stub that give flow its rows.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [tests/diff_fixtures_flow_ci_health.sh, tests/speed_list.txt:flow_ci_health line]
estimate_lines: 160
easy: false
---

# Tests-only: ci_health's flow fixtures, clean on the Python before its port

Needs flow_body from flowq-body-fixture and flow_rows_scene from flowq-rows-scene. Tests only, so cih-switch's PR holds only the Go root, the deletion and the rows. tests/diff_fixtures_flow_ci_health.sh holds fx_flow_ci_health (`swarm.sh flow --since <day> --until <past day>` with SWARM_FLOW_SECTIONS=ci_health over flow_rows_scene) and fx_flow_ci_health_body (flow_body over the same inputs, SWARM_ROWS in FX_ENV). Both answer ci_health's gh calls with a stub built as tests/ci_health_test.sh's is, handed to flow_rows_scene's FX_GH, name those calls in FX_CALLS, keep the gh cache under ROOT, and set SWARM_DASH_NOW and TZ. On the bash both trees run flow_ci_health.py, so both are clean here; cih-switch's PR then compares the Python on its base with the Go on its head. tests/speed_list.txt gains flow_ci_health.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> fx_flow_ci_health fx_flow_ci_health_body is clean, each names its gh calls in FX_CALLS, and fx_flow_ci_health's stdout holds the health row, a trend row and a flaky test row; the PR quotes them. (2) On a worktree copy without .git with flow_ci_health.py counting a cancelled run as red, fx_flow_ci_health differs from main; the PR quotes the diff. (3) tests/speed_run.sh runs the flow_ci_health line. (4) scripts/select-tests.sh --run passes.
