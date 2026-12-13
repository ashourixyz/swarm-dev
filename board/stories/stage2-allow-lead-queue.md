---
kind: code
status: ready
fix: true
touches: [scripts/allow/stage-2/prq-bases-switch.md, scripts/allow/stage-2/next-epic-order-idle.md]
estimate_lines: 300
---

# Allow entries for the 49 wait --lead fixtures the v0.47.2 stage run found

The stage-2 run from v0.45.0 to v0.47.2 (https://github.com/ashourixyz/swarm-dev/actions/runs/49112365296, job diff-run-repeat) found 49 differing fixtures that no allow entry explains, and 5 hunks of `scripts/allow/stage-2/review-open-threads-gate.md` that did not apply.
stage2-exit's **Step 3, read on v0.47.2** section has the detail. Two causes:

- 48 fixtures (`lead_noagent_*`, `lead_stuck_*`, `lead_queue_*`): https://github.com/ashourixyz/swarm-dev/pull/1933 moved the `gh pr list -R o/r --state open ... isCrossRepository` call from a bash subshell into the binary. So it moved from a child `calls:` stream to `calls:fg`. Those fixtures came in https://github.com/ashourixyz/swarm-dev/pull/1958, https://github.com/ashourixyz/swarm-dev/pull/1964 and https://github.com/ashourixyz/swarm-dev/pull/1968, after #1933, so no PR's own run saw it.
  Add their hunks to the existing `scripts/allow/stage-2/prq-bases-switch.md`, #1933's entry.
  Not a new file: entries apply in the order their files were added, and a new one would sort after review-open-threads-gate's, whose 5 hunks need these lines moved first.
- `lead_queue_idle_fails`: one new stderr line, `warning: the idle check failed (touches_rows.py --idle); ...`, most likely from https://github.com/ashourixyz/swarm-dev/pull/1948 (`internal/touchesrows/idle.go:121`), which reads every epic's front matter.
  Confirm the cause by running the fixture on both trees, then add a new entry `scripts/allow/stage-2/next-epic-order-idle.md` for #1948 with that one hunk.
  If the cause is another PR, name that PR's slug instead.

Draft the hunks with `tests/diff_run.sh --stage 2 --draft <v0.45.0 tree> <v0.47.2 tree>` and keep each to the exact lines the run shows.
Change no code: this story only explains differences.

**Done when:**
- (1) `tests/diff_run.sh --stage 2 <v0.45.0 tree> <v0.47.2 tree>` passes locally with the new hunks: every fixture is the same or explained, and review-open-threads-gate applies 194 of 194 hunks. The PR quotes its summary lines.
- (2) `tests/diff_run.sh --base` on the PR passes, and `scripts/select-tests.sh --run` passes.
- (3) The PR body names each of the 49 fixtures under its cause.
