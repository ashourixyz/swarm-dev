---
kind: code
status: later
fix: true
touches: [tests/tell_queue_test.sh, tests/merge_rules_test.sh, tests/wait_lead_test.sh, scripts/test-map.tsv]
estimate_lines: 250
easy: false
---

# The slowest test files no longer set a 5-minute floor on every CI run

Each CI run is as long as its slowest test-shard, and a shard is as long as its slowest file. In main's CI run 47643135023 on 2026-12-06 the slowest files were tests/tell_queue_test.sh (323 s), tests/merge_rules_test.sh (305 s), tests/wait_lead_test.sh (285 s), tests/upgrade_test.sh (225 s), tests/codex_unavailable_test.sh (194 s) and tests/next_test.sh (190 s). Every PR run, merge-queue run and main run waits on them, and CI ran about 100 times that day. The user chose this over paid faster runners (https://github.com/ashourixyz/swarm-dev/pull/1345), which saved about a minute a run.

Split the three slowest files into files of their own by what they check, or cut the time they spend waiting (fixed sleeps, polls slower than they need), keeping every check they make today. A split file keeps its parent's `tests/test_helpers.sh` source line, its SLOW or SERIAL marking where it still needs one, and its rows in scripts/test-map.tsv, so `select-tests.sh` still picks it for the same changes. Name the slowest files again from a fresh CI run before starting, since the list moves.

`later` until the user starts it: they asked to file it on 2026-12-06 and hold it until the v0.37.0 release is out.

**Done when:**
- No test file in a fresh CI run on the PR takes more than 180 s, and the PR body gives the before and after times of each file it touched, from CI.
- Every check the old files made is still made, under the same name: the PR body lists the `ok` lines before and after, and they match.
- `scripts/select-tests.sh` picks the new files for the changes it picked the old ones for.
