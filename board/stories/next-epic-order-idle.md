---
kind: code
status: ready
fix: true
touches: [internal/next/idle.go:waits-on lines, internal/next/idle_test.go:epic order case, docs/reference-lead.md:idle lines, commands/swarm.md:idle list]
estimate_lines: 150
---

# next names an epic that waits on another for order only, and drops false waits-on hints

Found in the v0.45.0 retro: the user caught it. On 2026-12-12 the swarm sat idle, with 1 epic building at load 7 on 14 cores. Meanwhile 6 stories of port-lead-queue-prs needed nothing from port-next and waited only through their epic's `depends_on` (board PR https://github.com/ashourixyz/swarm-dev/pull/1913 let them start). next said nothing about it. Its six `idle: <story> waits on <dep> but shares no touches part with it` hints were false leads: each story also waited on another open item (readers-exit), so dropping the named dependency would have started nothing.

Change, in internal/next/idle.go:
- An `idle: <story> waits on <dep> ...` line comes only when dropping that one dependency would leave the story with no open dependency. Otherwise the line names every open dependency the story could drop together, or comes not at all.
- A new line `idle: epic <epic> waits on epic <dep> for order only: <n> stories share no touches part with it and need nothing from it, exit: drop <dep> from the epic's and those stories' depends_on in a board PR`. It comes when an active epic's stories are blocked only by an epic in its `depends_on`, the clash rule the story-level line uses finds no clash with any story of that epic, and no story's `needs:` names it. Under the line, count only the stories that would start.

The logic is in Go already. Any bash or Python this change touches moves to Go in the same PR.

**Done when:**
- (1) Go tests: a story waiting on a dependency and on an open epic gets no single waits-on line; an epic whose stories wait only through its `depends_on` and clash with nothing gets the epic line with the right count; one clash or one `needs:` naming the dependency removes it.
- (2) Breaking each rule turns its test red; the PR quotes each `--- FAIL:` line.
- (3) docs/reference-lead.md and commands/swarm.md's idle list name the new line and what to do with it. Any fixture whose output changes has its allow-list entry.
- (4) scripts/select-tests.sh --run, go test ./... and the diff-run job pass.
