---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [tests/diff_run_test.sh:two copies compare clean]
estimate_lines: 80
easy: false
---

# tests/diff_run_test.sh's "two copies compare clean" check passes every time in the merge queue

On 2026-12-08 the merge queue dropped two board-only PRs on the same check: tests/diff_run_test.sh, `FAIL two copies compare clean: exit 1, not 0`, in test-shard (3): https://github.com/ashourixyz/swarm-dev/pull/1603 (run 48081904891) and https://github.com/ashourixyz/swarm-dev/pull/1605 (run 48086779336). Both PRs change only board files, main's push runs on the same trees passed, and a retry of 1603 passed. So the check fails now and then on an identical tree. diff-run's fixtures were split into four parallel shards that day (https://github.com/ashourixyz/swarm-dev/pull/1571), which may have made the race likelier.

Find why two identical copies sometimes compare unclean (an unmasked timestamp, pid, temp path or ordering in a fixture's output, or a shared temp file between shards), and fix it in the fixture or the masking, not by retrying. Name the fixture and line that differed.

**Done when:**
- The PR names the fixture and the output line that differed between two identical copies, with the diff, from a reproduction.
- `make test TESTS=tests/diff_run_test.sh` passes 20 runs in a row on a Linux runner (or a container), quoted, where it failed before.
- The fix fails when removed (proved on a worktree copy, as AGENTS.md says): the reproduction shows the unclean compare again.
