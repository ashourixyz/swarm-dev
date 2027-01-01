---
kind: code
status: ready
epic: gh-api-switch
depends_on: []
touches: ["internal/reconcile/reads.go:Batch and batchRead", "internal/reconcile/board.go:Board"]
estimate_lines: 80
easy: false
---

# reconcile reads PRs one at a time when its batch is refused

reconcile reads up to 50 PRs in one GraphQL batch (internal/reconcile/reads.go:282). When GitHub's limit refuses the batch, reconcile ends with a RateLimitError (board.go:108). `next`, the drive and every merge run it, so the board stops moving.

- A batch refused by the limit gives no answers, and is not asked again in that run. The single reads that exist for a PR the batch did not answer then run.
- gh-shim-rest later turns those single reads into REST. Until it lands, they are refused too.
- A single read refused by the limit ends reconcile as it does today, so a spent budget on both sides makes one failed batch and one failed read, not fifty.
- Nothing else in what reconcile decides changes: a PR not read is unread, never merged or closed.

**Done when:**

- A test with a stub gh that refuses `api graphql` and answers `pr view` and `pr list`: a board with a merged, a closed and an open PR ends up as it does with the batch. Put the old return back and it goes red.
- A test with a stub that refuses both: reconcile ends with the RateLimitError after one batch and one single read, and changes no story.
