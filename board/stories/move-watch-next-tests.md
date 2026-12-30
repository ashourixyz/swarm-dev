---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/watch_cache_test.sh, tests/queue_test.sh, tests/next_reads_parallel_test.sh, tests/next_time_limit_test.sh, tests/diff_fixtures_next.sh, tests/test_helpers.sh, tests/test_shard_test.sh, cmd/swarm/moved_watch_next_test.go, scripts/test-map.tsv:watch-next tests, scripts/test.sh:watch-next tests]
estimate_lines: 389
easy: false
---

# Move the slow bash tests of watch's shared reads and next's limits to Go

Needs nothing. Follow **Moving a bash test to Go** in the epic. These 4 tests are 1167 lines and take 707 machine seconds in a full CI run:

- `tests/watch_cache_test.sh` (434 lines, 378 s)
- `tests/queue_test.sh` (283 lines, 100 s)
- `tests/next_reads_parallel_test.sh` (227 lines, 118 s)
- `tests/next_time_limit_test.sh` (223 lines, 111 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
