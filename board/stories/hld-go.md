---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [frontmatter-compare, board-lists-go, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: frontmatter-compare: the Reader matches fm and get_fm; board-lists-go: SlugList and FMList; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/hld/hld.go, internal/hld/hld_test.go]
estimate_lines: 260
easy: false
---

# Go finds the agreed HLD over a story or epic, with a view's epics over the board's, and reads its grants

A package with no caller yet. Uses internal/frontmatter's Reader (frontmatter-compare) and SlugList and FMList from board-lists-go. Add internal/hld/hld.go. ItemHLD carries item_hld (bin/lib/board.sh:2305-2345) with its optional epics dir and hld dir arguments: a story's epic:, then parent: up to an epic with hld:, an agreed HLD only, read from the epics dir given (a view of the head's epics over the board's, as pr_hld and the release pass) and the hld dir given. Grants carries hld_grants (:2016): it dies with `<file>:<line>` on a bad value or a block list, as the bash does. OneHLD carries one_hld (:2451). Files go through iface.Store only.

**Done when:**
- `go test ./internal/hld/` passes, with cases for a story under an epic under an HLD, a parent chain, a draft HLD, a loop in parent:, an epics dir that overrides the board's epic, an hld dir other than the board's, a bad grant value and a block-list grants:. The PR body shows FAILs from a worktree copy where a draft HLD is accepted, and where the epics dir argument is ignored.
