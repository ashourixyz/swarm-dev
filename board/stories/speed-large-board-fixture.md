---
kind: code
status: ready
touches: [tests/speed_list.txt, tests/diff_fixtures_large_board.sh, tests/speed_run.sh, AGENTS.md § Working on this repository]
estimate_lines: 130
---

# The speed run times status and next on a board of several hundred stories

From the v0.45.0 retro (memory note swarm-dev-port-readers-fail-closed). The speed job's process-start counts pass on its 26-story fixture board while the real board explodes: with 627 stories, status --all went from 637 binary starts to 2,948. A reader that starts one process per story passes the 20% check on a small board.

Change: a new tests/diff_fixtures_large_board.sh with fixtures that build a large board, most stories blocked, across several epics, and run `status --all` and `next` on it. Their names go in tests/speed_list.txt.

Re-scoped by the lead on 2026-12-12, after the first build (PR #1983) measured two problems:
- A reader that starts the binary once per story raised status_large_board's process starts 26% (1952 to 2453) but its wall time only 5.6%. The wall-time check alone never fails it, so the job must also fail on process starts.
- The 500-story board took the speed job from 10-21 minutes to 31-34 minutes on every PR, past wait-pr's 30-minute limit. The board must be smaller.

So, in addition to the fixtures:
- tests/speed_run.sh fails a command whose merge-commit run starts more processes than the base's by more than 15% and at least 50 starts, beside its wall-time rule. Pick the numbers so the rule has headroom on today's fixtures; state the measured margins in the PR.
- The large board is the smallest that still makes a once-per-story reader fail the new start-count rule (try 150 to 250 stories).
- AGENTS.md's paragraph on the `speed` job gains one sentence for the start-count rule, as its own line.

**Done when:**
- (1) The speed job runs the new fixtures and passes on this PR, and the PR quotes their rows.
- (2) In a worktree copy, a reader made to start one process per story fails the new start-count rule on the new fixture; the PR quotes the failing line.
- (3) The speed job's run on this PR takes under 25 minutes; the PR quotes the job's duration.
- (4) No command in tests/speed_list.txt fails the start-count rule on this PR's own run (head against base).
- (5) The diff-run job passes, and scripts/select-tests.sh --run passes.
