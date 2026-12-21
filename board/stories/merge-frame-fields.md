---
kind: code
status: blocked
epic: port-review-agent
risk: high
port: true
depends_on: [story-frame-fields, writer-frame-fields, frame-start-fields, frame-board-fields, frame-report-fields, usage-estimate-binary, readers-exit, port-story]
needs: story-frame-fields, writer-frame-fields, frame-start-fields, frame-board-fields, frame-report-fields and usage-estimate-binary: each edits binary_run's exports (and the first five frame.go's fields) first.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/binary.sh:binary_run exports, cmd/swarm/frame.go:frame fields, cmd/swarm/frame_test.go:merge fields case, tests/binary_dispatch_test.sh:merge fields check]
estimate_lines: 80
easy: false
---

# binary_run hands the binary the two merge numbers the review brief quotes

Needs story-frame-fields, writer-frame-fields, frame-start-fields, frame-board-fields, frame-report-fields and usage-estimate-binary: each edits binary_run's exports, and the first five frame.go's fields, first (a shared touches part). review_handoff's text quotes MERGE_CI_SECONDS in minutes and MERGE_BASE_ROUNDS (bin/lib/merge.sh:3,10). The brief quotes the bare constant, not ${SWARM_MERGE_CI_SECONDS:-...}, which is merge's own wait (bin/lib/merge.sh:165,741,1464,2039). binary_run exports SWARMDEV_MERGE_CI_SECONDS and SWARMDEV_MERGE_BASE_ROUNDS from the bare constants, beside STARTS_PER_REVIEW and CAP_ROUND (bin/lib/binary.sh:520-521); cmd/swarm/frame.go reads them, failing on an unset field or a number that is not whole, as story-frame-fields' accessors do (cmd/swarm/frame.go:90-91). bash keeps the one copy; merge.sh is not edited. No output changes. risk high: every binary entry, merge's _ci-gate among them, runs through the changed binary_run.

**Done when:**
- (1) go test ./cmd/swarm/ reads both fields and fails on each when unset and on '2x'. (2) tests/binary_dispatch_test.sh's wrapper-fixture check shows both reach the binary as 1800 and 3, and still 1800 with SWARM_MERGE_CI_SECONDS=5 set. On a worktree copy without .git it goes red with the export reading SWARM_MERGE_CI_SECONDS; the PR quotes the FAIL line. (3) The speed job's rows are within bounds; go test ./..., the layer checks and scripts/select-tests.sh --run pass.
