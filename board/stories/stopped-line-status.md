---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/prqueue/stops.go:StopLines, docs/reference-lead.md:A review agent's stop note]
estimate_lines: 60
easy: true
---

# A stopped: line goes once its story is no longer ready or in review

**Scope:**

Fixes https://github.com/ashourixyz/swarm-dev/issues/3295 (the PR body says `Fixes #3295`).

`StopLines` skips only a `done` story and a review PR the user merges (`internal/prqueue/stops.go:145`). A story the lead then blocks keeps its `stopped:` line.

- Print the line only for a story whose status is `ready` or `review` (and, for review, not the user's merge as now).
- Change `docs/reference-lead.md`'s "on the board and not done" to say so, in the same list item.

**Done when:**
- A test: a stop note older than the grace gives its line for a `review` story, and none once the same story is `blocked`, `later` or `done`.
- Break the status check and the test goes red.
