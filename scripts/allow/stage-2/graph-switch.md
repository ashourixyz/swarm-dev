---
story: graph-switch
kind: stage
---

# A story that cannot be read is named by the binary's line, not sed's

The story moves the board's graph readers (blocked_why, open_deps, open_item and the rest in bin/lib/board.sh) to the binary's `_reader` forms.
They give the same answers on every fixture.
On fx_status_board_unreadable, story rev-unreadable has mode 000, and blocked_why reads it six times: once each time it walks the board's stories for an epic that a blocked story's deps reach.
Bash read it with sed, and sed printed its own error each time it could not open the file.
The binary prints the store's error after `swarm: _reader blocked-why:`, one line each time, naming the same file.
Status batches the blocked stories' reasons into one run of the binary, before its own loop, so the six lines come out together, after the two reads that come first.
The removed lines are those of the sed the diff-run job runs (Ubuntu 26.04's GNU sed); macOS's sed words them `sed: <file>: Permission denied`.

## status_board_unreadable stderr

```diff
^
 sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
 sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
+swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
```

```diff
 sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
 sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
-sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
-sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
-sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
-sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
-sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
-sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
```
