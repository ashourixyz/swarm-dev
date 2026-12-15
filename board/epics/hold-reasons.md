---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.48.0
depends_on: []
---

# Say why a PR is held, and let money PRs merge under merge_costs

## Goal

HLD goals 6 and 7, the v0.48.0 part of merging. `grants <PR URL>` says why it holds a PR, and a review agent passes that reason on. A test shows `merge_costs = on` working from a passed review to the merge. flow's lead queue no longer counts such a PR as the user's.

## Done when

**Done when:**
- `swarm.sh grants <PR URL>` prints a `held: <why>` line and no `merge` line in each case where it gives a bare answer today: a protected path (the line names the path), a `costs: money` story's PR, a PR no story lists, a board repo it cannot read, an hld/ PR that plans nothing, and the fail-closed file check. One fixture each. For a PR with no hold it prints what it prints today.
- The money hold follows merge's rule. Under merge = agent with merge_costs = on, grants prints no money hold. With merge_costs off, or under merge = human, it does. Both are tested.
- `_reader pr-hld` prints and exits as it does today on every grants fixture. The reason travels as a value of its own, never inside the HLD path.
- A fixture of a board outside a repo, with `prs:` only in .swarm/board-state/, pins that grants finds the story. Issue 2041 is told the result. If the test cannot pass, the `story/<slug>` fallback is planned as a second story and listed for the user.
- Under merge = human, the review agent's brief tells it to give the operator the reason grants printed. A test on the brief's text fails without the sentence.
- A test runs as a `costs: money` story's review agent, with a pinned head, under merge = agent and merge_costs = on: the PR merges. The test goes red with merge's review-pane path or costs_lifted broken. With merge_costs off the PR is held.
- `swarm.sh flow`'s lead_queue section counts no wait on the user for that story under merge = agent with merge_costs = on, and counts one with it off.
- One place in the docs says how to turn merge_costs on and what it gives up. The usage line (bin/swarm.sh:41), docs/reference-lead.md:1430, commands/swarm.md and commands/plan-hld.md say what grants now prints.

## Out of scope

- `swarm.sh review` telling the conductor a merge_costs PR waits to be merged: that line is bash (bin/lib/board.sh:1715) and rides review-mark-go in port-reconcile.
- merge's own line for a protected PR under merge = human, `no HLD grants merge for it` (bin/lib/merge.sh:378): bash, so it rides merge-protected-go in port-merge.
- `wait --lead`'s UserMerges (internal/prqueue/stops.go:100-126): it lifts under merge_costs already, and lead-loop owns it.
- `merge --asked` (merge-asked).
- Changing what is held.

## Constraints

- internal/merge is a protected package (AGENTS.md:370). The grants story is listed on the plan's board PR under the carve-out (HLD:473).
- merge's grant check shares Find through `_reader pr-hld`, and reads an empty answer as no grant (bin/lib/merge.sh:369-378, cmd/swarm/reader_prhld.go:116-135).
- Find gives a bare empty answer at internal/merge/prhld.go:115, :121, :126, :146 and :157. A value shown to a person says what it means (rules.md:15).
- grants is Go with differential fixtures (tests/diff_fixtures_grants.sh), so a changed line needs the story's allow entry. A usage-line edit needs an fx_usage hunk.
- Agents read `none` as no grant (tests/grants_test.sh, tests/grant_pinned_head_test.sh). The reason must not read as a grant.
- merge lifts the money hold only under merge = agent with merge_costs = on (bin/lib/merge.sh:502-513, internal/graph/costs.go:130-132). grants reads `costs:` by that rule; it reads none today.
- The lookup reads `prs:` from the state file before the front matter (internal/storyprs/storyprs.go:29-30). A fallback would go in storyprs.Stories, which merge's story lookup shares (cmd/swarm/reader_prhld.go:118), and the HLD warns it widens who gets a grant (HLD:416).
- The one unfixed lead-queue site is flow's: internal/leadqueue/waits.go:285-290 asks Board.CostsMoney, which never reads merge_costs (internal/leadqueue/board.go:355-372).
- The brief runs grants only under merge = human (bin/lib/build.sh:1735-1738). Under merge = agent the reason is merge's own `held:` line. The sentence lands in place (HLD:232), and the PR names the port story that carries the review brief.
- The merge lift is tested already, outside a review pane (tests/merge_costs_setting_test.sh:58-65).
- Docs change in the same PR (AGENTS.md:74). docs/reference-merging.md:143 stays true until `merge --asked` ships.
- It carries `stage: v0.48.0`.
- A story here may make a port story wait on it, but never waits on a port story, or on a story of an epic whose depends_on names a port epic (shared-pr-read, wake-floor). A plan or board PR that adds a depends_on here quotes a cycle walk (board/stories/order-board.md, Proofs). stages-and-releases' docs-pass story waits on this epic, the six group-1 gates wait on its from-tag story, and every port epic waits on a group-1 epic, so such a line closes a cycle that raises no error, and group 1 never readies.

**Areas:** internal/merge, cmd/swarm, internal/storyprs, internal/leadqueue, internal/sections, bin/lib/build.sh, bin/swarm.sh, commands, tests, docs, README.md

**Your part:**

- You: your go of 2026-12-13 covers the story that changes internal/merge/prhld.go. The plan's board PR lists it.
- You: if the trace fails, say go on the fallback story when its board PR lists it.
- Lead: tell issue 2041 whether the state-file route works, and whether the fallback was added.
