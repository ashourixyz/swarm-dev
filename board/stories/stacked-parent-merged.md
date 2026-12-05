---
kind: code
status: ready
touches: [bin/lib/lifecycle.sh:stacked children, docs/reference-building.md:Stacked builds, tests/backlog_test.sh]
estimate_lines: 200
easy: false
---

# A stacked story's PR moves on by itself once its parent merges

A user of another swarm saw a story built on another story stop at review about 35 times, and re-stacked each by hand. In swarm-dev a stacked story starts on its parent's branch, and its PR body says `Merge after <parent PR URLs>`. Once the parent merges, the child's PR still holds the parent's commits under their old SHAs. The squash merge put them on main under a new SHA, so the child conflicts or shows a stale diff until someone merges main in and its review starts again.

When `swarm.sh merge` (or reconcile) sees a parent merge, find each open story stacked on it: its `depends_on` names the parent, and its PR body says `Merge after` the parent's PR. Send its builder a nudge to pull its branch, merge origin/<base> in, keep its own changes, and push. Then the conductor's usual flow starts the review on the new head. With no builder open, list the child for the lead as a `restack: <slug> <PR URL> (parent <p> merged)` line from `wait --lead`.

**Done when:**
- A parent's merge sends each stacked child's open builder the restack nudge, once per parent merge. This is in tests/backlog_test.sh or a new test file the PR lists.
- A child with no builder open gets the `restack:` line from `wait --lead`, and docs/reference-building.md § Stacked builds and docs/reference-lead.md give it.
- A story that is not stacked on the merged PR gets nothing.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
