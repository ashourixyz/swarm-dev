---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.48.0
depends_on: []
---

# Upgrade, guard prompt, test cap and tidy fixes for v0.48.0

## Goal

HLD goals 25 to 29, the v0.48.0 part. `upgrade` waits for a running merge. The `cd <dir>;` rule is in the prompts of the roles that hit it. The test cap follows load. The dropped-lines check's false holds are fixed. Review wait is split into its causes.

## Done when

**Done when:**
- `upgrade` skips or waits for an agent whose merge is running, and that merge ends as it would with no upgrade.
- The survey roles' prompt and the fallback reviewer's prompt each hold the line on the guard's `cd <dir>;` rule. A test on each text fails without it.
- `scripts/test.sh` takes no test slot while load per core is above `max_load`, takes one below it, and never passes `~/.swarm/test-cap`. A run held by load prints the load and `max_load` while it waits, and starts once load falls.
- Each of the 15 holds a person merged past is named with what it dropped. The ones that dropped no line pass the check after the fix. The other 21 of the 36 are fixtures that still hold.
- `swarm.sh flow` splits review wait into waiting on a stacked parent, merges of main and their CI, a review agent that stopped, and review rounds. The parts and a named remainder add up to the whole. Run once on the real repo, it names the largest cause, and a lead story takes that to the user.

## Out of scope

- The fix for the largest cause of review wait: its epic is not under this HLD's `epics` grant, and the user agrees it through /epic once the measure names it (HLD:469).
- The wake floor (wake-floor) and the six flakes (flakes).
- Splitting internal/iface/iface.go, unless the measure names conflicts as the largest cause.
- A new setting for the test cap.

## Constraints

- The upgrade fix lands in place in bash (upgrade_work, bin/lib/lifecycle.sh:4776), and its PR names upg-hold-go in port-upgrade (HLD:247). A merge can wait up to 2 hours (internal/merge/waiter_ends.go:27), so an upgrade can too.
- The survey roles' prompt is Markdown (commands/plan-hld.md, commands/plan-epic.md). The fallback reviewer's is bash text in bin/lib/build.sh, which review-shared-rules-go ports. One sentence lands in place (HLD:232).
- `scripts/test.sh` is this repo's own runner, and agentenv-go (port-agent-starts) also touches it. `max_load` is one project's setting and the cap file is the machine's, so the change helps this board only. A wait for a slot has no time limit today (HLD:459).
- The dropped-lines check is in internal/merge/dropped*.go, a protected package: its stories are listed under the carve-out. dropped-lines-go, dropped-hold-go and dropped-switch (port-merge-base) touch the same files and need a depends_on.
- That a person merged past a hold does not show that no line was dropped (HLD:110). The fix starts by reading the 15 PRs.
- The measure is one read, not a poll. It runs once on the real repo, after `gh api rate_limit`, and the PR says so (AGENTS.md:392-398). Its lead story waits on the measure's story alone.
- A flow section is one file under internal/sections with a marker under bin/sections/flow. A zero shown to a person says what it means (rules.md:15). Past PRs have no stopped-agent event, so the split says what it cannot tell for them.
- It carries `stage: v0.48.0`.
- A story here may make a port story wait on it, but never waits on a port story, or on a story of an epic whose depends_on names a port epic (shared-pr-read, wake-floor). A plan or board PR that adds a depends_on here quotes a cycle walk (board/stories/order-board.md, Proofs). stages-and-releases' docs-pass story waits on this epic, the six group-1 gates wait on its from-tag story, and every port epic waits on a group-1 epic, so such a line closes a cycle that raises no error, and group 1 never readies.

**Areas:** bin/lib/lifecycle.sh, bin/lib/build.sh, commands/plan-hld.md, commands/plan-epic.md, scripts/test.sh, internal/merge, internal/sections, internal/outcomesjoin, bin/sections, docs, tests

**Your part:**

- You: your go of 2026-12-13 covers the stories that change the dropped-lines check. The plan's board PR lists them.
- You: read the measure's result and agree the review-wait fix's epic through /epic. The `epics` grant does not cover it.
- Lead: run the measure once on the real repo and bring you the result as a lead story.

## Review wait, measured

Measured 2026-12-15 (review-wait-measure, PR #2166): one `swarm.sh flow --since 2026-11-13`, run once from main's own `bin/swarm.sh` at ddd2777f (main checkout, the installed v0.47.3 lacks the section), 08:43:02Z to 08:46:40Z, exit 0. Rate limit read just before: GraphQL 4724/5000 (reset 08:52:23Z), core 4893/5000 (reset 09:20:08Z). outcomes-pr-cache-widen (gh-budget, #2062) had merged.

**Declined (user, 2026-12-15):** no fix epic for the largest cause (merges, 388 min, 26%) yet. The run saw only about 9 hours of events (36 PRs), since this machine's events.tsv starts at the move, so it is no 30-day measure. Measure again once the 30 days are on one machine.
