---
kind: lead
status: blocked
epic: lead-loop
depends_on: [refused-merge-line, collect-exit-steps]
needs: refused-merge-line: the lines each class prints, and any class named for merge-rows-go.; collect-exit-steps: the new exit text.
---

# Lead: tell issues 2032 and 2037 what shipped here

Epic's Your part. After refused-merge-line and collect-exit-steps merge, comment on https://github.com/ashourixyz/swarm-dev/issues/2032 with each refusal class's wait --lead line, the classes named for merge-rows-go, what port-merge still carries, and the PR URL. Comment on https://github.com/ashourixyz/swarm-dev/issues/2037 that next's exit now names the steps, with the PR URL; the review restart stays with review-next-go (port-review-agent).

**Done when:**
- Issue 2032 and issue 2037 each have a comment naming the merged PR and what is still open, with its carrier.
