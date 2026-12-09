---
kind: code
status: later
depends_on: []
touches: [bin/lib/reports.sh:findings]
estimate_lines: 150
easy: false
---

# swarm.sh findings leaves out new tests that came from a stacked parent's files

Out-of-scope finding on https://github.com/ashourixyz/swarm-dev/pull/1649 (rules-unchecked): 19 Go tests with no FAIL line in the PR body were from the stacked parents' files. rules-unchecked was the most frequent finding kind in the window (31 PRs). When a PR is stacked, findings should count only the tests the PR's own commits add, not those its parent branch brings.

**Done when:**
- A test with a stacked PR whose parent adds tests lists only the PR's own new tests as missing FAIL lines.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
