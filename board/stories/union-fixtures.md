---
kind: code
status: blocked
epic: port-merge-base
port: true
depends_on: [diff-run-shards, readers-exit, port-wait-pr]
needs: diff-run-shards: this story waits on it, as both edit the same part (v041-fixes-speed). the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [tests/merge_fixture.sh:union rig, tests/merge_base_moved_test.sh:union rig, tests/diff_fixtures_merge_union.sh, .github/workflows/diff-run.yml:ten-run step]
estimate_lines: 220
easy: false
---

# Merge's own merge of the base, for a conflict only in list files, has differential fixtures

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. Tests only, on the bash (P2's tests-only PR). The union rig (a local bare origin and a stub gpg) lives inside tests/merge_base_moved_test.sh (:221-264). Move it into tests/merge_fixture.sh, so the test and the fixtures share one copy, and have the test call it there. New tests/diff_fixtures_merge_union.sh, which the diff-run job's ten-run step loads too: through `swarm.sh merge <PR URL>`, (1) a 422 conflict only in an append-only list file, resolved by merge's own signed commit and push (`resolved:`, then `base merged:`, base-resolved before base-merged in events.tsv); (2) a conflict in another file (`not resolved:` and the refusal); (3) the same list-file conflict with GitHub's merge already on the branch (the pull-first wording); (4) a push origin refuses. Each records stdout, stderr, the exit code, events.tsv, the gh calls and the pushed commit's parents and trailers.

From the plan PR's codex pass: CI's ten-run step sources only diff_fixtures_merge.sh, so this story also changes that step to run the union fixtures, listed in touches.

**Done when:**
- tests/merge_base_moved_test.sh passes with the rig read from tests/merge_fixture.sh, and no copy of the rig is left in it.
- tests/diff_run.sh --base <base> HEAD is clean for every fixture in tests/diff_fixtures_merge_union.sh, and the diff-run job's ten-run step lists them and is clean.
- For each fixture, a worktree copy without .git with the rule it observes broken (the list-file check, -S dropped, base-resolved logged after base-merged, the added-lines check) makes tests/diff_run.sh against the unbroken tree go red on it; the PR quotes the FAIL lines.
- shellcheck and make check pass.
