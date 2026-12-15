---
kind: code
status: ready
fix: true
touches: [internal/findingsopen/open.go:commitFor, internal/findingsopen/open_test.go]
estimate_lines: 120
---

# Read the board's story history once per next, not one git log -S per finding

Fixes https://github.com/ashourixyz/swarm-dev/issues/2137.

`findingsopen` decides whether a declined finding was filed by running `git log --all -1 --since=<day> -S<text> -- stories` once per logged finding (internal/findingsopen/open.go:232, called from :89). Pickaxe diffs every commit in range, so with many findings and a long history the searches run one after another for minutes or hours, and `next` stalls past its own deadline. This repo's own findings log has about 2,100 rows.

Replace the per-finding search with one read: a single `git log --all --since=<oldest day among the rows> -p --format=... -- stories` (or the added and removed lines only), then match each finding's text against that output in memory, keeping each row's own `--since` day. The answer per finding stays the same: commitFound when a commit since its day added or removed the text under stories/. Keep commitFailed when the one git call fails or is cut, so Open keeps the row, as today.

**Done when:**
- An open_test.go case with 50 findings runs exactly one `git log` call (counted through the fake git the tests already use), not 50. Falsified by reverting: the count is 50.
- The existing commitFound, commitAbsent and commitFailed cases pass unchanged, including a finding whose text was added before its own day (not found) and after it (found).
- A failed or timed-out git call keeps every row, as today.
