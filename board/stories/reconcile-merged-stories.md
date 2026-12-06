---
kind: code
status: ready
fix: true
touches: [bin/lib/board.sh:reconcile, tests/reconcile_pull_test.sh:merged stories]
estimate_lines: 160
easy: false
---

# reconcile finishes every story whose PR has merged, so no hourly script is needed

A user of another swarm found stories left on the board after their PR merged. They run a script every hour that finishes them, at one gh call per story, about 900 GitHub API calls an hour on a 100-story board. A user of another swarm reported this on 2026-12-06. The user asked to ship it in the next release.

Find first why reconcile misses them on their board. Candidates: a story whose `prs:` line names no PR, so it was found by `gh pr list --head story/<slug>`; a PR under a moved repo owner; a PR merged by hand or through the merge queue; a story still `ready`, not in review. Fix each cause found. Then read the merged PRs in one call per repo, not one per story (for example `gh pr list --state merged --search` over the window since the last reconcile), and match them to stories.

**Done when:**
- The PR body names each cause found, with the board state that shows it.
- With a stand-in board where each cause is present, reconcile finishes every merged story. This is in tests/reconcile_pull_test.sh.
- A board of 100 stories costs at most a few gh calls per reconcile, in a stand-in test that counts them.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
