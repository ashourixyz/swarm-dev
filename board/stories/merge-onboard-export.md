---
kind: code
status: blocked
epic: port-board-pr
risk: high
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/globs.go:onBoard, internal/merge/globs_test.go:TestOnBoard]
estimate_lines: 30
easy: true
---

# internal/merge exports its board-path matcher as OnBoard, with no other change

Needs no story. Listed for the user: it changes internal/merge, a protected package, so the user merges it. internal/merge/globs.go's onBoard (:256-283), the board-path rule for a board at the root that matches bash's on_board_paths, becomes OnBoard, with no other change: its callers in internal/merge and TestOnBoard's call (internal/merge/globs_test.go:191) rename with it. It is the one Go copy that board-pr open's checks and reconcile's pull use (P3). A protected package imports none of the module but its own kind, so the rule cannot move to a package merge would import.

**Done when:**
- (1) internal/merge has no onBoard, and OnBoard's doc comment differs from onBoard's only in the name. (2) go test ./internal/merge/ passes with TestOnBoard's cases unchanged. (3) On a worktree copy without .git, TestOnBoard goes red with OnBoard letting retros/*.md take retros/x.sh; the PR quotes the FAIL line. (4) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers' protected-package import check included) pass.
