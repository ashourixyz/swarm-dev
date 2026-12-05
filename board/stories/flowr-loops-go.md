---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [flowq-py-time-text, helpers-shared, helpers-flow-queues]
needs: flowq-py-time-text (helpers-flow-queues, no PR yet): pyfmt's FromISO, NaiveAware, Timestamp, LocalDate and FromTimestamp, and pytext's Text, Lines and Strict. report.PRKey, AgentName and StepUp and eventsoutcome are on main; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [internal/reviewloops/loops.go, internal/reviewloops/lines.go, internal/reviewloops/loops_test.go, internal/reviewloops/testdata/loops.json]
estimate_lines: 340
easy: false
---

# Go that nothing runs yet: review_loops' builds, rounds and step-ups per story PR

Needs LocalDate from flowq-py-time-text. report.PRKey, AgentName and StepUp and eventsoutcome are on main. A new rules package internal/reviewloops, as flow_review_loops.py:10-164, over the lines and rows the section hands it:
- the event lines: a Z time read as strptime's %Y-%m-%dT%H:%M:%SZ, a review line once per PR it hands over, a review-finished line by its verdict=, each PR's slug from rows and review lines; each builder's models from agents.tsv's builder lines; a step-up as (trigger, from, to, ok or failed) as step_up says; the lines by slug, an agent line by its cut name;
- loops(): one loop per build, as :56-142 says (rounds opened by review-agent starts, closed by a findings tell, a findings step-up, or the review or merge after the last tell; decline-only lines and their round count since the story line; step-ups on the round open or last closed; held, merged and the verdict; each start and step-up taking the next model; a merge line ending the loop);
- the rounds per PR, each build after the rounds of the builds on it before, and each finding with a round given to the last build whose rounds hold it.
One story, though it runs past 300 lines: the epic's 3-deep chain cap leaves no room to split it into two chained stories before its switch and flow's runner switch. A Go table pins each case to what python3 printed, recorded once into internal/reviewloops/testdata/loops.json, so the test starts no python3 and outlives the .py; the PR shows that python3 run. Cases: every fixture story of tests/flow_review_loops_test.sh (s-loop to s-mm, the decline-only, verdict and deferred sets).

**Done when:**
- (1) The table test passes. (2) On a worktree copy without .git it goes red when a decline-only line's round count ignores the loop's base, when a findings step-up resumed after a partway failure opens a new round, when a merge line does not end its loop, and when a finding goes to the first build on its PR. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing, and go vet ./..., go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
