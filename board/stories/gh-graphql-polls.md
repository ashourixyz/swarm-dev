---
kind: code
status: later
fix: true
risk: high
depends_on: [gh-limit-backoff]
needs: gh-limit-backoff (the .swarm/gh-rate budget record and the poll loops' backoff, which this extends to the GraphQL budget)
touches: [bin/lib/merge.sh:wait_pr, bin/lib/merge.sh:watch_prs, bin/lib/merge.sh:pr_poll_graphql, docs/reference-merging.md:wait-pr, tests/gh_graphql_polls_test.sh]
estimate_lines: 280
easy: false
---

# wait-pr and watch read a PR's state and checks in one GraphQL query, so polls spend the GraphQL budget instead of REST

The swarm ran out of its 5,000 REST calls an hour four times between 2026-12-04 21:41 and 2026-12-05 10:32 UTC, while its GraphQL budget (5,000 points an hour, counted apart) sat mostly unused: 4,626 points were left at 10:39 UTC with REST at 0. `wait-pr` and `watch` make several REST calls per poll (the PR, its check runs, its commit status, the open-PR list). One GraphQL query can return a PR's state, head, mergeability and its checks' status rollup, usually for 1 point.

Move the repeated poll reads of `wait-pr` and `watch` to one GraphQL query each (a new helper, pr_poll_graphql), keeping what they print and exit with exactly as today. Keep each call's time bound. Record the GraphQL budget from the reply (rateLimit { remaining limit resetAt }) in the same file gh-limit-backoff writes for REST, and back off on GraphQL's own budget the same way. Fall back to today's REST reads when the GraphQL query fails, or its budget is below 2% (and say so once on stderr), so neither budget alone can stop the loops. Merges and one-off reads stay on REST.

The user asked for this on 2026-12-05, to be built after v0.35.0 ships and before the Go port resumes. It is `later` until the lead sets it `ready` then.

**Done when:**
- With a gh stub, one `wait-pr` poll of a PR makes one GraphQL call and no REST call, and prints the same green, red, pending and conflict results as the REST path for the same fixture states.
- One `watch` poll makes one GraphQL call for the open-PR list and their checks, and no REST call.
- With the GraphQL stub failing, or its recorded budget below 2%, the poll uses the REST reads and prints the one stderr line.
- The GraphQL budget from the reply is recorded and the loops back off on it as gh-limit-backoff does for REST.
- Each case is in tests/gh_graphql_polls_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
