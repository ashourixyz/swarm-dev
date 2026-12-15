---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.48.0
depends_on: []
---

# Spend less of the GitHub budget: wait out rate limits, cache reads, gate heavy reports

## Goal

HLD goals 19 to 21, the budget work whose code is Go today. `merge` waits for the reset and keeps the PR queued. Heavy reports refuse below half the budget. A story's PRs are read once when they can no longer change, and a workflow file at a commit is read once.

## Done when

**Done when:**
- A `swarm.sh merge` whose queued read fails on a spent budget prints that it waits for the reset `gh api rate_limit` names. While it waits the PR stays queued, auto-merge stays on and merge keeps its claim. After a fake-clock reset the same head merges. A rate-limited read never counts toward the three failed reads that stop the PR. The CI wait's deadline moves by the wait. At merge's whole wait it stops the PR as it does today, and says so.
- `wait-pr` and `watch` still slow down on a low budget: their tests stay green.
- `flow`, `outcomes`, `optimise`, `retro` and `dataset` each refuse when the GraphQL or the REST budget is below half, with a line that names the budget and its reset time, and make no other gh call. Above it they run.
- A run of `flow`, `outcomes` or `dataset` after another, in either order, makes no `gh pr list --head` for a story whose PRs cannot change: one with no PR that is still blocked, or one whose PRs are all merged or closed. Run once on the real repo after `gh api rate_limit`, a flow-then-outcomes pair makes fewer such calls than the 756 of 2026-12-13, by the share the plan states.
- A second use of the CI gate at one commit reads no workflow file again.

## Out of scope

- The shared read of a repo's open PRs (shared-pr-read): watch's read is bash.
- `gh_api` (after-ports).
- reconcile's crash on a rate-limited read (port-reconcile).
- Any new repeating read of GitHub.

## Constraints

- The give-up that took PR 2031 out of the queue is Go: three failed reads in a row call stop (internal/merge/queued.go:148-153), which turns auto-merge off and dequeues (internal/merge/stop.go:50-53). `rate limit` counts as a transient error (internal/merge/gh.go:48). Contradiction 8.
- ci_gate queued runs for MERGE_CI_SECONDS, 1800 (bin/lib/merge.sh:3, :2815), and a timer ends it at merge's whole wait (:2781, :2809-2813). Both stop the PR, so no head merges unwatched (:2774-2775). Merge never exits with the PR still queued.
- The whole wait is 2 hours (internal/merge/waiter_ends.go:27), and `upgrade` waits on a running merge, so an upgrade can wait that long.
- The error names no reset time. bash reads it from `gh api rate_limit` (rate_reset, bin/lib/merge.sh:3235-3238), and wait-pr moves its deadline by the wait (:3546-3549). A limit with budget left is GitHub's secondary one: it retries at the poll.
- internal/ghrate is not on main: gh-rate-go creates it (board/stories/gh-rate-go.md:8, port-wait-pr). A protected package cannot import it (AGENTS.md:370), so the reset reader inside internal/merge is a second copy. The story says so, and gh-rate-go's re-read notes it.
- Merged PRs are cached already (internal/report/merged.go:113-133). The repeat is the per-story read (internal/outcomes/meta.go:185), cached only for a story off the board (:148, :158). On 2026-12-13 flow made 470 such calls from 13:59 to 14:05 and outcomes 286 from 14:28 to 14:32 (.swarm/gh-calls.tsv). Contradiction 18.
- The reports spend both budgets: `pr list` and `pr view` are GraphQL (internal/report/gh.go:171, internal/sections/flow_throughput.go:381), optimise calls `api graphql` (cmd/swarm/optimise.go:356), and `gh api` is REST. dataset runs outcomes' report (cmd/swarm/dataset_cmd.go:34).
- Workflow reads are internal/merge/files.go:257-282, with no cache. The cache is a new file in internal/merge, keyed by repo, commit and path.
- Every story that changes internal/merge is listed on the plan's board PR under the carve-out (HLD:473).
- The reports' tests stub gh. The one run on the real repo follows AGENTS.md:392-398, and the PR says so.
- A change that adds gh reads says which caller in .swarm/gh-calls.tsv pays for them (HLD:372).
- It carries `stage: v0.48.0`.
- A story here may make a port story wait on it, but never waits on a port story, or on a story of an epic whose depends_on names a port epic (shared-pr-read, wake-floor). A plan or board PR that adds a depends_on here quotes a cycle walk (board/stories/order-board.md, Proofs). stages-and-releases' docs-pass story waits on this epic, the six group-1 gates wait on its from-tag story, and every port epic waits on a group-1 epic, so such a line closes a cycle that raises no error, and group 1 never readies.

**Areas:** internal/merge, internal/outcomes, internal/report, internal/sections, internal/ghcache, cmd/swarm, docs/reference-models.md, AGENTS.md, tests

**Your part:**

- You: your go of 2026-12-13 covers the stories that change internal/merge: merge's wait for the reset and the workflow-file cache. The plan's board PR lists them.
- Lead: run the flow-then-outcomes pair once on the real repo, after `gh api rate_limit`, and put the counts on the PR.
