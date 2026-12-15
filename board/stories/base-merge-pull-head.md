---
kind: code
status: ready
fix: true
touches: [bin/lib/build.sh:review_rule, tests/review_agent_test.sh]
estimate_lines: 90
---

# On `base merge unchecked:`, have the review agent fast-forward its worktree itself, and nudge the builder only when one is open

Fixes https://github.com/ashourixyz/swarm-dev/issues/2205.

When `swarm.sh merge` has GitHub merge the base into a PR and cannot show the new head brings only the base (`merge_base_update`, bin/lib/merge.sh:803-860), it refuses with `base merge unchecked:` and asks for a review of the new head. On GovAIUnit/cv-sift#108 (v0.47.2) no builder was open, nothing pulled the new head into the story's worktree, and review-agent refused (`worktree is at 5c92440, not the PR's head ddfa98e`) until the lead ran `git pull --ff-only` by hand; that day had 6 such `review-stopped` interventions.

v0.48.0 (#2135) added `review_fast_forward` (bin/lib/build.sh:1174): `review_at_head` now fast-forwards a clean worktree that is behind a head adding only merges, as GitHub's base merge is. So `review-agent --next` on that head already moves the worktree. What is left is the review agent's brief (`review_rule`, bin/lib/build.sh:1814-1817): on `base merge unchecked:` it tells the agent to nudge the builder to pull, then review the new head. With no builder open, `swarm.sh tell` refuses with `could not reach`, and an agent that stops on that refusal stalls the story again.

Change the brief: the agent moves its pass aside and runs `review-agent --next` at once, since that fast-forwards a clean worktree itself; it nudges the builder only when the worktree has uncommitted changes or has moved off the PR's line (when review_fast_forward cannot move it), and a `could not reach` refusal there goes into the stop note for the conductor, not a stop of its own.

**Done when:**
- A review_agent_test.sh case: a story with no builder open, a clean worktree at H, and the PR's head GitHub's merge of the base onto H; `review-agent --next <slug> <PR URL>` fast-forwards the worktree to the new head and starts the round, with no tell. Falsified by breaking review_fast_forward: it refuses as today.
- A case: the worktree has an uncommitted change; review-agent refuses as today, naming the uncommitted change.
- The brief text for `base merge unchecked:` says to run `review-agent --next` first and to nudge only when it refuses; a brief test pins the line.
