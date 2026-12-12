---
kind: code
status: ready
fix: true
touches: [bin/lib/merge.sh:cached_read, bin/lib/board.sh:queued_prefetch, internal/reportcache/cache.go, internal/reportcache/cache_test.go]
estimate_lines: 160
---

# A GitHub read cut at next's deadline still lands in the cache

Filed from https://github.com/ashourixyz/swarm-dev/issues/1938. On 2026-12-12 most of next's and status's gh reads were cut at 30 s on every pass under load. A read cut at the deadline is never cached, so the next run within 90 s misses again. queued_prefetch (bin/lib/board.sh, near line 610) also runs its origin reads and its PR-list reads one round after the other.

Change: a read cut at the deadline keeps running detached until it ends or its own timeout passes, and writes its answer to .swarm/report-cache/ as a read that finished does. The origin and PR-list reads run in one round. Any bash or Python this touches moves to Go in the same PR, as the user asked in the v0.45.0 retro.

**Done when:**
- (1) A test: a 40 s gh pr list stub is cut in the first next, its answer lands in the cache, and a second next within 90 s prints that repo's queued: lines with no list call.
- (2) Breaking the write turns it red; the PR quotes the FAIL line.
- (3) The speed job passes, and scripts/select-tests.sh --run passes.
