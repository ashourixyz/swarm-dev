---
kind: code
status: later
depends_on: []
touches: [.github/workflows/diff-run.yml, .github/workflows/speed.yml]
estimate_lines: 60
easy: false
---

# diff-run and speed take the PR's current base, not the one GitHub froze when the PR opened

Out-of-scope finding on https://github.com/ashourixyz/swarm-dev/pull/1563 (stale-state): diff-run.yml and speed.yml take the base tree from github.event.pull_request.base.sha, which GitHub leaves at main as it was when the PR opened, so a PR goes red on fixtures it never touched once main changes their output. A memory note (swarm-dev-diff-run-frozen-base) works around it by merging main right before each push. Take the merge-base of the PR's head and the current base branch instead.

**Done when:**
- A workflow test (or a dry run of the step) shows the base tree is the merge-base with the current main, not the event's base.sha.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
