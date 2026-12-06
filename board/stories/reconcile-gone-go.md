---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [state-drop-port, readers-exit, port-tell]
needs: state-drop-port: Drop.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/reconcile/gone.go, internal/reconcile/gone_test.go]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: the state of items a pull took off the board, in internal/reconcile

Needs state-drop-port's Drop. New internal/reconcile/gone.go, rule for rule from bin/lib/board.sh:3986-4064: DropGone (drop_gone_state: each board-state and escalated file whose item is in neither HEAD nor the checkout and was committed, the escalated block only with its state file gone, a gone story in review with all PRs merged finished first through a MergedBuild func, its lines and `reconcile <slug> ok (finished)`, the unreadable-state die); GoneMerged; FMGone (fm_gone: the board state's value read against the copy git last had, the unreadable-state die); GoneCopy (HEAD's copy, else the parent of the commit that deleted it). git runs through the repo interface with its bound. Drop is state-drop-port's state-only Drop, right here since the item file is already gone. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

**Done when:**
- (1) Go tests on a fixture repo cover: a story and an epic dropped; a file only missing from the checkout kept; a never-committed one kept; an escalated block kept while its state file stays; a gone story merged, unread and not in review; an unreadable state file's die; FMGone from state, from HEAD's copy and from the deleting commit's parent. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
