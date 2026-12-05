---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-lists-go, finished-binary, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-lists-go: SlugList, FMList, StoryDeps; finished-binary: internal/finished and iface.GitCall's Stdin, for epic_planned's history; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/graph/graph.go, internal/graph/graph_test.go, internal/graph/testdata/graph/]
estimate_lines: 340
easy: false
---

# The story and epic graph readers are a Go package

A package with no caller yet. Uses SlugList, FMList and StoryDeps from board-lists-go, and finished-binary's internal/finished for epic_planned's finished history. Add internal/graph/graph.go: open_item, has_child_epics and epic_after_only (bin/lib/board.sh:2862-2875) with epic_planned and epic_deleted_here (:315, :446), whose deleted-story history comes from internal/finished, reused and not copied, and from git through iface.Repo with a bound; open_deps and open_parents (:2901, :2934); blocked_why (:2912) with lead_blocked. Board listing goes through iface.Store.Glob, minus README.md. Go testdata records the bash's outputs on a fixture board, so the tests outlive the bash. Estimate raised to 340: splitting epic_after_only and its history from open_item puts one under the other, and the chain inside the epic would be 4 deep (board-lists-go, epic-after, graph, graph-switch). Package-level names other than the exported readers start with graph.

**Done when:**
- `go test ./internal/graph/` passes, with cases from the bash's recorded outputs: a CR line ending, a `#` comment in depends_on, a hand step (`operator:x`), parent loops, a split epic with an open child, an active epic with only after-lead stories after its code stories were deleted (committed, uncommitted, and on a board with no history). The PR body shows FAILs from a worktree copy where a done story counts as open, and where a deleted code story is not seen.
