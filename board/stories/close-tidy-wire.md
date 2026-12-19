---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [close-tidy-go, close-board-go, close-disk-go, close-frame-fields, tidy-panes-binary, require-checks-go, readers-exit, port-agent-starts]
needs: close-tidy-go, close-board-go: internal/tidy and tidy.Closers; close-disk-go: DiskUsage; close-frame-fields: the frame's fields; tidy-panes-binary: tidyPanes; require-checks-go: herdr's checks; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/tidy.go, cmd/swarm/tidy_test.go, scripts/test-map.tsv:cmd/swarm/tidy.go row]
estimate_lines: 200
easy: false
---

# The binary's tidy form, not yet registered

Needs internal/tidy and its Closers contract (close-tidy-go, close-board-go), close-disk-go's DiskUsage on the store adapter and the frame's fields (close-frame-fields). From other epics: tidy-panes-binary's tidyPanes, require-checks-go's herdr checks, and epic_built, which is internal/boardstate's EpicBuilt in Go (internal/boardstate/epic.go:71; bash's is bin/lib/board.sh:510). cmd/swarm/tidy.go: runTidy(f, args, closers tidy.Closers) is `tidy [--yes]` (Panes then Worktrees, after require_herdr's checks) and `tidy --board` (Board, with its die for anything after --board, and no herdr check). It registers no entry (cmd/swarm/frame_test.go:169-191): tidy-switch registers it beside its marker and passes close-panes-wire's newTidyClosers. Tests pass a fake Closers.

**Done when:**
- (1) cmd/swarm tests with herdr, gh and git stubs and a fake Closers: tidy's list and --yes, the freed size from DiskUsage, tidy --board with a trailing argument (die), and tidy --board with no herdr on PATH. (2) On a worktree copy without .git, --board given herdr's check, and --yes run with no HERDR_PANE_ID, each go red; the PR quotes the FAIL lines. (3) go test ./... and go test ./internal/layers/ pass; gofmt -l . prints nothing.
