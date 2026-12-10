---
story: pr-stories-go
kind: stage
---

# A story that cannot be read is named by the binary's line, not awk's

The story moves pr_stories and stories_prs (bin/lib/board.sh) to the binary's `_reader pr-stories` and `_reader stories-prs`.
They give the same answers, and the same fail-closed exit, on every fixture.
On fx_status_board_unreadable, story rev-unreadable has mode 000, and status reads the board once for each PR in review.
Bash read each story with awk, and awk printed its own error when it could not open the file.
The binary prints the store's error after `swarm:`, in one line, naming the same file.
Status still holds every review row as costs money, as the story cannot be read.
The removed lines are those of the awk the diff-run job runs (Ubuntu 26.04's gawk 5.3.2); macOS's awk prints two lines each.

## status_board_unreadable stderr

```diff
-awk: fatal: cannot open file `<root>/proj/docs/stories/rev-unreadable.md' for reading: Permission denied
-awk: fatal: cannot open file `<root>/proj/docs/stories/rev-unreadable.md' for reading: Permission denied
-awk: fatal: cannot open file `<root>/proj/docs/stories/rev-unreadable.md' for reading: Permission denied
-awk: fatal: cannot open file `<root>/proj/docs/stories/rev-unreadable.md' for reading: Permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
```
