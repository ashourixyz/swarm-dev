---
kind: code
status: blocked
epic: port-story
risk: high
port: true
depends_on: [frame-start-fields, frame-board-fields, frame-report-fields, usage-estimate-binary, readers-exit, port-agent-starts]
needs: frame-start-fields, frame-board-fields, frame-report-fields and usage-estimate-binary: binary_run's exports and frame.go's fields as they leave them; each edits both first.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/binary.sh:binary_run exports, cmd/swarm/frame.go:frame fields, cmd/swarm/frame_test.go:story fields case, tests/binary_dispatch_test.sh:story fields check]
estimate_lines: 140
easy: false
---

# binary_run hands the binary the project brief's path, STARTS_PER_REVIEW and CAP_ROUND

Needs frame-start-fields, frame-board-fields, frame-report-fields and usage-estimate-binary: binary_run's exports and frame.go's fields as they leave them. binary_run exports SWARMDEV_PROJECT_BRIEF (bin/swarm.sh:478), SWARMDEV_STARTS_PER_REVIEW (bin/lib/build.sh:1066) and SWARMDEV_CAP_ROUND (bin/lib/build.sh:1470), and cmd/swarm/frame.go reads them. Bash computes and keeps the one copy (review_agent, review_round_line, review_brief and lifecycle.sh:4970-5047 still read the two numbers); the Go only reads. Each accessor fails when its field is unset, and the two numbers also when not a whole number, as frame-start-fields' accessors do; an empty brief path is a value. No output changes. Everything else the epic's entries need is in the frame already or in Go (frame-start-fields, frame-board-fields, frame-report-fields, internal/frontmatter on main, base-port). risk high: every binary entry runs through binary_run.

**Done when:**
- (1) go test ./cmd/swarm/ has a case reading each field, and cases where each accessor fails on an unset field and each number on '2x'. (2) tests/binary_dispatch_test.sh's wrapper-fixture check shows each reaches the binary, the brief's path also when no brief file exists. (3) On a worktree copy without .git, FAIL lines with binary_run dropping SWARMDEV_CAP_ROUND, and with the STARTS_PER_REVIEW accessor defaulting to 0 instead of failing; quoted. (4) The speed job's rows are within bounds, and scripts/select-tests.sh --run passes.
