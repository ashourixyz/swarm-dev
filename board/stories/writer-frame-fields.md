---
kind: code
status: blocked
epic: port-board-writers
port: true
depends_on: [frame-start-fields, frame-report-fields, frame-board-fields, usage-estimate-binary, readers-exit]
needs: frame-start-fields, frame-report-fields, frame-board-fields and usage-estimate-binary: bin/lib/binary.sh's binary_run exports, which each edits; cmd/swarm/frame.go's frame fields (all but usage-estimate-binary); frame-report-fields' accessor-fails-when-unset pattern.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/binary.sh:binary_run exports, cmd/swarm/frame.go:frame fields, cmd/swarm/frame_test.go:writer fields case, tests/binary_dispatch_test.sh:writer fields check]
estimate_lines: 90
easy: true
---

# binary_run hands the binary board_paths and the finding kind rule

Needs binary_run's exports as frame-start-fields, frame-report-fields, frame-board-fields and usage-estimate-binary leave them, and frame.go's fields as the first three leave them, with frame-report-fields' accessor-fails-when-unset pattern. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. handover reads board_paths (bin/lib/merge.sh:2585), and log-finding reads FINDING_KIND_RE and FINDING_KIND_MAX (bin/swarm.sh:465-466). Each keeps a bash reader: merge's board gates read board_paths, and load_config's demote_kinds check (:533) reads the kind rule until port-frame. So bash keeps the one copy. binary_run exports SWARMDEV_BOARD_PATHS (board_paths' lines, empty for a board outside the repo), SWARMDEV_FINDING_KIND_RE and SWARMDEV_FINDING_KIND_MAX on every run, and cmd/swarm/frame.go reads them, each accessor failing when its field is unset. board_paths runs builtins only, so no process start is added. Where board_paths is not defined (a harness that sources bin/lib/binary.sh alone), the export is left unset, and its accessor fails. No output changes.

**Done when:**
- (1) go test ./cmd/swarm/ reads each field, and each accessor fails on its field unset. (2) tests/binary_dispatch_test.sh's wrapper-fixture check shows SWARMDEV_BOARD_PATHS for a board at the root, in docs/ and outside the repo (empty), and both kind values. (3) On a worktree copy without .git, the dispatch check goes red with one export dropped; the PR quotes it. (4) go vet ./..., go test ./... and scripts/select-tests.sh --run pass.
