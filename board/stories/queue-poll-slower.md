---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/merge/queued.go:wait, internal/merge/queued_test.go]
estimate_lines: 40
easy: true
---

# A merge that waits in the merge queue reads GitHub once a minute

`swarm.sh merge` reads its PR every 20 seconds (`MERGE_POLL`) while the PR sits in the merge queue, where a group takes 15 minutes or more. On 2026-12-30 between 20:02 and 21:02 `.swarm/gh-calls.tsv` holds 1,302 GraphQL calls from `swarm.sh merge`, and the account's 5,000 GraphQL points for the hour ran out before 20:54, so other reads failed until 21:02.

**Scope:** while the PR is in the queue, the wait in `internal/merge/queued.go` naps 60 seconds between reads, or the poll it was given when that is longer. A poll set through `SWARM_MERGE_POLL` stays as set, so tests and callers that name one keep it. The waits before the PR is queued and after it has merged keep their 20 seconds.

**Done when:** a test in `internal/merge` drives a queued PR through several reads on a fake clock and fails when the nap between them is under 60 seconds with no poll set, and another shows a set poll is kept.
