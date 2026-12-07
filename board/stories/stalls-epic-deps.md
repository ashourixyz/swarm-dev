---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/stalls/stalls.go:blockedLine, internal/stalls/stalls.go:open, internal/stalls/read.go:epics, internal/stalls/stalls_test.go, docs/reference-lead.md:stalls]
estimate_lines: 200
easy: false
---

# stalls reads a blocked story's epic dependencies as unblock does, and names an active epic with no stories left

https://github.com/ashourixyz/swarm-dev/issues/1479. `swarm.sh stalls` prints `idle: <slug> is blocked but every story it depends on has merged, ..., exit: swarm.sh unblock` from the story's own depends_on only (internal/stalls/stalls.go:blockedLine). unblock also waits on the story's epic's depends_on, less the epic's parent (epic_deps, bin/lib/board.sh), so stalls points the lead at an unblock that does nothing. The open epic is often one with no stories left that nobody finished: on 2026-12-07 kc-run-nonprod's stories sat blocked up to 22 hours that way, and in swarm-dev helpers-shared-report sat finished but on the board for a day, holding the epics that wait on it.

stalls is in Go already, so the fix lands there (internal/stalls):
- blockedLine applies unblock's rule: a story whose own depends_on has merged but whose epic's depends_on still has an open epic gets no `exit: swarm.sh unblock` line. It gets `idle: <slug> is blocked by its epic's dependency <e>, for <age>, exit: <e's exit>` instead, naming each open epic.
- open reads an epic by open_item's rules (bin/lib/board.sh): `done` or a missing file is closed, and a `split` epic is open only while a child epic (`parent: <e>`) is open. Today a `split` epic always reads open.
- A new line for an active epic with no story on the board whose `epic:` names it, and no child epic: `idle: epic <e> has no stories left, for <age since its last story left>, exit: swarm.sh finish <e>`. An epic whose only story is a lead story waiting on it (after:) is not flagged.

**Done when:**
- go test ./internal/stalls/ has a case for each: a story blocked only by its epic's open dependency (the new line, no unblock exit), the same story once that epic is done (the unblock line), a split epic with an open and with a closed child, and an empty active epic (the finish line), with its after:-only exception.
- docs/reference-lead.md's stalls section lists the two new lines, one item each.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
