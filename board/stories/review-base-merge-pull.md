---
kind: code
status: ready
fix: true
touches: [bin/lib/build.sh:review_handoff, bin/lib/build.sh:review_at_head, tests/review_handoff_gaps_test.sh:base merge unchecked, tests/review_agent_test.sh:fast-forward]
estimate_lines: 150
---

# Restart a review on its own after the base is merged into its PR

Fixes the first half of https://github.com/ashourixyz/swarm-dev/issues/2037 (collect-exit-steps carries the second). Brought into v0.48.0 by the user on 2026-12-14, as a fix to bash in place. port-review-agent picks it up and names this story.

When the base is merged into the PR on GitHub mid-review, `merge_base_update` refuses with `base merge unchecked: ... head moved from ...` (bin/lib/merge.sh:834). The review brief (`review_handoff`, bin/lib/build.sh:1766-1773) reads that as a moved head: it writes `head moved:` and stops. `review_at_head` then refuses a new review agent, since the builder's worktree is at the old head (build.sh:1173-1177), and its `base_merged` exception passes only heads logged `base-merged` (merge.sh:1199). The lead had to nudge the builder, wait, move the review file aside and restart by hand.

1. In `review_at_head`, when the worktree is clean and its HEAD is an ancestor of the PR's head, fast-forward it (`git merge --ff-only <head>`) and go on. A worktree with changes, or one not behind, refuses as now.
2. In the review brief, name `base merge unchecked:` beside `base merged, red:` (build.sh:1779-1786): the agent nudges the builder to `git pull --ff-only origin story/<slug>`, then reviews the new head in the same session.

**Done when:**
- A tests/review_agent_test.sh case: a clean worktree one merge commit behind the PR's head is fast-forwarded and the review agent starts. Falsified by removing the fast-forward: it refuses, red.
- A case: a worktree with an uncommitted change is still refused.
- A tests/review_handoff_gaps_test.sh case: the brief names `base merge unchecked:` and the pull.
- docs/reference-building.md says it in the review-agent section, one sentence per line.
