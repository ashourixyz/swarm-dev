---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [foundation-exit, port-release-gates]
needs: the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_next.sh]
estimate_lines: 290
easy: false
---

# Tests-only: a differential fixture for every step next and _step print

Needs nothing from a story. Tests only, run on the bash first (P2). New tests/diff_fixtures_next.sh, built on tests/next_fixture.sh's helpers, never sourcing bin/lib. One fixture per next_step arm (bin/lib/board.sh:532-690), each through `swarm.sh next`, and the step alone through `swarm.sh _step`: fix-main; no-agent, with and without .swarm/lead/next-seen; collect; wait as auth, stuck, model and plain with an `also: lead` line; plan-epic while a conductor works (both arms); conduct; resume; story; stage v<T>; a built epic with a stale and with no report; plan-epic; plan-hld; escalated (top-rung, held, impossible after its reset, impossible, failed after its reset, failed); release (bare patch, minor with a done retro, retro, stage release, patch while a stage is held, a tag that is not x.y.z); plan-epic for an unblocked later epic; hld; gate; done. HERDR_ENV=1 fixtures use a herdr stub. The speed row for a next that reads stories is graph-fixtures' fx_next_board (tests/speed_list.txt's next_board line, board/stories/graph-fixtures.md:8): reuse it, and add no speed row and no fixture of that name.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> over every fixture in tests/diff_fixtures_next.sh is clean, and each fixture's stdout holds the step line it is named for; the PR quotes one line per arm.
- (2) On a worktree copy without .git, with next_step's escalated arms reordered and with stage_due made empty, tests/diff_run.sh <main> <copy> is red on the fixtures for those arms. The PR quotes the FAIL lines.
- (3) No fixture in the file is named fx_next_board, tests/speed_list.txt is unchanged, and scripts/select-tests.sh --run passes.
