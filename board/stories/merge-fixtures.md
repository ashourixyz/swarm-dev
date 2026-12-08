---
kind: code
status: blocked
epic: port-merge
port: true
depends_on: [diff-run-shards, lead-pr-merge-route, union-fixtures, base-fixtures, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: diff-run-shards: this story waits on it, as both edit the same part (v041-fixes-speed). lead-pr-merge-route: the --lead route and its refusals, which fx_merge_lead and fx_merge_lead_human run (https://github.com/ashourixyz/swarm-dev/pull/1416). union-fixtures and base-fixtures: their edits of .github/workflows/diff-run.yml's ten-run step, which this extends.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_merge_routes.sh, .github/workflows/diff-run.yml:ten-run step]
estimate_lines: 290
easy: false
---

# Tests-only: differential fixtures for merge's refusals, its queue cases, the admin recheck and the --lead route

Needs lead-pr-merge-route (the --lead route and its refusals), union-fixtures and base-fixtures (their edits of diff-run.yml's ten-run step, which this extends). Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. P2's tests come first, on the bash. New tests/diff_fixtures_merge_routes.sh, in tests/diff_fixtures_merge.sh's pattern (merge_fixture.sh's project, every stub answer fixed). Each fixture states the contract it pins and the rule whose break makes it differ: fx_merge_usage (--upgrade without --release: the usage line, no gh call; break: --upgrade taken on the story route); fx_merge_clash (--board with --release: `--board and --release do not go together`; break: the clash check dropped); fx_merge_not_review (a story listing the URL that is ready: `<slug> is ready, not review`, last read the PR view; break: the in-review check dropped); fx_merge_board_root (--board with the board at the project root and a file outside the board's paths, refused naming it; break: on_board_paths skipped); fx_merge_grant_refused (merge = human, no HLD granting merge: the waits line; break: the grant step skipped); fx_merge_release_queue (--release on a queued base while another PR is queued: release_queue_empty refuses, the lock kept to the end; break: the queue-empty check skipped); fx_merge_queue_bad (the queue merges another head: the merge line, reconcile, exit 1; break: QUEUE_BAD never set); fx_merge_admin_recheck (merge_admin = on, the base moved: ci_gate admin read again on the new head; break: the recheck dropped); fx_merge_lead (a green lead PR merges through --lead, its lead line recorded; break: lead_pr's record dropped); fx_merge_lead_human (--lead under merge = human is refused, no pr merge; break: the human refusal skipped). FX_CALLS only proves a call was made (tests/diff_run.sh:43), so each held or refused fixture sets FX_CALLS to its last read, and the calls stream compared against the bash shows any later pr merge as a difference. CI's ten-run step runs only tests/diff_fixtures_merge.sh (.github/workflows/diff-run.yml:73-74): extend it to this file too, as union-fixtures does for its own. Lock contention and a signal mid-queue stay with merge-lock-go's and merge-queue-go's Go tests and tests/merge_queue_test.sh: the run takes one tree at a time and sends no signal.

**Done when:**
- tests/diff_run.sh --base origin/main HEAD is clean for every fixture in tests/diff_fixtures_merge_routes.sh, each FX_CALLS met.
- The ten-run step in .github/workflows/diff-run.yml names this file, and a local tests/diff_run.sh --times 10 HEAD HEAD over its fixtures is clean.
- Each of the ten fixtures differs on a worktree copy without .git with its own named rule broken in the tree under test; the PR quotes one diff line per fixture.
- scripts/select-tests.sh --run passes.
