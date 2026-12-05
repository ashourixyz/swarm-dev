---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [flowq-body-fixture, flowq-rows-scene, helpers-shared-base, helpers-shared-sections]
needs: flowq-body-fixture: flow_body and the test-map row. flowq-rows-scene: flow_rows_scene, the agents.tsv builders and gh stub that give flow its rows.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [tests/diff_fixtures_flow_idle_slots.sh, tests/speed_list.txt:flow_idle_slots line]
estimate_lines: 130
easy: false
---

# Tests-only: idle_slots' flow fixtures, clean on the Python before its port

Needs flow_body from flowq-body-fixture and flow_rows_scene from flowq-rows-scene. Tests only, so idle-switch's PR holds only the Go, the deletion and the rows. tests/diff_fixtures_flow_idle_slots.sh holds fx_flow_idle_slots (`swarm.sh flow --since <day> --until <past day>` with SWARM_FLOW_SECTIONS=idle_slots, TZ in FX_ENV, over flow_rows_scene with the board idle_slots reads: a git repo, names and dates pinned, with state files, briefs, a draft epic, a held story and a story readied by a status commit; --until is past, so clock.Real() does not set hi) and fx_flow_idle_slots_body (flow_body over the same inputs, SWARM_ROWS in FX_ENV). On the bash both trees run flow_idle_slots.py, so both are clean here; idle-switch's PR then compares the Python on its base with the Go on its head. tests/speed_list.txt gains flow_idle_slots.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> fx_flow_idle_slots fx_flow_idle_slots_body is clean, and fx_flow_idle_slots' stdout holds an epic row with idle minutes above 0 and the all row; the PR quotes them. (2) On a worktree copy without .git with flow_idle_slots.py taking a held story as waiting, fx_flow_idle_slots differs from main; the PR quotes the diff. (3) tests/speed_run.sh runs the flow_idle_slots line. (4) scripts/select-tests.sh --run passes.
