---
kind: code
status: ready
fix: true
touches: [bin/swarm.sh:INTERVENE_CAUSES, commands/swarm.md:intervene causes, tests/intervene_test.sh]
estimate_lines: 40
easy: true
---

# intervene takes the causes hold and budget

`swarm.sh intervene`'s causes (INTERVENE_CAUSES, bin/swarm.sh:789) have no `hold` (a story held back by hand) or `budget` (work paused or slowed for the GitHub API or usage budget), so both are logged as `other` and the retro cannot count them. A user of another swarm reported this on 2026-12-06. The user asked to ship it in the next release.

Add both, at their sorted place in INTERVENE_CAUSES and in commands/swarm.md's list of causes.

**Done when:**
- `swarm.sh intervene lead-hand hold "..."` and `... budget "..."` log their line, and an unknown cause still fails, listing both. This is in tests/intervene_test.sh.
