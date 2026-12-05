---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [flowq-body-fixture, helpers-shared, helpers-flow-queues]
needs: flowq-body-fixture (helpers-flow-queues, no PR yet): flow_body and its way of building the 12 context arguments. flow_report.py and tests/diff_run.sh are on main; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [tests/diff_fixtures_flow_runner.sh]
estimate_lines: 120
easy: false
---

# Tests-only: a fixture helper that runs flow's section runner over hand-written inputs on both trees, for each section's failing fixture

Needs flow_body from flowq-body-fixture; flow_report.py and tests/diff_run.sh's FX_CMD and FX_ENV are on main. Tests only. Each section switch here needs a fixture where its Python raises, so the Go is shown to fail through in.Fail with today's `error: <name>: <message>` line and exit 1. Two things stop the existing helpers doing it. flow_body cannot fail by design: it drops the runner, so the base's traceback and exit 1 meet the head's ExitReported (flowq-body-fixture). And `swarm.sh flow` rebuilds its rows from agents.tsv through outcomes (bin/lib/reports.sh:504), which writes every column and a whole-number tells_findings, so a raise that only a rows file reaches (a missing column, an empty count) cannot be reached through it.
tests/diff_fixtures_flow_runner.sh (new) holds flow_runner [<name>...] [-- <since> <until> <epic>]. It sets FX_CMD to run flow's section runner with flow_report.py's 12 context arguments over the fixture's own project, and FX_ENV's SWARM_ROWS, SWARM_DEPS, SWARM_STORIES and the rest, as flow_sections sets them. It builds the 12 arguments as flow_body does, through flow_body's own function for them where it has one, so the two cannot drift. On a tree with bin/lib/flow_report.py it runs `python3 bin/lib/flow_report.py <args> <names>`. On one without, it runs `swarm.sh _flow-sections <args> <names>` (flowr-runner-go's entry). flowr-runner-switch's differential run is the first to take that form. It keeps the runner's `## <name>` lines and its exit. So a section that raises shows `## <name>`, `error: <name>: <message>` and exit 1 on both trees: the base runs the .py, and the head runs the Go through the runner's run_go. Only the base prints Python's traceback on stderr, which each switch's allow entry names (P14).
A self fixture, fx_flow_runner_self, runs flow_runner over `epic_totals merges` with an ordinary rows file and an events.tsv, both hand-written, and makes no gh call.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> fx_flow_runner_self is clean. Its stdout holds `## epic_totals` and its header row, a blank line, then `## merges` and its tables, and its exit is 0. The PR quotes them. (2) On a worktree copy without .git whose bin/lib/flow_epic_totals.py starts with `raise RuntimeError("boom")`, tests/diff_run.sh with that copy as the base and this branch as the head goes red on fx_flow_runner_self. The copy's stdout holds `error: epic_totals: boom`, merges' tables still follow it, and its exit is 1. The PR quotes the diff. (3) shellcheck passes over tests/diff_fixtures_flow_runner.sh, and scripts/select-tests.sh --run passes.
