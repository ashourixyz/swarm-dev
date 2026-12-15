---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.48.0
depends_on: []
---

# Harder-to-lose lead loop: stop lines, no-watcher line, collect exit

## Goal

HLD goals 8, 10 and 12. The lead's loop stays `/loop /swarm-dev:swarm` and is harder to lose: a line when a review agent stops, a line when no `wait --lead` runs, the named lead-loop bugs fixed, and the drive's tidy every 30 minutes.

## Done when

**Done when:**
- With a conductor running, `wait --lead` prints a line that names the review agent within one poll in two cases: a review agent that stopped with a stop note the conductor was told of, and one that ended with no note.
- `swarm.sh next` prints a line when no `wait --lead` runs and none has for a set time. It prints none while one runs, and none on a normal /swarm tick, where next runs just before `wait --lead` starts again.
- After two overlapping `_lead-heads` runs, both exit 0 and the green file holds what one run alone gives.
- A fixture of a PR whose review agent is working prints `no-review:` on main, and none after the fix. If no such fixture can be made, the story closes with what was tried, and the lead tells the user.
- A story PR that passed review and whose merge was refused shows in `wait --lead` within one poll, while its conductor still runs. Or the re-check shows v0.47.2 prints it already, and issue 2032 is told so.
- `next`'s line for a conductor that has reported names a real command, or the steps to run, and commands/swarm.md agrees.
- The builder's brief, its stop-before-push rule and AGENTS.md's push lines give one answer: push once codex is clean. With codex or builder_codex off, the brief says what stands in for the clean round. `unpushed:` does not fire before the brief lets the builder push.
- A release PR opened while main's CI on its base is still running skips the full jobs once that CI is green, and runs them if it goes red. The story names the mechanism and a bound on runner minutes and gh reads.
- `tidy_minutes` defaults to 30.
- A fixture of an idle agent that still runs a watcher, its story off the board, is kept by tidy on main. After the fix the drive's tidy closes it. It keeps one whose story is on the board, and a review agent waiting on its builder.

## Out of scope

- Newest lead wins (newest-lead).
- `status` saying `awaiting your merge`: its rows are bash with no port story (bin/lib/board.sh:1144-1157). stage3-order gives it one, and the fix rides that port (HLD:246).
- A conductor telling the lead of a refused merge at once: it needs the note path, which is after-ports.
- Removing board and release worktrees, and listing or stopping a superseded lead's processes (after-ports).
- A watcher pane or event-driven waking.

## Constraints

- StopLines needs a stop note (internal/prqueue/stops.go:148-150) and skips it while a conductor has it (:167-169). `review-idle:` waits stall_minutes (internal/stalls/reviewidle.go:75). A review agent that just ends prints nothing.
- lead-idle-builder (lead-wait-fixes, blocked) detects a builder idle on an ended run. The new line is the same class: one shared rule, or a depends_on between the two stories.
- /swarm runs next first and starts `wait --lead` after it (commands/swarm.md:250, :546), so between ticks none runs.
- `_lead-heads` uses one temp name for every run and truncates it at the start (internal/prqueue/heads.go:42, internal/prqueue/review.go:325, :414).
- No code line is known for the false `no-review:` (HLD:66). The Go to read is internal/noagent/lines.go:154-165.
- The issue 2032 story waits on stage3-order's re-check of that issue, by a story-level depends_on.
- UserMerges (internal/prqueue/stops.go:100-126) leaves out a PR held for the user. This epic is its one owner.
- `exit: collect it` is internal/next/front.go:121. Collecting is steps in commands/swarm.md:599-601, not a command.
- The push sentence is brief text (bin/lib/build.sh:472-477) and lands in place (HLD:232, :244). AGENTS.md:281 and :294 say to test before a push. `unpushed:` fires queue_minutes after a clean round (internal/leadagents/unpushed.go:101). brief-go (port-story) re-reads the new text.
- The release PR's gate runs once, at open (scripts/board-only.sh:87-89), and nothing starts it again: no workflow lists `ready_for_review` (tests/workflow_triggers_test.sh). Workflows stay pinned, with read-only permissions. The story is listed under the carve-out as a release gate.
- tidy already closes an idle agent whose item left the board (internal/drive/tidy.go:84-101, cmd/swarm/tidy_panes.go:113-120). The gap is how herdr reports an agent with a watcher.
- commands/swarm.md is also touched by lead-wait-fixes' stories, and internal/prqueue/review.go by lead-queue-failed-read, which then needs a re-read.
- Each new line goes in the docs as its own list item (AGENTS.md:75).
- It carries `stage: v0.48.0`.
- About 11 stories, so /plan-epic may split it into child epics (docs/reference-planning.md:181-183). They all ship in v0.48.0, so the cut is by file: the `wait --lead` and `next` lines, the brief and CI fixes, and tidy.
- A story here may make a port story wait on it, but never waits on a port story, or on a story of an epic whose depends_on names a port epic (shared-pr-read, wake-floor). A plan or board PR that adds a depends_on here quotes a cycle walk (board/stories/order-board.md, Proofs). stages-and-releases' docs-pass story waits on this epic, the six group-1 gates wait on its from-tag story, and every port epic waits on a group-1 epic, so such a line closes a cycle that raises no error, and group 1 never readies.

**Areas:** internal/next, internal/prqueue, internal/noagent, internal/stalls, internal/leadagents, internal/drive, cmd/swarm, commands/swarm.md, bin/lib/build.sh, scripts/board-only.sh, .github/workflows, bin/settings, AGENTS.md, docs, tests

**Your part:**

- You: your go of 2026-12-13 covers the release PR's gate story. The plan's board PR lists it.
- Lead: tell issues 2032 and 2037 what shipped here.
