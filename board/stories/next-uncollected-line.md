---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [next-front-of-board, conductor-reported-go, ]
needs: next-front-of-board: internal/next's Front and next_report's front call, which this adds the idle line to. conductor-reported-go: internal/collected's Uncollected.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/front.go:uncollected reports, internal/next/front_test.go:uncollected cases, cmd/swarm/next_front.go:report times, tests/next_test.sh:uncollected report case, docs/reference-lead.md:next uncollected line]
estimate_lines: 120
easy: false
---

# next names a conductor whose report nobody collected, first and from the report file and events.tsv alone

Needs next-front-of-board: internal/next's Front and next_report's front call, which this adds a line to. Needs conductor-reported-go: internal/collected's Uncollected. https://github.com/ashourixyz/swarm-dev/issues/1524's next half: next misses a reported conductor when its herdr read is cut. Front gains, after the held lines, `idle: conductor <name> has reported (<time>), exit: collect it` for each uncollected report, from the reports' times (through the store) and events.tsv, with no herdr call. The PR body says Closes #1524 when drive-wire shows merged on gh, else Refs #1524. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/next/ passes with an uncollected report (idle line, with the report's time) and a collected one (none). (2) tests/next_test.sh's hanging-herdr case gains an uncollected report: its idle line is on stdout before the hang is cut, and the herdr stub logs no call made for it. (3) docs/reference-lead.md's next entry lists the idle line as its own item. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
