---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [board-lists-go, readers-exit, port-tell]
needs: board-lists-go: SlugList.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/reconcile/board.go, internal/reconcile/board_test.go, internal/reconcile/doc.go]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: reconcile_board's loop and pull, in internal/reconcile

Needs board-lists-go's SlugList for the prs: values, and reads the board's files as bash's board() lists them (bin/lib/board.sh:250: stories then epics, README.md skipped) through the store's folder listing. New internal/reconcile/board.go and doc.go, rule for rule from bin/lib/board.sh:3832-3966: Board walks each item in review, held or ready with prs:, as bash does: the no-prs: cases, the branch's merged PR, unread PRs, a closed PR back to ready (build cleared, or kept with each of bash's lines), a merged one put in review with its PRs (found:, kept:), the merged builds closed, the restack per merged story, the pull's due rule (has an upstream, else behind it; held after an unread PR or a kept build, with each stderr line), the pull's die, each merged item marked done, deleted or its state dropped with its event, the red mains cleared (never failing it), then the batch cleared and DropGone. Every read and action (Batch, PRState, BranchMerged, KeptBuild, MergedBuild, restack, pull, GreenMains, DropGone, the state writes, the state-only drops, the delete of an untracked merged item (state-drop-port's DeleteItem, bin/lib/board.sh:3944), events) is a func in its Deps, so it waits on no story of this epic; reconcile-switch fills them. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

**Done when:**
- (1) Go tests with fake Deps cover every branch above with its line, its event and the order of its calls, including a restack that fails and a green-mains step that fails, each said and the loop going on. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
