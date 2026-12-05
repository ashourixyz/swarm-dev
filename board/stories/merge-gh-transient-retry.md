---
kind: code
status: ready
fix: true
risk: high
touches: [bin/lib/merge.sh:merge_gh, bin/lib/merge.sh:ci_green, docs/reference-merging.md:merge, tests/merge_rules_test.sh]
estimate_lines: 180
easy: false
---

# `swarm.sh merge` retries a GitHub read that fails on a network error, instead of calling the head red

On 2026-12-05 between 09:40 and 10:05 UTC, 8 of 9 `swarm.sh merge` runs failed with `the head <sha> is not green: error gh api ...: read tcp ...: read: operation timed out` (or the same on `contents/.github/workflows/<file>` and `actions/workflows`). Every one of those PRs was green and reviewed, and `gh api rate_limit` answered in 0.3 s straight after. The reads timed out under load: about ten conductors and several merges share one connection to api.github.com. The merge treated a failed read of its CI gate as a red head, gave up, and someone had to run it again.

Where `swarm.sh merge` reads GitHub to decide whether a head is green or can merge (the check runs, the workflow list and files, the PR's commits for the dropped-lines check), a read that fails on a network error is retried before the merge gives up: up to 3 tries, with a short backoff (about 2, then 5 seconds), each within the call's existing time bound. A network error is a failure gh reports with no HTTP status: a timeout, a connection reset, EOF, or a TLS or DNS error. An HTTP error (404, 422, a 403 rate limit) is not retried here. When the last try fails, the message says the read failed on the network after 3 tries, not that the head is red.

**Done when:**
- With a gh stub that times out on a merge's first check-runs read and then answers green, the merge goes ahead and merges.
- With a stub that times out on every try, the merge stops after 3 tries, and its message names a network failure, not a red head.
- With a stub that answers 404 or 422, the merge makes one call and stops as it does today.
- Each case is in tests/merge_rules_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
