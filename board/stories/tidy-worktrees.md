---
kind: code
status: ready
risk: high
touches: [bin/lib/lifecycle.sh:tidy_worktrees, bin/lib/lifecycle.sh:tidy dispatch, bin/swarm.sh:tidy usage, docs/reference-lead.md:tidy, tests/tidy_worktrees_test.sh]
estimate_lines: 220
easy: false
---

# `swarm.sh tidy` also removes worktrees whose story has left the board and that hold nothing unpushed

On 2026-12-05 the lead removed 133 story worktrees by hand (1.8 GB down to 571 MB): every one belonged to a story that had left the board, and none had uncommitted or unpushed work. Nothing in swarm-dev cleans these up, so they pile up under <repo>-wt/ for as long as the project runs. The user asked on 2026-12-05 for this to be part of swarm-dev.

`swarm.sh tidy` lists, beside the panes it lists today, every worktree of the project under <repo>-wt/ that is safe to remove: its directory name is not a story still on the board (stories/<name>.md), it is not a board-pr or release worktree still in use (_board-*, _release-* with an open PR), `git status --porcelain` in it prints nothing, and its HEAD is on origin (its branch's origin head, or main, contains it). `swarm.sh tidy --yes` removes those with `git worktree remove` (never --force) and runs `git worktree prune`, and prints how many it removed and the space freed. It never removes the main checkout, a worktree with any uncommitted or unpushed change, or one whose story is on the board, and says why it kept each one it skipped for those reasons. Local branches are left alone.

**Done when:**
- A fixture project with three worktrees (a story gone from the board and clean and pushed; a story gone but with an unpushed commit; a story still on the board) lists only the first under `tidy`, and `tidy --yes` removes only the first.
- A worktree with an uncommitted file is kept, and the output says it has uncommitted work.
- A _board-<name> worktree whose board PR is still open is kept.
- The main checkout is never listed.
- Each case is in tests/tidy_worktrees_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
