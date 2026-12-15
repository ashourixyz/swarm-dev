---
kind: code
status: ready
fix: true
touches: [scripts/diff-run-branches.sh:stacked_parents, tests/diff_run_branches_test.sh]
estimate_lines: 80
---

# Apply a stack_on_clash parent's allow entry in diff-run, as for a depends_on parent

scripts/diff-run-branches.sh `stacked_parents` walks only a story's `depends_on` chain (`parents_of`, :102-113) to find the parents whose allow entries diff-run applies. A story that `stack_on_clash` stacked on another, through its `stacked_on:` with no depends_on line, gets none of its parent's entries. Its diff-run shard then fails ALLOW-FAIL on the parent's own differences until the parent merges, and no builder fix can turn it green. On 2026-12-15, review-brief-held-reason was stacked this way on review-base-merge-pull (#2135). Its diff-run-shard (3) went red, which drove a step-up to Fable, and it cleared only when #2135 merged.

Make `parents_of` also read the story's `stacked_on:` slugs, from the same front matter and the base's copy of the story, so a stack_on_clash parent is walked like a depends_on parent.

**Done when:**
- A tests/diff_run_branches_test.sh case: a story with `stacked_on: [p]` and no depends_on, where p's allow entry is in the checkout and HEAD holds origin/story/p. stacked_parents prints story/p. Falsified by reverting: it prints nothing for p.
- The depends_on cases still pass unchanged.
