---
kind: code
status: ready
fix: true
touches: [.github/workflows/speed.yml:the gate step and the steps it skips, scripts/speed-paths.sh, tests/speed_paths_test.sh, scripts/test-map.tsv, AGENTS.md:the speed paragraph]
estimate_lines: 90
---

# The speed job runs only on PRs that change the code it times

The user asked on 2026-12-13 whether the speed job is needed at all.
It costs about 17 minutes on every PR that is not board-only.
It failed on 2 of the 299 PR runs since 2026-12-11.
Meanwhile the stage run (v0.46.0 against v0.31.2) found 10 of 88 commands slower, `policy_roles` among them at 1.5 s to 4.5 s, so the per-PR job did not stop that creep either.
It stays: speed is the point of the Go port, and the stage exit reads its rows.
But a PR that changes no code it times gets nothing from it.
That covers a tests-only PR, a docs PR or a workflow change: both of today's story PRs ran it, as did the v0.47.2 release PR.

The fix:

- New `scripts/speed-paths.sh`, run by speed.yml's gate after the board-only gate.
  It prints `code` when the PR's changed paths (found as `scripts/board-only.sh` finds them) include any of `bin/`, `cmd/`, `internal/`, `hooks/`, `go.mod`, `go.sum`, `tests/speed_run.sh`, `tests/speed_list.txt` or a `tests/diff_fixtures_*.sh` file, and `none` otherwise.
  On `none`, speed.yml skips the timing and self-check steps and passes.
  A failed diff or read prints `code`, so the job runs in full.
- A `workflow_dispatch` run, such as the stage run's, always runs in full.
- AGENTS.md's speed paragraph says which paths start the timing.

Out of scope: a check that compares each tag with the last one, to catch slow creep. File it separately if the stage run shows it is needed.

**Done when:**
- (1) `tests/speed_paths_test.sh` covers a change under `internal/` (code), a tests-only change outside the speed files (none), a change to `tests/speed_list.txt` (code), a board-only change (none) and a failed diff (code).
- (2) On a worktree copy without `.git`, with the `internal/` prefix dropped from the list, the first case goes red; the PR quotes the FAIL line.
- (3) The test has a row in `scripts/test-map.tsv`.
- (4) zizmor, shellcheck and `scripts/select-tests.sh --run` pass.
