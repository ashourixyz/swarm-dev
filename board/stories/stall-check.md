---
kind: code
status: ready
fix: true
touches: [bin/swarm.sh:stalls, bin/lib/board.sh:stalls, docs/reference-lead.md:stalls, tests/stalls_test.sh]
estimate_lines: 200
easy: false
---

# swarm.sh stalls lists every stall next's 30-second limit can cut

`next` has idle lines for ready stories nobody builds and passed reviews left unmerged, but its 30-second limit cuts the reads behind them, so they often go missing. A user of another swarm wrote their own read-only stall check. This repo's lead found port stories stalled for hours the same way on 2026-12-06. A user of another swarm reported this on 2026-12-06. The user asked to ship it in the next release.

Add `swarm.sh stalls`: read-only, with no 30-second limit, it prints one line per stall with its age and exit, in the same forms as next's `idle:` lines and wait --lead's `unmerged:` line:
- a ready story with no build past queue_minutes;
- a blocked story whose dependencies have all merged;
- a story whose review passed on its current head and that is not merged or handed over;
- a conductor idle with startable work.
Match conductor names to epics with the cut-name helper (story agent-name-to-slug, once it lands) so a long epic slug is not reported as having no conductor. Its reads stay within the API budget's back-off.

**Done when:**
- On a stand-in board with each kind of stall, `stalls` prints each once, and nothing on a board with none. This is in tests/stalls_test.sh.
- It writes nothing, and takes no lock a running lead or conductor needs.
- docs/reference-lead.md gives the command.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
