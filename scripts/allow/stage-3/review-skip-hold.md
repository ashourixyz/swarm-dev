---
story: review-skip-hold
pr: 2574
kind: fix
---

# A risk: high story whose PR body records only a codex skip is held for the lead

codex_loop_gate's skip line, for a risk: high story, passes only beside a clean codex run or a fallback's review, and otherwise stops the review agent, so the merge waits for the lead.

## review_brief_risk_high stdout

```diff
-A `codex skipped: <why>` line passes this gate too, though no codex reviewed the diff: you still do
-not read it, and pass the line on instead, as your review's second line and in your reply, so whoever
-merges sees it.
+This story is risk: high, so a `codex skipped: <why>`
+line passes this gate only beside a codex run that came back clean or a `reviewed by fallback <model>: <why>`
+line. With the skip as the body's only record of the loop, no reviewer read the diff: you still do not
+read it, and stop with `stopped: no reviewer read the diff of a risk: high story (codex skipped: <why>)`,
+as above, so the merge waits until a reviewer has read it.
```
