---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/drive/plan.go:Plan, cmd/swarm/drive.go:driveWoken, docs/reference-lead.md:tick of the drive]
estimate_lines: 120
easy: true
---

# A conductor is woken again only when its startable stories change

**Scope:**

Fixes the part of https://github.com/ashourixyz/swarm-dev/issues/3296 that main still has; its lead-hold and owner-conductor parts are done (#3114). The PR body says `Refs #3296`.

`Plan` wakes an idle conductor with startable stories every second tick, whether or not those stories changed (`internal/drive/plan.go:195`), since `Woken` holds the last tick's wakes alone.

- Log the stories the idle line names on the `drive tell` event, as a field beside `on=`.
- `Plan` wakes the conductor only when its idle line names a different set than its last ok wake did, or none was sent. The `need: ... still idle` line stands as now.
- Update the tick's paragraph in `docs/reference-lead.md`.

**Done when:**
- A test: the same idle line on three ticks gives one wake and a `need:`; a changed story list wakes at once; a failed wake counts as none.
- Break the set comparison and the test goes red.
