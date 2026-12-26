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

**Planned (2026-12-23):** five stories: tidy-pr-ends, tidy-ended-trees, tidy-lead-list, tidy-stop-lead and tidy-origin-delete.
They should build in this order: tidy-pr-ends; tidy-ended-trees; tidy-lead-list; tidy-stop-lead; tidy-origin-delete. Only depends_on (ended-trees on pr-ends, stop-lead on lead-list) and the touches clash on cmd/swarm/tidy.go:runTidy (lead-list, stop-lead and origin-delete) enforce it, so origin-delete may build before lead-list, or beside ended-trees. Each story copes with either order.
lead-list, stop-lead and origin-delete share cmd/swarm/tidy.go:runTidy. ended-trees and lead-list share adjacent lines in bin/swarm.sh's usage and in docs/reference-lead.md's tidy block. So their touches clash, and the conductor never builds two of them at once.
Every story also waits on stage3-exit, so none is ready before the last port patch is cut (HLD:484).
All five carry `risk: high`:
- tidy-pr-ends: its aliases ride in reconcile's one GraphQL call, which every merge's after step and every drive tick run, so a bad alias fails that call.
- tidy-ended-trees: it changes what the drive's tidy deletes unasked, worktrees and now local branches.
- tidy-lead-list: its shared check is what keeps the stop off the current lead, an agent and a shared daemon.
- tidy-stop-lead: it sends signals to processes.
- tidy-origin-delete: it deletes branches on origin.

**Decided by the lead (2026-12-23), as the plan proposed; the user may overrule any of these:**
- merges are never stopped. HLD:352 lists a superseded lead's merges among what the flag stops, while the epic says never a running merge, and the plan follows the epic. A merge, everything under it, and a target with a merge under it are kept.
- a shared daemon fails closed. Nothing in the repo detects Claude's background daemon (HLD:61), so a root that another session shares, or whose command line is no claude, gets no target, and plain tidy says so. If CLAUDE_PID names such a daemon on this machine, the flag has nothing to stop there.
- `--delete-origin` covers only `board/*` and `release/v*` on origin, the branches of the worktrees this epic tidies (HLD:351), never `story/*`.
- a `board/plan-*`, `board/scope-*` or `board/stage-v*` worktree is removed only once its PR merged. One that closed unmerged stays for `swarm.sh board-pr done`, which also clears a closed plan's critic.json, after which `next` names the stage again. For those three kinds, the Done when's "merged or closed" is met through board-pr done.

**Folded into v0.49.0 (2026-12-26):** on the user's choice, this epic's stories no longer wait on stage3-exit. They build now beside stage 3's last ports and ship in the one v0.49.0 release, which is cut once they and stage 3 have merged. port-guard is done, so the guard is Go on main. A story's text that says it waits on stage3-exit is out of date.

**Your part:**

- You or the lead: type tidy's flags. The drive never does.
- Lead: set these stories ready only after the last port patch is cut.
