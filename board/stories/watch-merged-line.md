---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/watch/merged.go, internal/watch/merged_test.go, cmd/swarm/watch_merged.go, bin/ported/_watch-merged, bin/lib/merge.sh:watch_prs merged line, bin/lib/merge.sh:watch_merged, tests/watch_test.sh, tests/diff_fixtures_watch_merged.sh, docs/reference-building.md:watch merged line, AGENTS.md:watch command line, scripts/test-map.tsv:internal/watch merged row]
estimate_lines: 200
easy: false
---

# swarm.sh watch returns when a PR it watches merges, decided in Go

Rescoped in place to land in Go (v041-fixes-speed). https://github.com/ashourixyz/swarm-dev/issues/1502, ask 2: a conductor waiting on its `swarm.sh watch` for a PR it holds stories behind sleeps through that PR's merge (3h44m for conduct-deps-automerge on 2026-12-07). https://github.com/ashourixyz/swarm-dev/pull/1517 already builds this in bash on this story's branch (watch_merged in bin/lib/merge.sh, state .swarm/state/watch-seen, cases in tests/watch_test.sh). Rework that PR on its branch: keep its test cases and docs, and move the decision into Go. New file internal/watch/merged.go (the port-wait-pr stories add the rest of internal/watch): Merged(rows, seen) gives the watched story PRs that merged and are not yet reported, and the new seen set. Entry `_watch-merged <seen file>` in cmd/swarm/watch_merged.go reads the poll's rows on stdin, prints `merged: <slug> <pr-url>` once per PR, and writes the seen file through the store; marker bin/ported/_watch-merged. watch_prs runs it and returns when it printed a line, as it returns for an opened PR with --epic. The PR body says Refs #1502, or Closes #1502 when conductor-wait-idle has merged first. It names watch-switch as the story that deletes watch_prs' bash. watch_prs is also in ci-gate-switch's touches; that story waits on this one. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/watch/ passes with Merged cases: a watched PR that merged since the last poll, one already in the seen set, one still open, one closed unmerged. (2) tests/watch_test.sh (new on #1517's branch) has a case where a watched PR merges between polls: watch prints the merged: line once and returns, and the next watch run prints nothing for it. (3) tests/diff_fixtures_watch_merged.sh runs watch over a gh stub with no merged PR, and tests/diff_run.sh --base <base> is clean on it. (4) docs/reference-building.md's watch entry lists the merged: line as its own item. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
