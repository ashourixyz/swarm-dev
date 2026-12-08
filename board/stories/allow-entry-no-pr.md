---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [diff-run-merged-allow, ]
needs: diff-run-merged-allow: its PR's edits of scripts/allow/README.md and tests/diff_base_test.sh, which this edits after it.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_allow.py:pr key, tests/diff_base_test.sh:no pr case, scripts/allow/README.md:front matter pr line]
estimate_lines: 80
easy: true
---

# An allow entry needs no pr: line; diff-run reads the PR from the story's branch

Needs diff-run-merged-allow: its open PR (https://github.com/ashourixyz/swarm-dev/pull/1461) edits scripts/allow/README.md and tests/diff_base_test.sh, which this edits too. Retires the memory note swarm-dev-allow-entry-pr-number; the PR says so. tests/diff_allow.py requires pr: and refuses a non-number (:99-100), so a builder writes a guessed PR number before the PR exists. pr: becomes optional: diff-run takes the entry's story from its file name and the PR from the branch story/<slug>; a pr: that is given must still be a number, and two entries that give the same one are still refused. tests/diff_allow.py is the test harness, not swarm code, and no port story plans it: the change stays there, in place.

**Done when:**
- (1) tests/diff_base_test.sh has a case where an entry with no pr: applies to its story's branch, one where a non-number pr: is refused, and one where two entries share a pr: and are refused. (2) scripts/allow/README.md says pr: is optional, its own item. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
