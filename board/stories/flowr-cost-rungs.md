---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [flowq-py-numbers, helpers-shared, helpers-flow-queues]
needs: flowq-py-numbers (helpers-flow-queues, no PR yet): pyfmt's Median, P90, Round, G, Fixed and Int. report.StepUp, MergeTime and LocalDay are on main; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [internal/flowcost/rungs.go, internal/flowcost/rungs_test.go, internal/flowcost/testdata/rungs.json]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: cost's per-rung pairing, outcome and reach rules

Needs Round from flowq-py-numbers. report.StepUp, MergeTime and LocalDay are on main. A new rules package internal/flowcost, rungs.go, as flow_cost.py:77-95 and :114-175, over values the section hands it:
- StepUps: from events lines, the ok escalate lines `ok (<trigger>: <from> -> <to>)` whose local day is in the window, every step-up's times by slug, trigger and from, the story lines' times and the held, escalated and close:impossible lines' times;
- Paired: newest step-up line first, each takes the newest row not yet taken whose close_cause is step-up:<trigger>, whose model is from and whose next row's is to, started that local day or the day before;
- Ended: merged, lead, failed or open, as :130-152 says;
- Reach: per rung, lowest first by the model rank (haiku, sonnet, opus, fable, then others by name), the builds in the window that reached it and their share, rounded half to even.
Rung tokens stay in the section, since they need the role table's sessions. A Go table pins each case to what python3 printed, recorded once into internal/flowcost/testdata/rungs.json, so the test starts no python3 and outlives the .py; the PR shows that python3 run. Cases: tests/cost_test.sh's s-a to s-i, a step-up logged after midnight whose rung started the day before, two step-ups of one trigger, an unknown model and a step-up with no row yet.

**Done when:**
- (1) The table test passes. (2) On a worktree copy without .git it goes red when Paired takes the oldest row rather than the newest not taken, when a rung started two days before its step-up line pairs, and when a last row whose close_cause is step-up: reads as failed. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing, and go vet ./..., go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
