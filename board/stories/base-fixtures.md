---
kind: code
status: blocked
epic: port-merge-base
port: true
depends_on: [diff-run-shards, readers-exit, port-wait-pr]
needs: diff-run-shards: this story waits on it, as both edit the same part (v041-fixes-speed). the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_merge_base.sh, .github/workflows/diff-run.yml:the ten-run step]
estimate_lines: 290
easy: false
---

# The base update and the wait on the head it made have differential fixtures

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. Tests only, on the bash; nothing under bin/ changes (P2's tests-only PR). No differential fixture reaches the base update today (tests/diff_fixtures_merge.sh has six, none with a moved base). New tests/diff_fixtures_merge_base.sh, on tests/merge_fixture.sh's project, gh stub and real-origin mode. Each fixture runs the tree's `swarm.sh merge <PR URL>` on story s's PR after its base moved, and records stdout, stderr, the exit code, events.tsv and the gh calls (FX_CALLS). Fixtures: (1) the base gained only board paths, in the board's own repo: the head merges as it is; (2) the same gain in another repo: the base is merged in; (3) a compare that fails; (4) GitHub's merge accepted (web-flow, verified, parents right, merged mode clean), CI green on it, the new head merged, with the `pulled:` line for a clean worktree at the old head; (5) a worktree with uncommitted changes, whose builder is nudged (herdr stub); (6) a tell that fails (the warning line); (7) a new head GitHub did not make (committer not web-flow): `base merge unchecked:`; (8) an update-branch request that fails with no 422; (9) the new head red; (10) no workflow run while the base moved again, so a second round runs; (11) the PR merged elsewhere during the wait; (12) the PR's head moved during the wait; (13) the base still moving after MERGE_BASE_ROUNDS rounds. The union's fixtures are union-fixtures'. Reuse merge_fixture.sh's stubs, and copy none of diff_fixtures_merge.sh's six. CI repeats only tests/diff_fixtures_merge.sh ten times (.github/workflows/diff-run.yml:140-146), so that step also loads this file's fixtures.

**Done when:**
- tests/diff_run.sh --base <base> HEAD is clean for every fixture in tests/diff_fixtures_merge_base.sh.
- The diff-run job's ten-run step lists this file's fixtures in its log and is clean.
- The PR lists each fixture with the exit code and the last stdout line it records.
- For each fixture, a worktree copy without .git with the rule it observes broken (the own-repo check, the web-flow check, the round cap, base_pr_now's MERGED read, the no-workflow-run rule, the dirty-worktree check and so on) makes tests/diff_run.sh against the unbroken tree go red on it; the PR names each break and quotes the FAIL lines.
- shellcheck and make check pass.
