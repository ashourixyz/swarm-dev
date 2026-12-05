---
kind: code
status: ready
fix: true
risk: high
touches: [bin/gh-shim/gh:rate headers, bin/lib/merge.sh:rate_reset, bin/lib/merge.sh:wait_pr, bin/lib/merge.sh:watch_prs, bin/lib/lifecycle.sh:wait_lead, docs/reference-lead.md:rate, docs/port/swarm-names.tsv:SWARM_GH_RATE row, tests/gh_rate_backoff_test.sh]
estimate_lines: 250
easy: false
---

# The swarm's poll loops slow down as the GitHub API budget runs low, instead of running it to zero

The swarm used all 5,000 core API calls an hour four times between 2026-12-04 21:41 and 2026-12-05 10:32 UTC. Each time, the poll loops (`swarm.sh watch`, `wait-pr`, `wait --lead`) went on at full speed until the budget hit 0. After that, every gh call failed until the reset, and merges stopped on "API rate limit exceeded" partway through. Nothing reads how much budget is left before it polls. gh-conditional-polls (merged, ships in v0.35.0) makes an unchanged poll free, but polls that do change, and every other read, still count.

The gh shim (bin/gh-shim/gh) records the X-RateLimit-Remaining, X-RateLimit-Limit and X-RateLimit-Reset of the last REST reply it saw in .swarm/gh-rate (one line, written atomically, no lock needed for a single small write). The poll loops read that file before each poll. Below 20% of the limit they poll at twice their interval, below 10% at four times, and below 2% they wait until the reset time it records, plus a few seconds, saying once on stderr that they are waiting for the API budget and until when. A missing, old (from before the reset time it records) or unreadable file means the normal interval. `rate_reset` (bin/lib/merge.sh) stays as it is. Merges and one-off reads are not slowed: only the loops that repeat.

**Done when:**
- With .swarm/gh-rate at 15% of the limit, a `watch` poll loop under a stub clock sleeps twice its interval. At 5% it sleeps four times its interval.
- At 1%, with a reset time 120 s ahead, it sleeps until just after the reset and prints the one waiting line.
- With no file, an unreadable one, or one whose reset time has passed, it sleeps its normal interval.
- The shim writes the three values from a stubbed gh reply's headers.
- Each case is in tests/gh_rate_backoff_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
