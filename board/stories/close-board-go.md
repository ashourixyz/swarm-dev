---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [board-lists-go, readers-exit, port-agent-starts]
needs: board-lists-go: StoryDeps; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/tidy/board.go, internal/tidy/board_test.go]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: tidy --board

Needs board-lists-go's StoryDeps. epic_built comes in as a func, so this builds at once. The tidy marker takes tidy --board as well, which the epic does not name (contradictions). internal/tidy/board.go, rule for rule from lifecycle.sh:2283-2360: Board is tidy_board and tidy_board_when. One git log --relative --no-renames over stories/ and epics/ gives each path's newest change; files changed since the last commit, or untracked, count as changed today; a board outside git says so and reads every depends_on off the board as gone. Each story line names every reason (later or blocked and unchanged for TIDY_BOARD_DAYS, a constant here once tidy-switch deletes bash's, read through internal/clock; its epic off the board; a depends_on neither on the board nor in history); each built epic gets its line; then the count and the closing line. bash's board_snapshot is a read cache: the Go reads through frontmatter.Reader and writes no snapshot. git through iface.Repo.Run with a Bound. board.go names its types with a board prefix (BoardDeps).

**Done when:**
- (1) go test ./internal/tidy/ passes with cases from the bash's recorded outputs on a git board in a temp dir with fixed commit dates: each reason alone and together, an uncommitted file, a slug made again after its old file was deleted, operator:<x> skipped, a built epic, nothing to go through, and a board outside git. (2) On a worktree copy without .git, the oldest change read in place of the newest, an untracked file given its old date, and 30 days read as 31, each go red; the PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
