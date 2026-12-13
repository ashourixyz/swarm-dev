---
kind: lead
status: ready
epic: stage3-order
touches: [board/epics/the-lead-hands-work-off.md]
---

# Lead: put the draft epic the-lead-hands-work-off on the board

Board PR, kind: lead (HLD § 11). The file is untracked in the main checkout (board/epics/the-lead-hands-work-off.md, 80 lines, in no commit). It has status: draft and no hld: line. Copy it unchanged into the board worktree and open the board PR. After it merges, move the main checkout's copy aside (cp to /tmp, then rm) before the main checkout pulls, or git refuses the pull. Delete the /tmp copy only after `cmp` shows main's file is the same. Nothing builds it under this HLD, and issue 1702 stays open.

**Done when:**
- On main, board/epics/the-lead-hands-work-off.md has status: draft, and `cmp` with the untracked copy shows them the same; quoted.
- `grep -rl the-lead-hands-work-off board/stories` prints nothing; quoted.
- After the pull, `git status --short` in the main checkout lists no copy of the file.
