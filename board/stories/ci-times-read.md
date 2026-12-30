---
kind: lead
status: blocked
epic: bash-tools-out
easy: true
depends_on: [test-runner-delete]
needs: test-runner-delete: the runs to measure start with its merge.
touches: [board/epics/bash-tools-out.md:CI times]
estimate_lines: 0
---

# The CI times hold with every test in Go

**Scope:**

- The lead's step; no builder. The epic's Done when 6, and the parent's, need numbers from 20 pull requests and 20 merge queue runs after test-runner-delete merged.
- Read the runs once with `gh run list` and `gh run view --json jobs`, after `gh api rate_limit`. For each PR head that is not board-only, and for each merge group, take the time from its first job's start to its last required job's end, then the median of each set. From the logs of test, go-checks-shard and macos-shard, take each Go package's longest time in one job.
- Bars: PR median 10.3 min or less, merge queue 12.4 min or less, no Go package past 5 min in one job. On 2026-12-30 the macOS shards ran 354 to 403 s on main with three shards; no-agent-tests adds a fourth.
- If a bar is missed, file a story with the job, the package and its seconds: one more shard in go.yml or macos.yml is the usual answer. The epic stays open until the numbers hold.

**Done when:**
- The epic's report gives both medians with the 20 run links behind each, and the slowest package of each job with its seconds.
- Each of the three numbers is at or under its bar. One over it has a filed story, and the epic is not closed.
