---
kind: code
status: ready
epic: work-list
depends_on: []
touches: ["internal/work/moved.go", "internal/work/moved_test.go", "internal/stall/held.go:WorkTime"]
estimate_lines: 290
---

# Work out when a story or epic last moved from events no agent writes

Needs no other story.
Add internal/work/moved.go: the counted events as named constants, each with its time, and the rule that the newest one is the last movement.
A source that could not be read is kept with its reason, so the answer is 'at least this recent' and never silently older.
The events: a commit on the story's branch; a PR opened; a PR's new head; a review; a check's result; a merge; a board commit that changes its file; the builder's tool activity.
PR times come in as plain values, so this file does not use work-pr-facts.
It reads git through iface.Repo.
Branch commits: one `git for-each-ref --no-merged=origin/<base>` a checkout, over local and origin story branches, because a new branch sits on the base's tip and that commit is not the story's; a story with stacked_on: also leaves out its parents' commits.
Board commits: one `git log` with the diff over stories/ and epics/, as waitageLogArgs reads it (internal/next/waitage.go), since the names alone do not give the `epic:` of a story that was removed.
An epic's last movement is the newest of its own file's commits, its open stories' movements, and each commit that added or removed a story file with its `epic:`, which is how a merged story counts.
From .swarm/events.tsv it takes only ok `merge` lines and ok `review-finished` lines, and nothing else.
`swarm.sh review --head` appends `review-finished` each time it runs, so count a round and head once, at its first line.
OkEvents drops those fields, so read them from the line.
Builder activity is the stall rule's own reads, for the story's builder alone: edits in its worktree, its session's newest own work, and now while its pane runs a test suite or its session has a live background task.
Take edits without the commit by splitting stall.Held.WorkTime, whose answer must not change.
Do not use stall.SignTime, LastSeen or Age: they count agents' own lines.
The session and pane reads come in as funcs; tests use fixtures and nobody building this reads a real session log.

**Done when:**

1. Each counted event has a case in which it alone is newest, and the answer names it and its time. Removing any one event turns its case red.
2. TestMovedIgnores adds to events.tsv one line of every kind docs/reference-logs.md lists except ok `merge` and ok `review-finished`, each newer than all else, and the answer does not change. It goes red with stall.SignTime in place of the rule.
3. In a real temp git repo, a story branch just made from the base gives no commit, the same after the base moves on, and a stacked branch gives none of its parent's. It goes red without --no-merged.
4. A source that fails gives its reason beside the newest time that was read; with no time at all the answer is 'not known' and why, never zero.
5. An epic moves when one of its stories leaves the board.
6. The existing WorkTime tests in internal/stall pass unchanged.
7. A second `review-finished` line for the same round and head changes nothing, and one for a new head does. A local base that is behind origin's gives a new branch no commit.
