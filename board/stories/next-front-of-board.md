---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [readonly-folder, ]
needs: readonly-folder: bin/readonly/ and tests/readonly/, where _next-front registers as read-only.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/front.go, internal/next/front_test.go, cmd/swarm/next_front.go, bin/ported/_next-front, bin/lib/board.sh:next_report front call, bin/readonly/_next-front, tests/readonly/_next-front, tests/next_test.sh:front lines case, tests/diff_fixtures_next_front.sh, docs/reference-lead.md:next front lines, scripts/test-map.tsv:internal/next front row]
estimate_lines: 230
easy: false
---

# next names an unblocked epic with no conductor and every held story, first and from local reads

Needs readonly-folder: bin/readonly/ and tests/readonly/, where _next-front registers. Rescoped in place to land in Go now (status later to ready), and extended by the epic's memories item: next names a conductorless epic, so the lead never idles on a quiet board. From the v0.40.0 retro (2026-12-07): helpers-ci-gate-modes had every dependency done and no conductor, four of its stories sat held from 2026-11-24 to 2026-12-07, and next printed `wait conduct-helpers-ci-gate-main` while its slow reads were cut at 30 seconds. New file internal/next/front.go (the port-next stories add the rest of internal/next, and next-switch wires it with the rest of next): Front(board, agent records) gives, in this order, `conduct <epic>` for each active epic whose depends_on epics are all closed (by open_item's rule, bin/lib/board.sh) and which has no conduct-<epic> agent record in .swarm/state; and `held <slug> (<held_for>), exit: swarm.sh reset <slug> <reason>` for each story whose board-state has held_for:. Entry `_next-front` in cmd/swarm/next_front.go; marker bin/ported/_next-front. The public `swarm.sh next` runs next_report (bin/swarm.sh:876), not next_lines: next_report (bin/lib/board.sh:1110) prints `_next-front`'s lines first, before report_start and the herdr read, so no time limit can cut them. After them, next prints what it prints today, in the same order. watch's next_lines is left alone. It reads no gh and no herdr. It writes nothing, so it registers as read-only the way readonly-folder sets up: the files bin/readonly/_next-front and tests/readonly/_next-front. The uncollected-report line is next-uncollected-line's. The PR body says Refs #1524. It retires no memory note on its own: lead-routine-calls retires swarm-lead-decides. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/next/ passes with Front cases: an active epic with closed dependencies and no conductor record (conduct line), one with a conductor record (none), one with an open dependency epic (none), a held story (held line). (2) tests/next_test.sh runs `swarm.sh next` over a board fixture with a herdr stub that hangs: the conduct and held lines are on stdout before the hang is cut, and the lines after them are today's, in today's order. (3) tests/diff_fixtures_next_front.sh runs next on a board with neither line, and tests/diff_run.sh --base <base> is clean on it. (4) docs/reference-lead.md's next entry lists the two lines, each its own item. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
