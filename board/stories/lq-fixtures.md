---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [flowq-body-fixture, helpers-shared-base, helpers-shared-sections]
needs: flowq-body-fixture: flow_body and the test-map row.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [tests/diff_fixtures_flow_lead_queue.sh, tests/speed_list.txt:flow_lead_queue line]
estimate_lines: 120
easy: false
---

# Tests-only: lead_queue's flow fixtures, clean on the Python before its port

Needs flow_body from flowq-body-fixture. Tests only, so lq-switch's PR holds little beyond the deletion. tests/diff_fixtures_flow_lead_queue.sh holds fx_flow_lead_queue (`swarm.sh flow --since <day> --until <past day>` with SWARM_FLOW_SECTIONS=lead_queue, TZ in FX_ENV, over a fixture project with a config with merge = agent, state files, a story a commit deleted and its events; --until is past, so clock.Real() does not set stop) and fx_flow_lead_queue_body (flow_body over the same inputs, SWARM_AGENT_NAME_MAX=20 in FX_ENV). On the bash both trees run flow_lead_queue.py, so both are clean here; lq-switch's PR then compares the Python on its base with the Go on its head. tests/speed_list.txt gains flow_lead_queue.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> fx_flow_lead_queue fx_flow_lead_queue_body is clean, and fx_flow_lead_queue's stdout holds a day row, a no-agent row and the closing row; the PR quotes them. (2) On a worktree copy without .git with flow_lead_queue.py's closing row counting a no-agent item, fx_flow_lead_queue differs from main; the PR quotes the diff. (3) tests/speed_run.sh runs the flow_lead_queue line. (4) scripts/select-tests.sh --run passes.
