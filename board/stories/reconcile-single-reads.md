---
kind: code
status: ready
epic: gh-api-switch
depends_on: []
touches: ["internal/reconcile/reads.go:Batch and batchRead", "internal/reconcile/board.go:Board", "internal/reconcile/build.go:branchPR"]
estimate_lines: 150
easy: false
---

# reconcile reads PRs one at a time when its batch is refused

reconcile reads up to 50 PRs in one GraphQL batch (internal/reconcile/reads.go:282). When GitHub's limit refuses the batch, reconcile ends with a RateLimitError (board.go:108). `next`, the drive and every merge run it, so the board stops moving.

- A batch refused by the limit gives no answers, and is not asked again in that run. The single reads that exist for a PR the batch did not answer then run.
- gh-shim-rest later turns `pr view` into REST. Until it lands, that read is refused too.
- The read by branch (`branchPR`, `pr list --head <branch> --state merged`) never gets a REST form in the shim, since REST finds no fork's PR there. So reconcile makes its own, used only when the limit refused the GraphQL one: `gh api` on `repos/<o>/<r>/pulls` with `state=closed`, `head=<owner>:<branch>` and `per_page=100`, the newest with a `merged_at`. Story branches are the repo's own, so a fork's PR of the same name is rightly not found, and a PR not found is not merged, which keeps the worktree. The count of open PRs for the branch is read the same way with `state=open`. A full page, or a read that fails, is unread.
- A single read refused by the limit ends reconcile as it does today, so a spent budget on both sides makes one failed batch and one failed read, not fifty.
- Nothing else in what reconcile decides changes: a PR not read is unread, never merged or closed.

**Done when:**

- A test with a stub gh that refuses `api graphql` and answers `pr view` and `pr list`: a board with a merged, a closed and an open PR ends up as it does with the batch. Put the old return back and it goes red.
- A test with a stub that refuses every GraphQL command, `pr list` among them, and answers `gh api repos/...`: a ready story with a worktree and no `prs:` entry, whose branch's PR merged, is finished as it is with the batch. So is one with a closed-unmerged PR newer than the merged one, and one whose branch has no PR keeps its worktree. Take the newest closed PR as merged and it goes red.
- A test with a stub that refuses both: reconcile ends with the RateLimitError after one batch and one single read by each API, and changes no story.
