---
status: active
parent: after-ports
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.49.0
depends_on: [port-close, port-story, port-review-agent, port-board-writers, port-board-pr, port-reconcile, port-merge, port-merge-base, port-wait-pr, newest-lead, gh-budget, shared-pr-read]
---

# The `gh_api` setting: GraphQL or REST for the swarm's own reads

## Goal

HLD goal 22: the swarm's own GitHub reads can use either GraphQL or REST, and `auto` picks the bucket with more left. The story weighs conditional REST reads first, and may drop the setting with its reason on record (HLD:406, open question 5).

## Done when

**Done when:**
- With `gh_api` set to `graphql` and to `rest`, each of the swarm's own reads that is Go by then gives the same answer, one case per read, and `auto` uses the bucket with more left. Each read still in bash is listed with its port. Or the story's weighing finds conditional REST reads better, and the setting is dropped with that reason on record.

## Plan order

The plan starts with the weighing story as a gate: conditional REST reads against a `gh_api` setting (HLD:406, open question 5). If the setting is dropped, that story is the epic. If it survives and the read ports come to more than 8 stories, the plan splits this epic by package (merge and release reads; the watch, waitpr, reconcile, stalls, leadqueue and review reads) before writing them.

## Out of scope

- Reads that are not the swarm's own (the user's `gh` calls).
- The rest of after-ports: tidy (after-ports-tidy) and the three lead items (after-ports-lead-items).

## Constraints

- A new setting is a feature, and a merged feature blocks every patch until the next minor (docs/reference-merging.md:1721). Nothing here merges until the last port patch is cut (HLD:483).
- The GraphQL reads are Go now (contradiction 15, settled by port-wait-pr, port-merge-base and port-reconcile). They live in about 15 files across 8 packages: internal/merge (headgreen, queue, queued, queued_rate, stop, poll, gh), internal/release/mergereads.go, internal/reconcile/reads.go, internal/watch, internal/waitpr, internal/review/threads.go, internal/stalls/read.go and internal/leadqueue/queuedrop.go, with internal/ghrate for `auto`.
- `gh_api` needs a REST form for each read. Two have none today: review threads (internal/review/threads.go:46) and the merge queue's state (internal/merge/stop.go:30-32). The two forms must give one answer, or a merge decision changes with the bucket.
- A new setting is a file bin/settings/345-gh_api (after 340-patch_batch), with its row in docs/reference-models.md and a Levers line in AGENTS.md.
- Listed on the plan's board PR under the carve-out (HLD:474): `gh_api`'s choice point in internal/merge, and any change to internal/release/mergereads.go.
- stage3-exit lists stage 3's markers and names, so a new name is added there.
- It carries `stage: v0.49.0`.

**Areas:** internal/merge/stop.go, internal/merge/headgreen.go, internal/merge/poll.go, internal/merge/queue.go, internal/merge/gh.go, internal/release/mergereads.go, internal/reconcile/reads.go, internal/watch/reads.go, internal/waitpr/checks.go, internal/review/threads.go, internal/stalls/read.go, internal/leadqueue/queuedrop.go, internal/ghrate/budget.go, bin/settings/345-gh_api, docs/reference-models.md:settings, docs/method.md:configuring a project, AGENTS.md:Levers, tests

**Folded into v0.49.0 (2026-12-26):** on the user's choice, this epic's stories no longer wait on stage3-exit. They build now beside stage 3's last ports and ship in the one v0.49.0 release, which is cut once they and stage 3 have merged. port-guard is done, so the guard is Go on main. A story's text that says it waits on stage3-exit is out of date.

**Your part:**

- You: your go of 2026-12-13 covers the carve-out stories here. The plan's board PR lists them.
- Lead: set these stories ready only after the last port patch is cut.
