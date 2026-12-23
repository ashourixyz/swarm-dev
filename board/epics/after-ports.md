---
status: split
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.49.0
depends_on: [port-close, port-story, port-review-agent, port-board-writers, port-board-pr, port-reconcile, port-merge, port-merge-base, port-wait-pr, newest-lead, gh-budget, shared-pr-read]
---

# v0.49.0 work that waits for its ports

## Goal

HLD goals 11 and 22, and the other new behaviour that waits for a port inside the four patches: the rest of v0.49.0. It covers tidy's new clean-ups, the `gh_api` setting, `log-finding --stale`, a conductor's note that reaches the lead, and a superseded lead's refusal in `merge` and `board-pr`.

## Done when

**Done when:**
- The drive's tidy removes `_board-*` and `release-*` worktrees and their local branches once their PR has merged or closed, leaves one with uncommitted or unpushed work, and makes no gh call of its own. The merged or closed state comes from a writer that runs in production, shown end to end: a test fed a hand-made record does not count.
- Plain `tidy` lists a superseded lead's processes. The typed flag stops only those whose pid and start time match the record, never a running merge, the current lead's, an agent's, or a shared daemon. The drive's command never holds the flag.
- The typed flag deletes a branch on origin only when GitHub reports its PR merged or closed and no open PR is stacked on it.
- With `gh_api` set to `graphql` and to `rest`, each of the swarm's own reads that is Go by then gives the same answer, one case per read, and `auto` uses the bucket with more left. Each read still in bash is listed with its port. Or the story's weighing finds conditional REST reads better, and the setting is dropped with that reason on record.
- `swarm.sh log-finding --stale "<why>"` logs a finding the code had already fixed, with an outcome of its own in the reports.
- A conductor can send the lead a note, and `wait --lead` prints a line for it within one poll. The conductor's brief sends a refused merge that way when it happens. Issues 2032 and 2033 are told.
- A superseded lead's `merge` and `board-pr` refuse, and say another lead took over at <time>. The current lead's run as before.

## Out of scope

- `merge --asked` (merge-asked) and the wake floor (wake-floor).
- `wait --lead`'s `superseded:` exit: port-lead-wait is outside the four patches (contradiction 9).
- The drive stopping a process or deleting a branch on origin.
- A new setting for tidy.
- The other 9 stage-3 epics: v0.49.0 does not wait on them (HLD:512).

## Constraints

Split on 2026-12-23 into after-ports-tidy, after-ports-gh-api and after-ports-lead-items. Their Constraints replace these: the lines below are as planned on 2026-12-13, and the bash they name has since moved to Go.


- A new flag, command or setting is a feature, and a merged feature blocks every patch until the next minor (docs/reference-merging.md:1572). Nothing here merges until the last port patch is cut (HLD:483).
- tidy's worktree part is bash (tidy_worktrees, bin/lib/lifecycle.sh:2318) until close-tidy-go and tidy-switch in port-close.
- The shared read holds only open story/* PRs (bin/lib/merge.sh:3376, :3389), so it cannot say a board or release PR merged or closed (contradiction 13). The tidy story names its source, such as merge's own lines in .swarm/events.tsv, and which caller pays for any gh read (HLD:372).
- The superseded lead's record is newest-lead's lead file. A stop never sends STOP or TSTP, which the guard refuses. Signal code stays in cmd/swarm/signals.go. The story first checks whether the daemon an old lead ran under is shared (HLD:352).
- watch, wait-pr and merge's head read go through bash's pr_poll_graphql (bin/lib/merge.sh:3432) until port-wait-pr and port-merge-base. reconcile's reads use bash's pr_batch (bin/lib/board.sh:2041) until port-reconcile. Contradiction 15.
- `gh_api` needs a REST form for each read. Two have none today: review threads (internal/review/threads.go:46) and the merge queue's state (internal/merge/stop.go:30-32). The story weighs conditional REST reads first (HLD:405, open question 5). The two forms must give one answer, or a merge decision changes with the bucket.
- A new setting is a file bin/settings/340-gh_api, with its row in docs/reference-models.md and a Levers line in AGENTS.md.
- `log-finding` is bash (bin/lib/reports.sh:17) until log-finding-port in port-board-writers. `tell` sends a note only to a conductor (bin/lib/agents.sh:2418-2419), and conductor-note-port (port-reconcile) ports the note path. The conductor's stop rules are ported by conduct-stop-rules-go (port-story).
- `merge` and `board-pr` are bash until port-merge and port-board-pr (bin/swarm.sh:837, :840).
- Listed on the plan's board PR under the carve-out (HLD:473): `gh_api`'s choice point in internal/merge, and merge's superseded refusal.
- stage3-exit lists stage 3's markers and names, so a new name is added there.
- It carries `stage: v0.49.0`.
- About 12 stories, so /plan-epic may split it into child epics (docs/reference-planning.md:181-183). They all ship in v0.49.0, so the cut is by area: tidy, `gh_api`, and the three small lead items.

**Areas:** cmd/swarm, internal/closepanes, internal/merge, internal/findings, internal/prqueue, internal/next, bin/settings, commands/swarm.md, docs, AGENTS.md, README.md, tests

**Your part:**

- You: your go of 2026-12-13 covers the carve-out stories here. The plan's board PR lists them.
- You: go through the v0.49.0 retro with the lead.
- You or the lead: type tidy's flags. The drive never does.
- Lead: set these stories ready only after the last port patch is cut.
- Lead: tell issues 2032 and 2033 what shipped, and cut v0.49.0 through the release arm after its retro.
