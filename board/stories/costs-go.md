---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [board-lists-go, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-lists-go: SlugList and StoryDeps; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/graph/costs.go, internal/graph/costs_test.go, internal/graph/testdata/costs/]
estimate_lines: 180
easy: false
---

# The costs readers and the money walk are Go

risk high and listed for the user: merge's money hold runs money_walk and costs_money through pr_held (bin/lib/merge.sh:470-475, board.sh:1984). A package with no caller yet. Uses SlugList and StoryDeps from board-lists-go. Add internal/graph/costs.go: costs_money (bin/lib/board.sh:1956), a silent yes or no that ignores epics; costs_value (:1966), which prints a value and succeeds even for none or unreadable; and money_walk (:2671), a stacked money hold. They keep two contracts, never one. Go testdata records the bash's outputs, so the tests outlive the bash. Package-level names start with costs or money: board-lists-go and graph-go add files to the same package.

**Done when:**
- `go test ./internal/graph/` passes, with stdout and status cases for each: a story with costs missing, none, money, an unknown value and an unreadable file; an epic with costs; a stacked money hold two deep. The PR body shows FAILs from a worktree copy where costs_money counts an epic, and where money_walk stops one level early.
