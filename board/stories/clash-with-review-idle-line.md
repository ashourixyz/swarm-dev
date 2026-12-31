---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/touchesrows/idle.go:Idle, internal/touchesrows/idle.go:ready, internal/touchesrows/idle.go:clashesRunning, docs/reference-lead.md:idle: lines, docs/reference-building.md:Pick the wave]
estimate_lines: 150
easy: true
---

# A ready story held back by a clash with a story in review gets an idle: line naming it

**Scope:**

Fixes https://github.com/ashourixyz/swarm-dev/issues/3289 (the PR body says `Fixes #3289`), apart from its request for an event of its own: no new event.

`next` and `wait --lead` print nothing for a ready story that clashes with a story in review (`clashesRunning`'s `continue`, `internal/touchesrows/idle.go:492`), so it can wait for hours while the PR sits for a merge.

- In `ready`, when the story has been ready `queue_minutes` or more and the story it clashes with has status `review`, print `idle: <slug> is ready with no build, waits on <blocker>'s PR (<file:part>), exit: merge <blocker>'s PR, or add it to <slug>'s depends_on`. A blocker that is only a running build gets no line.
- `Idle` returns the ready lines first, ahead of the blocked and order-only ones.
- Update the `idle:` list in `docs/reference-lead.md` (one list item) and `docs/reference-building.md`.

**Done when:**
- A test: a ready story past `queue_minutes` whose touches clash with a story in review gets the line; the same story with a blocker that is a running build, or ready under `queue_minutes`, gets none; after the blocker is `done` the line is gone.
- A test: with a blocked story and a ready one, the ready one's line comes first.
- Break the line and the first test goes red.
