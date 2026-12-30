---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/watch/loop.go:base green, cmd/swarm/watch.go:base green, docs/reference-building.md:watch]
estimate_lines: 200
---

# Wake a conductor when a red base goes green and its passed PRs can merge

On 2026-12-30 main was red from 05:22, and six reviewed PRs waited on it. Its last check passed by 07:02 and the conductor's `swarm.sh watch --epic` said nothing, so the PRs sat until the lead sent a note at 07:09. With no note they would have sat longer.

**Scope:** when a PR in the watch's scope has passed review and its merge was refused because the base was red or a fix-main story was open, `swarm.sh watch` ends with one line once merges into that base are allowed again. The line names the base, the PRs and the merge to run for each. It uses the same rule as `swarm.sh merge`'s own refusal, so the two never disagree. It comes once per red, and a base that was never red gives no line.

**Done when:**
- A test with a red base, a passed PR and then a green base ends the watch with the line, and goes red without the change. While the base is red, or a fix-main story is open, there is no line.
- A watch with no PR waiting on the base makes no more GitHub reads per poll than before.
- The conductor's brief says what to do on the line.
