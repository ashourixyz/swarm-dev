---
kind: lead
status: ready
epic: shared-pr-read
depends_on: []
touches: [board/epics/shared-pr-read.md:Done when]
---

# Lead: the user restates the epic's Done when 3, which this plan does not meet as written

The epic's Done when 3 says a `wait-pr` or `wait` on a PR the shared copy holds makes no read of that PR's head inside one `watch_poll`.
The plan does not meet it, and no small story can:
- wait-pr's head comes inside its own per-PR GraphQL checks query (internal/merge/poll.go pollGQLRead), every 20 s, with the check suites, statuses, workflow runs, base branch, state and changed files the shared list does not hold. Dropping the head from it would split one query in two and spend more.
- wait-pr's separate REST head read (internal/waitpr/head.go:54-72) runs only once the GraphQL budget is spent. A story that took the head from the copy there saved one REST read on that path only, about 330 lines for little, so the plan dropped it.
- wait --past's head read is still bash (bin/lib/agents.sh:1129-1146), and the epic's Out of scope bars a bash change.
- wait --lead's heads readers (internal/prqueue/heads.go) read heads of many PRs at once, which the plan did not trace.

shared-graphql-list's PR lists each head read they still make, and why, as the Done when's second sentence asks.

**You:** pick one, and the lead edits the epic's Done when 3 to match in a board PR:
1. Restate Done when 3 as "the PR lists each read of a PR's head wait-pr and wait still make, and why", which shared-graphql-list meets.
2. Keep it as written: the lead plans a story for wait --lead's heads readers and one that splits wait-pr's query, each to be weighed against what it saves.

**You:** at the next release, say whether this epic ships in the next port patch, as planned (`fix: true` stories, no new setting), or waits for v0.49.0, since a machine-wide folder on by default is arguably a new feature.

**Done when:**
- board/epics/shared-pr-read.md's Done when 3 says what the user picked, in a merged board PR, and that PR quotes the user's answer on the patch-or-minor question.
