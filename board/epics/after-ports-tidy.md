---
status: active
parent: after-ports
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.49.0
depends_on: [port-close, port-story, port-review-agent, port-board-writers, port-board-pr, port-reconcile, port-merge, port-merge-base, port-wait-pr, newest-lead, gh-budget, shared-pr-read]
---

# tidy's new clean-ups: board and release worktrees, a superseded lead's processes, and merged branches on origin

## Goal

HLD goal 11, the tidy part of after-ports: the drive's tidy removes the worktrees that board and release PRs leave behind, and typed flags stop a superseded lead's processes and delete merged branches on origin.

## Done when

**Done when:**
- The drive's tidy removes `_board-*` and `release-*` worktrees and their local branches once their PR has merged or closed. It leaves one with uncommitted or unpushed work, and makes no gh call of its own. The merged or closed state comes from a writer that runs in production, shown end to end: a test fed a hand-made record does not count.
- Plain `tidy` lists a superseded lead's processes. The typed flag stops only those whose pid and start time match the record, never a running merge, the current lead's, an agent's, or a shared daemon. The drive's command never holds the flag.
- The typed flag deletes a branch on origin only when GitHub reports its PR merged or closed and no open PR is stacked on it.

## Out of scope

- The drive stopping a process or deleting a branch on origin.
- A new setting for tidy.
- `wait --lead`'s `superseded:` exit (port-lead-wait).
- The rest of after-ports: `gh_api` (after-ports-gh-api) and the three lead items (after-ports-lead-items).

## Constraints

- A new flag is a feature, and a merged feature blocks every patch until the next minor (docs/reference-merging.md:1721). Nothing here merges until the last port patch is cut (HLD:483).
- tidy's worktree part is Go now: Worktrees in internal/tidy/tidy.go (internal/tidy/doc.go), run by cmd/swarm/tidy.go. port-close moved it from bash's tidy_worktrees.
- The shared poll read holds only open story/* PRs, so it cannot say whether a board or release PR merged or closed (contradiction 13). The plan cites its Go home on main. The story names its source, such as merge's own lines in .swarm/events.tsv, and which caller pays for any gh read (HLD:373).
- The superseded lead's record is newest-lead's lead file. A stop never sends STOP or TSTP, which the guard refuses. Signal code stays in cmd/swarm/signals.go. The story first checks whether the daemon an old lead ran under is shared (HLD:352).
- stage3-exit lists stage 3's markers and names, so a new name is added there.
- It carries `stage: v0.49.0`.

**Areas:** internal/tidy/tidy.go:Worktrees, cmd/swarm/tidy.go, cmd/swarm/tidy_entry.go:flags, cmd/swarm/signals.go:tidy stop, internal/leadfile, the merged-or-closed writer's file (such as merge's events lines, or internal/boardpr), docs/reference-lead.md:tidy, AGENTS.md:Commands tidy line, commands/swarm.md:tidy, tests

**Your part:**

- You or the lead: type tidy's flags. The drive never does.
- Lead: set these stories ready only after the last port patch is cut.
