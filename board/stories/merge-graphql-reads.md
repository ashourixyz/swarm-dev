---
kind: code
status: later
depends_on: [gh-graphql-polls]
needs: gh-graphql-polls (pr_poll_graphql, the GraphQL budget record and its fall-back to REST, which this reuses)
touches: [bin/lib/merge.sh:merge check reads, docs/reference-merging.md:merging, tests/gh_graphql_polls_test.sh:merge reads]
estimate_lines: 260
easy: false
---

# swarm.sh merge reads a PR's check runs and statuses through GraphQL, after measuring what it costs

`swarm.sh merge` is the swarm's biggest REST user in normal running. In the hour from 12:00 UTC on 2026-12-06, the gh log (`.swarm/gh-calls.tsv`) shows 467 REST calls from merge, mostly paged reads of `commits/:id/check-runs` and `commits/:id/status`, against 98 from `wait-pr` and 137 from `watch`. Those two moved most of their polls to GraphQL in https://github.com/ashourixyz/swarm-dev/pull/1331.

Measure first. GitHub's rate limit showed 13 GraphQL points used in that hour, while the gh log marked about 600 calls `graphql`. The log seems to mark every `gh pr` command as GraphQL whether or not GitHub charges it that way. Find out which, and fix the log's label if it is wrong. Then measure the real cost: the points one merge's check reads would take as GraphQL (from `rateLimit { cost remaining }` in the reply), against the REST calls they take today.

If the measurement shows a saving, move merge's head check reads (check runs and commit statuses on the pinned head, and the same reads it repeats while it waits) to one GraphQL query each, as wait-pr does. Keep what merge prints and decides exactly as today. Fall back to REST, as pr_poll_graphql does, when the GraphQL budget is low or the query fails. Record the GraphQL budget from the reply in the same file the REST budget uses. If the measurement shows no saving, close the story with the numbers in its PR and change only the log's label.

`later` until the user starts it: they asked to file it on 2026-12-06.

**Done when:**
- The PR body gives, for one merge on a real PR, the REST calls before and the GraphQL points after, from the reply's `rateLimit` and the gh log.
- The gh log labels a call `graphql` only when it is a GraphQL request.
- With a gh stub, merge's head check reads go through GraphQL and print the same lines as the REST path for green, red, pending and missing checks. With the GraphQL budget below the low mark, or a failed query, they fall back to REST. These are in tests/gh_graphql_polls_test.sh, or the test file the PR names.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
