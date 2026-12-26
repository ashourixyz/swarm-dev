---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.49.0
depends_on: [port-merge]
---

# swarm.sh merge --asked: merge a PR the operator names

## Goal

HLD goal 5. The operator can have the swarm merge one PR they name: `swarm.sh merge --asked "<the user's words>" <PR URL>`, from the lead's pane only, on the Go that port-merge leaves.

## Done when

**Done when:**
- From the lead's pane, `merge --asked` merges a PR held for each of: `costs: money`, a protected path, merge = human with no grant, and no story listing it. One case each.
- It still refuses each case of HLD:277-285, one test each: a story not in review, a head not all green (pending and no checks included), a head that is not the pinned one, dropped base lines, a base that moved, is red or cannot be read, an epic set active with no ticket, a board PR that changes a `costs:` line, a PR not open or with another merge waiting, and the queue's and the method's refusals.
- On a draft, the first run marks it ready and merges nothing. No merge happens while the CI that marking started runs. A second run, once that CI is green on the pinned head, merges.
- It refuses a PR that changes .claude-plugin/plugin.json, and refuses to go with --board, --lead or --release.
- The merge's line in .swarm/events.tsv holds the user's words with tabs, newlines and the field separator removed. With words that hold `the user merges it`, `wait --lead` does not count the PR as the user's.
- In an agent's session the guard refuses a command that holds `--asked`, the `HERDR_ENV=` and `env -u HERDR_ENV` forms included. From a review agent's pane merge itself refuses.

## Out of scope

- `merge --asked` past a head that is not all green, a red base, the retro gate, the pinned head, the dropped-lines check or the review gate.
- Widening `--lead`.
- A superseded lead's refusal in merge (after-ports-lead-items). The two epics both change internal/merge: their clashing stories get a depends_on across the epics when planned.

## Constraints

- A new flag is a feature, and a merged feature blocks every patch until the next minor (docs/reference-merging.md:1721). Nothing here merges until the last port patch is cut (HLD:483).
- merge has no Go body until port-merge's merge-run-go and merge-switch land. `--asked` depends on merge-refuse-red-base, so the red-base check exists first (HLD:265).
- The guard is Python inside hooks/merge-guard.sh (check_cmd, :303-316) until port-guard, which waits on port-merge and port-upgrade (board/epics/port-guard.md:4). Contradiction 10: the epic's first story is that decision, and no other story is ready before it.
- merge's pane check trusts the caller's environment (bin/lib/merge.sh:303, :313), so the guard's refusal is the second check. The guard tells an agent's session by SWARM_AGENT (hooks/merge-guard.sh:363).
- A new code path enforces every rule the old paths do (rules.md:13). Every refusal in bin/lib/merge.sh:1731-1910 is kept or lifted by name.
- merge marks a draft ready once its checks pass, then fails, so that run merges nothing (bin/lib/merge.sh:1899-1901, internal/review/ready.go:224).
- `wait --lead` matches `the user merges it` in a merge's outcome (internal/prqueue/stops.go:58). Free text goes only in the outcome column (bin/lib/agents.sh:929-931).
- Every story here touches merge or the guard, so each is listed on the plan's board PR under the carve-out (HLD:473).
- The lead's instructions (commands/swarm.md) say `--asked` takes only words the user typed to it in that session. A pasted message is not the user asking (HLD:428).
- `--asked` changes the usage line, the clash rule and the docs' command forms (AGENTS.md:182, docs/reference-merging.md:143).
- It carries `stage: v0.49.0` only if the guard's refusal lands in place. If it waits for port-guard, the epic gains that depends_on and carries no `stage:`.

**Areas:** internal/merge, cmd/swarm, hooks, internal/prqueue, commands/swarm.md, docs, AGENTS.md, README.md, tests

**Planned (2026-12-25):** seven stories: asked-flag, asked-plugin-refusal, asked-guard, asked-holds, asked-human, asked-unlisted and asked-go.
Their depends_on:
- asked-flag: stage3-exit.
- asked-plugin-refusal: stage3-exit and asked-flag, whose parsed `--asked-file` path its step gates on.
- asked-guard: stage3-exit, which already waits on port-guard, so it has no depends_on on pg-switch.
- asked-holds: stage3-exit, asked-plugin-refusal and asked-guard.
- asked-human: stage3-exit, asked-plugin-refusal and asked-guard.
- asked-unlisted: stage3-exit, asked-plugin-refusal and asked-guard.
- asked-go: none. Its **You:** step can be answered now.

The three lifts wait on asked-plugin-refusal and asked-guard for safety, not for code they call: no build of main should lift a hold while a version bump could pass `--asked-file`, or before the guard refuses the flag in an agent's session (HLD:428).
asked-holds, asked-human and asked-unlisted share no touches part, so they build at the same time. Where a case needs two of them, whichever builds second adds it.
The flag reads the user's words from a file the lead writes with its Write tool, or from stdin, never from the command line, so a backtick or `$( )` in them never runs.

Every code story is `risk: high`: each changes internal/merge or internal/guard, which decide whether a PR merges past a hold for the user.

Carve-out (HLD:474): the six code stories, asked-flag, asked-plugin-refusal, asked-guard, asked-holds, asked-human and asked-unlisted. None names env:. The user's go of 2026-12-16 (HLD:539-541) covers them, so five are written `blocked` and ready as stage3-exit and their depends_on finish. asked-guard is written `later`.

The guard's home is the lead's default, awaiting your confirmation: the Go guard, after port-guard. asked-go's **You:** step asks it. On (a), the default, the lead sets asked-guard `blocked`, drops this epic's `stage: v0.49.0` and adds `port-guard` to its depends_on, as the constraint above says. On (b), the Python hook as a named exception, the lead rewrites asked-guard to land before pg-switch.

**Folded into v0.49.0 (2026-12-26):** on the user's choice, this epic's stories no longer wait on stage3-exit. They build now beside stage 3's last ports and ship in the one v0.49.0 release, which is cut once they and stage 3 have merged. port-guard is done, so the guard is Go on main. A story's text that says it waits on stage3-exit is out of date.

**Your part:**

- You: decide where the guard's refusal of `--asked` lands (contradiction 10): in the Python hook in place, as a named exception, or after port-guard, which puts `--asked` after v0.49.0.
- You: your go of 2026-12-13 covers the `merge --asked` stories. The plan's board PR lists them.
- Lead: set these stories ready only after the last port patch is cut.
- Lead: pass `--asked` only words you typed to it in that session.
