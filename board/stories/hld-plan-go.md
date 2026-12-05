---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-lists-go, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-lists-go: SlugList and FMList; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/hld/plan.go, internal/hld/plan_test.go]
estimate_lines: 260
easy: false
---

# Go answers whether an HLD is due for planning and whether its last section is its epics

A package with no caller yet, in its own file so it builds beside hld-go. Uses SlugList and FMList from board-lists-go. Add internal/hld/plan.go: hld_due, hld_epics, hld_planned, hld_resumable and hld_resuming (bin/lib/board.sh:2363-2445), and epics_last with hld_top, hld_lines and epic_links (:2454-2479). next, waiting_on_user and hld_blocked keep calling these (:629, :681, :2403, :2442, :2850-2852), and plan_head needs them (:2497), so this is their one Go copy: hld-switch forwards bash to it and grants-port wires it into plan-pr-go. hld_resumable reads the HLD_MARKER file and the events log's conduct and finish lines through iface.Store. BOARD_IN_REPO comes in as a value. Package-level names start with plan or due, so they do not clash with hld-go's.

**Done when:**
- `go test ./internal/hld/` passes, with cases: an agreed HLD with no epics (plan) and with planned: set (finish), a board outside the repo with a resumable marker (plan) and with a started conductor (none), a draft HLD, epics_last true and false, and hld_top stripping the planned: line. The PR body shows FAILs from a worktree copy where hld_resumable ignores a finish line in the events log, and where epics_last accepts a line after the epics list.
