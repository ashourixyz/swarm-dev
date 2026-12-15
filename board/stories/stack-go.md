---
kind: code
status: blocked
epic: port-story
risk: high
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stack/stack.go, internal/stack/openpr.go, internal/stack/stack_test.go, internal/stack/testdata/, cmd/swarm/open_pr.go, bin/ported/_open-pr, bin/lib/board.sh:open_pr, scripts/test-map.tsv:internal/stack row]
estimate_lines: 270
easy: false
---

# The stacked start is a Go library, and bash's open_pr runs the binary

No deps in this epic. Uses internal/events, iface.Repo and iface.CodeHost, all on main. Rules package internal/stack. Start (stack_start, bin/lib/build.sh:1967-2005): each parent's branch fetched and its open PR read, or a typed no-PR result the caller turns into blocked; the worktree on the first parent with --no-track; each other parent merged, with -S under sign_commits; a conflict aborted and the parent left out (`<p>: conflicts with <q> in <files>`); any other failure removing the worktree and branch (worktree remove --force, branch -D); the stacked event `ok (on <merged>[; left ...])`. Brief (stack_brief) and Clash (merge_clash). Git and gh each bounded. Start and Brief have no caller yet: story-port wires them and deletes the bash. open_pr (bin/lib/board.sh:2981) moves here as OpenPR, with the same gh argv, as entry `_open-pr <repo-dir> <slug>`; bash open_pr runs the binary for stack_start, handover_brief and merge's stacked_on, with no line of merge.sh changed. risk high: the failure path deletes a worktree and a branch.

**Done when:**
- (1) Go tests from the bash's recorded outputs on a fixture repo: two parents merged, one left out on a conflict, a merge failing with no conflict (no worktree or branch left), a parent with no open PR, and sign_commits on. On a worktree copy without .git they go red with --no-track dropped and with a conflicted merge not aborted; quoted. (2) open_pr is one binary_run line. tests/stacked_status_test.sh, stacked_restack_test.sh, close_test.sh, close_exact_tab_test.sh and restart_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- It keeps stack-parent-open-pr's start on the parent's open PR branch (issue 2068): that story's tests/stack_on_clash_test.sh case passes unchanged.
