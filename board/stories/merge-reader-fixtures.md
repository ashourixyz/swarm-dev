---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_merge_readers.sh]
estimate_lines: 220
easy: false
---

# Differential fixtures run merge's protected hold, its pinned grant and the release's plugin.json read, on the bash

Tests-only, on the bash: public-command fixtures that run the same command on both trees, for protected-switch, contents-switch and grants-port to keep clean. New tests/diff_fixtures_merge_readers.sh against the gh stub. `swarm.sh merge` under merge = agent on a story PR touching a protected path: held; in another letter case: held (any-case); under merge_protected = code with an internal/merge/ path: merged with its note; with .claude-plugin/: held; with plugin.json naming no repository: held, with own_unknown's note. `swarm.sh merge` on a moved head under an HLD merge grant: refused, as merge_grant's PR_MOVED path (bin/lib/merge.sh:281-287) does. `swarm.sh merge --release` reading plugin.json at the head and base through pr_contents: a file, a 404 and a 500.

**Done when:**
- `tests/diff_run.sh --base origin/main HEAD` runs every new fixture and is clean, on the bash. The PR body shows from a worktree copy that the moved-head fixture's output changes when merge_grant ignores exit 3, and the code fixture's output changes when OWN_CODE drops internal/merge/.
