---
kind: code
status: ready
fix: true
depends_on: []
touches: [.github/workflows/speed.yml, tests/speed_run.sh:SHARD, tests/speed_run_test.sh:shard cases, docs/reference-merging.md:the speed check, AGENTS.md:speed job paragraph]
estimate_lines: 150
easy: false
---

# The release's speed check runs in shards and finishes well inside its limit

The speed job (.github/workflows/speed.yml:38-40) times every command in tests/speed_list.txt (about 130) on two trees, five runs each, in one job capped at 45 minutes. A release dispatches it with `base` set to the prerelease tag, and it now takes about that long.
On 2026-12-22 the v0.48.7 release check (run 51048299372) was cancelled at the 45-minute limit in its "Time each listed command" step. A cancelled run on main also counts as main red, which freezes merges until a rerun passes. A PR's run, which times only what its change touches, is not affected.

Run the timing in shards, as diff-run.yml already does with tests/diff_run.sh's `SHARD=i/N`:
- tests/speed_run.sh takes `SHARD=i/N` and times only every Nth command of tests/speed_list.txt, starting at i. With SHARD unset it times them all, as today.
- speed.yml runs the timing as N shard jobs (4, unless the numbers say otherwise), plus a final job named `speed` that fails when any shard did. A PR's required-check and gate behaviour are unchanged: the final job keeps the name `speed` that `swarm.sh merge` waits on.
- The self-check step (one extra exec on `usage`) runs once, not in every shard.
- Each shard keeps a timeout well above its own run time, and the PR quotes the shard times from a dispatched run.

**Done when:**
- tests/speed_run_test.sh has cases for SHARD: each shard of 1/3, 2/3 and 3/3 times a disjoint set, together they cover every listed command, and with SHARD unset it times them all. Each fails with the change reverted, and the PR quotes the FAIL lines.
- A `speed.yml` run dispatched on the PR's branch with `base` set to the newest tag passes, and every shard finishes in under half its timeout. The PR links the run and quotes each shard's time.
- A PR's own speed run on this PR passes, and its required `speed` check reads the same as before.
- docs/reference-merging.md and AGENTS.md say the release run is sharded.
- shellcheck, zizmor (the workflow pins every action to a commit SHA) and scripts/select-tests.sh --run pass.
