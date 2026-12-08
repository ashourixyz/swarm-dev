---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [cmd/swarm/tidy_panes.go:done off board, internal/drive/tidy.go, internal/drive/tidy_test.go, docs/reference-lead.md:tidy done agents]
estimate_lines: 200
easy: false
---

# tidy and the drive close a done agent whose story or epic has left the board

On 2026-12-08, after the lead's Mac woke from travel, load reached 213 with 147 Claude Code processes: 138 of 143 agents were `done`, and 106 of them were builders, review agents and conductors whose story or epic had already left the board. `swarm.sh tidy` closes only retired agents, so it left them all; the lead closed the 106 panes by hand and load fell to 48.

In Go (tidy's pane choice is already in the binary, cmd/swarm/tidy_panes.go): tidy also closes a pane whose agent herdr reports `done` or `idle` when its story (for a builder or `review-<slug>`) or its epic (for `conduct-<epic>`) is no longer on origin's board, and its worktree holds nothing uncommitted or unpushed (the rule tidy already applies to worktrees). The drive's safe tidy runs the same. A backlog conductor, the lead and any agent of a story still on the board are never closed.

**Done when:**
- A Go test over a stub herdr list and board: a done builder, reviewer and conductor whose item left the board are chosen; one whose story is still on the board, one working, the backlog conductor and the lead are not; one with unpushed work is kept and named.
- `swarm.sh tidy` (dry run) lists such panes as `close <name> (done; its story left the board)`, and `--yes` closes them, in a test.
- docs/reference-lead.md's tidy entry says so, one sentence.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
