---
kind: code
status: blocked
epic: port-merge-base
port: true
depends_on: [readers-exit, port-wait-pr]
needs: the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_dropped.sh:merge hold fixtures, tests/diff_fixtures_dropped.sh:merges-only fixtures, docs/port/tests.tsv:tests/dropped_lines_test.sh row]
estimate_lines: 290
easy: false
---

# Merge's dropped-lines hold, the merges-only check of review --head and merge --head, and dropped-lines' stop exit have differential fixtures

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. Tests only, on the bash. Add fixtures to tests/diff_fixtures_dropped.sh, on its dropped_project and the merge fixture's project. Through `swarm.sh merge`: a commit list with no merge (passes with no fetch); a list whose only merge is an octopus (more than one parent, held unchecked: reuse fx_dropped_merge_unchecked, tests/diff_fixtures_dropped.sh:172, if it covers it); a list without the pinned head while gh pr view reads another head (passes), the same head (held unchecked, with `yet`) and fails (held unchecked, with no `yet`); PR_COMMITS_MAX commits listed (held unchecked); refs/pull/<n>/head at another commit (refused for a new review, no hold); a hold on the story route, whose protected: record the fixture reads back. Through `swarm.sh merge --head <reviewed>` and `swarm.sh review --head`: a head that adds only git's clean merges of the base (accepted), one whose merge's remerge-diff is not empty but the PR's own diff is the same (carried), and one with a commit of its own (refused). Both again from a project whose clone path holds a space, on success and on a refusal. The public command: a stop after the argument check (an origin that is not the repo's) exits 2 and leaves no refs/swarm/dropped-lines ref. Keep the eight fixtures there as they are. docs/port/tests.tsv: tests/dropped_lines_test.sh's row drops its stale py reach, since the file starts no python3 and sources no bin/lib.

**Done when:**
- tests/diff_run.sh --base <base> HEAD is clean for every fixture in tests/diff_fixtures_dropped.sh.
- Each fixture with a clone path holding a space leaves no refs/swarm/dropped-lines ref, on success and on a refusal.
- For each new fixture, a worktree copy without .git with the rule it observes broken (the no-merge pass, parents == 2 for > 1, `yet` on a failed read, the moved-head refusal, the PR_COMMITS_MAX hold, the remerge-diff check, the carry) makes tests/diff_run.sh against the unbroken tree go red on it; the PR quotes the FAIL lines.
- tests/port_tests_list_test.sh passes with the changed row; shellcheck and make check pass.
