---
kind: code
status: ready
fix: true
risk: high
touches: [bin/lib/merge.sh:wait_pr, bin/lib/merge.sh:watch_prs, bin/gh-shim/gh, docs/reference-merging.md:wait-pr, docs/port/swarm-names.tsv:SWARM_GH_ETAG row, tests/gh_conditional_test.sh]
estimate_lines: 250
easy: false
---

# wait-pr and watch send conditional requests, so an unchanged poll costs no API call

The user asked for this on 2026-12-04. That evening the swarm used all 5,000 of the hour's core API calls, and every `gh` call failed until the reset. In the hour before, `swarm.sh wait-pr` made 1,640 calls, `swarm.sh watch` 1,416 and `swarm.sh merge` 1,001, over about 25 agents (from .swarm/gh-calls.tsv). Most of those polls read a PR, its check runs or the open PR list when nothing had changed since the last read.

GitHub does not count a request answered `304 Not Modified` against the rate limit. Make the REST reads that wait-pr and watch repeat conditional: keep each URL's last `ETag` and body under `.swarm/gh-etag/` (one file per URL, written atomically), send `If-None-Match` with it, and on a 304 use the kept body. A 200 replaces both. A missing or unreadable kept file means a plain request. The answer the callers see is the same either way.

Write it in bash or in the existing gh shim, not as a new Python file: the Go port's rules add no Python. Keep every call's time bound. Two agents polling the same URL at once must not mix up one file's ETag with another's body: write the pair together, and read them together.

**Done when:**
- With a stub gh that answers a URL's first request with 200 and an ETag, and any request carrying that ETag in `If-None-Match` with 304, two wait-pr polls of an unchanged PR send the ETag on the second and print the same result as two plain polls.
- The same holds for watch's open-PR list read.
- With the kept file deleted or corrupt, the poll falls back to a plain request and gives the same result.
- `.swarm/gh-calls.tsv` marks a 304 call so `swarm.sh flow`'s gh numbers can tell free calls from counted ones.
- Each case is in tests/gh_conditional_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
