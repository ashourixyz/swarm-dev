---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [base-port, readers-exit, port-agent-starts]
needs: base-port: RepoDir.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/story/exists.go, internal/story/exists_test.go, cmd/swarm/build_exists.go, bin/ported/_build-exists, bin/lib/board.sh:build_exists]
estimate_lines: 120
easy: false
---

# build_exists runs in Go

No deps in this epic. Uses iface.Repo and base-port's RepoDir. build_exists (bin/lib/board.sh) moves to internal/story as BuildExists: the worktree, or a story/<slug> branch, git bounded. Entry `_build-exists <repo-dir> <slug>`; bash build_exists becomes one binary_run line for build_story, no_agent_lines (lifecycle.sh:5252) and merge's stacked_on (merge.sh:4740), with no line of merge.sh changed (contradictions).

**Done when:**
- (1) build_exists is one binary_run line. (2) Go tests from the bash's recorded answers: a worktree, a branch only, neither, a repo git cannot read. On a worktree copy without .git they go red with the branch case dropped; quoted. (3) tests/idle_ready_test.sh, stacked_status_test.sh and restart_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean. (4) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
