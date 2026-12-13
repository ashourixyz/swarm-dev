---
kind: code
status: ready
touches: [bin/lib/build.sh:load_hold, docs/reference-models.md:max_load row]
estimate_lines: 150
---

# story --strict counts builds started in the last minute, not only the load average

Found in the v0.46.0 retro. On 2026-12-12 conduct-port-status started 18 builds in one wave. This repo sets `max_load = 3` (42 on 14 cores), but `story --strict`'s load_hold (bin/lib/build.sh:751-767) refused none of them: it reads the 1-minute load average, which had not risen yet when the starts ran a few seconds apart. The load then reached 98 to 113 with 6% of memory free, and the lead held and closed 8 builders by hand. Claude Code reaped background tasks for low memory, which killed two `swarm.sh merge` runs and the lead's waits.

Change: with max_load set, load_hold also counts the builds of this project started in the last 60 seconds (their `story` start lines in .swarm/events.tsv). It adds a set share of a core per such start to the load per core before it compares it with max_load. Choose the share from this repo's own figures and name it as a constant with a comment saying where it came from. The refusal line names both parts: the load and the recent starts. With max_load off, nothing changes and no program starts.

This is new logic: write it in Go, as a rules package and an entry that load_hold calls, per AGENTS.md's port rule. The bash keeps only the call.

**Done when:**
- (1) With max_load set and a load under it, a start with enough builds started in the last 60 seconds is refused, naming both parts. With none started recently, the same load starts it, as today.
- (2) With max_load off, the start runs no program and refuses nothing, as today.
- (3) Break the count (count no recent start) and test (1) goes red; the PR quotes each FAIL line.
- (4) docs/reference-models.md's max_load row says the recent starts count.
- (5) scripts/select-tests.sh --run, go test ./... and the diff-run job pass.
