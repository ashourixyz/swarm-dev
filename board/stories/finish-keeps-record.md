---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [internal/finishsafe/, cmd/swarm/finish_safe.go, bin/ported/_finish-safe, bin/lib/board.sh:delete_item call, tests/finish_test.sh:outside board, docs/reference-lead.md:finish outside the repo]
estimate_lines: 200
easy: false
---

# finish keeps a finished item's record on a board outside the repo, and never drops uncommitted edits

https://github.com/ashourixyz/swarm-dev/issues/1614. On a board outside the project's repo, `swarm.sh finish <epic>` deletes the epic's file with `rm` (delete_item, bin/lib/board.sh), with no copy kept. On 2026-12-08 a lead recorded an epic's results on its file, ran `finish` a few minutes later, and lost the last three sections, which the folder's timer had not committed yet. Inside the repo this cannot happen, since `finish` opens a board PR and git keeps the file.

In Go, a new entry `_finish-safe <file>` (rules in internal/finishsafe) that delete_item calls before it removes a file on a board outside the repo:
- It moves the file to `<board>/epics/done/<slug>.md` or `<board>/stories/done/<slug>.md` instead of deleting it, so the record stays on the board, and prints `moved: <old> -> <new>` in place of `deleted:`. Every board reader already skips subfolders (check, and say so in the PR; if one does not, it skips `done/`).
- When the board folder is a git checkout and the file has changes not yet committed, it says so on the `moved:` line, so the lead knows the record is the moved file.
- A board inside the repo is unchanged: finish still removes the file through its board PR.

bash keeps one binary call in delete_item; finish-port (port-board-writers) carries the rest into Go, and the PR says so.

**Done when:**
- A test on a board outside a repo: `finish <epic>` leaves `epics/done/<epic>.md` with the file's exact content, prints the `moved:` line, and `next` and `unblock` treat the epic as finished.
- With uncommitted edits in a git-checkout board folder, the `moved:` line names them, and the edits are in the moved file.
- A board inside the repo still finishes through its board PR, with no `done/` folder made.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
