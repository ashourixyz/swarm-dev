---
kind: code
status: blocked
risk: high
port: true
epic: port-board-readers
depends_on: [frame-board-fields, merge-reader-fixtures, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: frame-board-fields (the board fields the frame hands Go); merge-reader-fixtures (the fixtures board_read and merge_read are checked against); board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/epicguard/reader.go, internal/epicguard/reader_test.go, cmd/swarm/epic_reader.go]
estimate_lines: 240
easy: false
---

# The epic guard's Reader is implemented in Go, in place of bash's board_read and merge_read callbacks

From the plan's codex review. epic-ticket-go and stage-gate-go define a Reader interface (Base, Head, From, Ref; absent versus failure), but nothing implements it. epic-guard-switch cannot hand the existing bash callbacks `board_read` and `merge_read` to Go through `binary_run`, because they read bash-local state (`wt`, `changes`, `head`, `base` and the pinned file list). This story ports those two readers: it implements Reader over the store and the repo interface, takes the state they read as explicit inputs from the frame (frame-board-fields), and keeps absent and failure apart as the interface says. No caller yet: epic-guard-switch wires it in.

**Done when:**
- The Go Reader gives the same answers as `board_read` and `merge_read` on every merge-reader-fixtures case, absent and failure kept apart.
- A read that fails (a git error, a file it cannot open) returns failure, never absent, and a test shows it.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
