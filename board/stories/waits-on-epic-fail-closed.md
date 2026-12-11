---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/lib/board.sh:waits_on_epic, internal/graph/]
estimate_lines: 60
easy: true
---

# waits_on_epic treats a failed slug-list read as unknown, not as "no after: story"

The review of https://github.com/ashourixyz/swarm-dev/pull/1820 logged as out of scope (security-fails-open): waits_on_epic reads a failed slug-list (the binary's list read) as "not an after: story", so stories_finished and epic_deleted_here can count a deleted lead story as finished work. A failed read should hold the answer back (fail closed), not pass it.

In Go where the read now runs (internal/graph, through the binary's slug-list): return an error for a failed read, and have waits_on_epic treat that error as "still waiting", so neither caller counts the story finished.

**Done when:**
- With the slug-list read failing, waits_on_epic reports the story as still waiting, and stories_finished does not count it.
- A good read gives the same answer as now.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
