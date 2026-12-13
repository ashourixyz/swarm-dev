---
kind: code
status: blocked
epic: gh-budget
fix: true
depends_on: [merge-rate-limit-wait]
needs: merge-rate-limit-wait: the queued wait's rate-limit branch and its stderr line
touches: [tests/merge_queue_test.sh:rate-limit wait case]
estimate_lines: 70
easy: false
---

# A bash test shows merge waiting out a spent budget with its claim held

Tests only. Needs merge-rate-limit-wait's wait on main. tests/merge_queue_test.sh, new case in two parts, on a stub gh. Part 1: the queued read fails once with `API rate limit already exceeded`, and `api rate_limit` answers GraphQL remaining 0 with a reset 15 s ahead. The binary's Deps.Sleep is real time (cmd/swarm/cigate.go:32), so the wait is real, and 15 s leaves room on a slow runner. The test waits for the wait line on merge's stderr, not on a timer, then runs `_merge-waiter claim` of the PR from another pid. Then the stub's next read is MERGED at the same head. Part 2: SWARM_MERGE_WAIT_LIMIT is set so the whole wait runs out during a 60 s reset wait. Not changed: bin/, cmd/, internal/. The two parts add about 25 s to the file; the PR gives the file's time before and after.

**Done when:**
- (1) Part 1 prints the wait line, logs no disablePullRequestAutoMerge or dequeuePullRequest call, and merges the same head. The claim from another pid refuses, naming the first merge.
- (2) Part 2 ends with merge_look's limit line, and the gh log shows both stop calls.
- (3) Each part goes red on a worktree copy without .git with merge-rate-limit-wait's rate-limit branch removed, so the read counts and merge never prints the wait line. The PR quotes the FAIL lines.
- (4) tests/merge_queue_test.sh and scripts/select-tests.sh --run pass.
