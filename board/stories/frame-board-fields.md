---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/binary.sh:binary_run exports, cmd/swarm/frame.go:frame fields, cmd/swarm/frame_test.go:board fields case]
estimate_lines: 90
easy: true
---

# binary_run hands the binary the board's path in the repo and whether the board is in the repo

pr_hld branches on BOARD_IN_REPO (bin/swarm.sh:512) and board_rel (:506), and the frame passes neither (bin/lib/binary.sh:384-391). Deriving them in Go would copy bash's rule while the frame keeps it. port-frame (after this epic) moves the frame. So binary_run exports SWARMDEV_BOARD_IN_REPO (0 or 1) and SWARMDEV_BOARD_REL (board_rel's output) beside SWARMDEV_BOARD, every run, empty values included, and cmd/swarm/frame.go reads them into the frame. bash computes both; the Go only reads. No command output changes.

**Done when:**
- `go test ./cmd/swarm/` has a case reading both fields. tests/events_test.sh and tests/binary_wrapper_test.sh pass. A wrapper-fixture test shows both reach the binary for a board at the root (empty, 1), a board in a subdir (`docs/`, 1) and a board outside the repo (full path, 0). The PR body shows a FAIL from a worktree copy where binary_run drops SWARMDEV_BOARD_IN_REPO.
