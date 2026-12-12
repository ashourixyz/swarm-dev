---
kind: code
status: ready
touches: [tests/speed_list.txt, tests/diff_fixtures_large_board.sh]
estimate_lines: 90
---

# The speed run times status and next on a board of several hundred stories

From the v0.45.0 retro (memory note swarm-dev-port-readers-fail-closed). The speed job's process-start counts pass on its 26-story fixture board while the real board explodes: with 627 stories, status --all went from 637 binary starts to 2,948. A reader that starts one process per story passes the 20% check on a small board.

Change: a new tests/diff_fixtures_large_board.sh with fixtures that build a board of 500 stories, most blocked, across 25 epics, and run `status --all` and `next` on it. Their names go in tests/speed_list.txt.

**Done when:**
- (1) The speed job runs the new fixtures and passes on this PR, and the PR quotes their rows.
- (2) In a worktree copy, a reader made to start one process per story fails the 20% check on the new fixture; the PR quotes the line.
- (3) The diff-run job passes, and scripts/select-tests.sh --run passes.
