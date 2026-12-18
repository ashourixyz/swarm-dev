---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [bin/lib/lifecycle.sh:tidy_worktrees, tests/tidy_worktrees_test.sh:new board worktree case]
estimate_lines: 30
easy: true
---

# tidy keeps a board-pr worktree whose PR is not opened yet

`swarm.sh board-pr start <name>` adds the worktree `<repo>-wt/_board-<name>` on a new branch `board/<name>` at origin's base (bin/lib/lifecycle.sh:182). Until the lead's first commit, that worktree passes every one of tidy_worktrees' removal checks (bin/lib/lifecycle.sh:2370-2386 and :2398-2441): its name is no story, it has no pane and no open PR, its status is clean, and its HEAD is on origin/<base>. `wait --lead` runs tidy, so on 2026-12-17 it removed `_board-fix-flake-and-allow` minutes after `board-pr start`, before the lead's first commit. The lead had to prune the worktree, add it again and copy the files back.

Keep a worktree whose branch is `board/<name>` and has no `origin/board/<name>` ref, so it was never pushed, with the reason `its board PR is not opened yet`. `board-pr done <name>` still removes it, since that command doesn't go through tidy.

A fix to code that's not ported yet, under AGENTS.md's exception for a bug that breaks the swarm's own loop. The PR names close-tidy-go as the port story that picks it up.

**Done when:**
- tests/tidy_worktrees_test.sh has a case for a fresh `_board-<name>` worktree at origin's base with no origin branch (kept, with the reason) and one whose branch was pushed and merged (removed, as now). The kept case goes red with the fix reverted in a worktree copy without .git, and the PR quotes the FAIL line.
- shellcheck, make check and scripts/select-tests.sh --run pass.
