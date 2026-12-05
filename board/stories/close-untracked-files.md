---
kind: code
status: ready
fix: true
touches: [bin/lib/lifecycle.sh:unpushed_work, tests/close_test.sh]
estimate_lines: 80
easy: true
---

# close keeps a worktree that holds new files nobody added to git

`swarm.sh close` keeps a story's worktree and branch when they hold work origin does not have (`unpushed_work` in bin/lib/lifecycle.sh). It counts commits origin lacks and tracked files changed and not committed. It reads the worktree with `git status --porcelain --untracked-files=no`, so a new file the builder never `git add`ed counts as nothing. Close then clears the worktree, and the file is gone for good. A builder's first files are often new and unadded, so this is the commonest way a build with no PR loses work. A user of another swarm lost a build this way on 2026-11-26.

Count untracked files too, leaving out what `.gitignore` covers (`git status --porcelain` with untracked files on, not `--ignored`). Name them in the message beside the tracked ones, for example `0 commit(s) origin does not have, 0 tracked file(s) changed and not committed, 2 new file(s) not added`.

**Done when:**
- A close of a story whose worktree holds only a new, unadded file keeps the worktree and branch, and the message names the new file count. This is in tests/close_test.sh.
- A close of a worktree whose only new file is gitignored clears it as today.
- Each case fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
