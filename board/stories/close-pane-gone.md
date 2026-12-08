---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [readonly-folder, ]
needs: readonly-folder: bin/readonly/ and tests/readonly/, where _pane-gone registers as read-only.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/closepanes/gone.go, internal/closepanes/gone_test.go, cmd/swarm/pane_gone.go, bin/ported/_pane-gone, bin/lib/lifecycle.sh:close_pane still-open refusal, tests/diff_fixtures_close_pane.sh, scripts/allow/stage-2/close-pane-gone.md, scripts/test-map.tsv:internal/closepanes gone row, bin/readonly/_pane-gone, tests/readonly/_pane-gone]
estimate_lines: 180
easy: false
---

# swarm.sh close treats a pane herdr no longer has as closed, decided in Go

Needs readonly-folder: bin/readonly/ and tests/readonly/, where _pane-gone registers. Rescoped in place to land in Go (v041-fixes-speed). From the v0.39.0 run (2026-12-07): after https://github.com/ashourixyz/swarm-dev/pull/1435 merged by hand, `swarm.sh close codex-web-search` kept refusing with "it is still open, and its tab record keeps it" while herdr answered `pane_not_found` for its recorded pane, so `.swarm/state/codex-web-search` stayed. The refusal is close_pane (bin/lib/lifecycle.sh:2042), not bin/lib/agents.sh as the old touches said. New file internal/closepanes/gone.go (close-panes-go, port-close, adds the rest of the package later and reuses it): PaneGone(reply) reads herdr's answer to the close and says closed, gone or still open; `pane_not_found` and `pane <id> not found` (the forms build.sh:1031-1043 already treats as gone) count as gone. Entry `_pane-gone <pane>` in cmd/swarm/pane_gone.go asks herdr through the herdr adapter, with a context.WithTimeout deadline, and exits 0 for closed or gone, 1 for still open; marker bin/ported/_pane-gone. close_pane runs it in place of its own still-open test, so a gone pane clears the state and logs the close as a closed one does. It writes nothing, so it registers as read-only the way readonly-folder sets up: the files bin/readonly/_pane-gone and tests/readonly/_pane-gone. The PR names close-panes-go as the story that deletes close_pane's bash. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue. Its allow entry gives the real PR number (allow-entry-no-pr may still be building): write the newest issue number + 1 just before the push, then push and open the PR back to back.

**Done when:**
- (1) go test ./internal/closepanes/ passes with PaneGone cases for `pane_not_found`, `pane <id> not found`, an empty reply after a close, and a pane herdr still lists. (2) tests/diff_fixtures_close_pane.sh has fixtures, run by tests/diff_run.sh, where close's recorded pane is reported not found (the state file goes and an ok close line is logged) and where herdr still lists it (the same refusal as today, byte for byte); tests/diff_run.sh --base <base> differs only on the first, as the story's allow entry names. (3) tests/events_test.sh passes. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
