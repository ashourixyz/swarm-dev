---
kind: code
status: blocked
epic: port-story
risk: high
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stack/stack.go, internal/stack/stack_test.go, internal/stack/testdata/, scripts/test-map.tsv:internal/stack row]
estimate_lines: 220
easy: false
---

# The stacked start is a Go library

No deps in this epic. Uses internal/events, iface.Repo, iface.CodeHost and internal/unblock's Board.OpenPR, all on main. Rules package internal/stack. Start (stack_start, bin/lib/build.sh:2038-2076): each parent's branch fetched and its open PR read through unblock.Board.OpenPR, or a typed no-PR result the caller turns into blocked; the worktree on the first parent with --no-track; each other parent merged, with -S under sign_commits; a conflict aborted and the parent left out (`<p>: conflicts with <q> in <files>`); any other failure removing the worktree and branch (worktree remove --force, branch -D); the stacked event `ok (on <merged>[; left ...])`. Brief (stack_brief) and Clash (merge_clash). Git and gh each bounded. Start and Brief have no caller yet: story-port wires them and deletes the bash. open_pr is already one binary_run line, `_reader open-pr` (bin/lib/board.sh:1277, cmd/swarm/reader_unblock.go, https://github.com/ashourixyz/swarm-dev/pull/1878), so this story ports none of it. risk high: the failure path deletes a worktree and a branch.

**Done when:**
- (1) Go tests from the bash's recorded outputs on a fixture repo: two parents merged, one left out on a conflict, a merge failing with no conflict (no worktree or branch left), a parent with no open PR, and sign_commits on. On a worktree copy without .git they go red with --no-track dropped and with a conflicted merge not aborted; quoted. (2) tests/stacked_status_test.sh, stacked_restack_test.sh, close_test.sh, close_exact_tab_test.sh and restart_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- It keeps stack-parent-open-pr's start on the parent's open PR branch (issue 2068): its tests/stacked_test.sh case (https://github.com/ashourixyz/swarm-dev/pull/2105) passes unchanged.
