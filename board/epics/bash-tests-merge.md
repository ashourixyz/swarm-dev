---
status: active
parent: no-more-bash
depends_on: []
---

# The bash tests of merging, CI, pull requests, board writes, tidy and upgrade are gone, and Go checks what only they did

54 files, 11,571 lines. Go already catches most of what they check: about 121 cases have no Go test, and about 35 of those need the whole program.

**Done when:**
1. Each file on the list below is gone.
2. Each case that had no Go test has one, in the package that holds its rule. Only a case about the whole program starts it.
3. For each case it moves, the PR shows a break in the product that both the bash test and the Go test catch.
4. No package's tests run past 5 min in one CI job, and CI stays inside the parent's times: each PR gives the time before and after.

**Out of scope:** the tests of the starter, the hooks, the test runner and the CI scripts.
**Constraints:** The parent's Constraints hold here. The survey's rows are in `.swarm/no-more-bash/` on the lead's machine: the plan copies what a builder needs into each story. A `cmd/swarm` test goes in a file named after its subject, so this epic and its siblings do not edit one file.
**Areas:** the files below, internal/merge:tests, internal/boardpr:tests, internal/waitpr:tests, internal/tidy:tests, internal/finishsafe:tests, internal/upgrade:tests, scripts/test-map.tsv:their rows, .github/workflows/go.yml:go-checks-shard
**Your part:** none.

**Files** (each is `tests/<name>_test.sh`): board_lock, board_pr, board_pr_bounds, board_pr_kinds, board_readme, board_state, board_state_readers, board_worktree_guard, ci_gate_cases, ci_health_limit, finish, fix_lock, gh_cache, gh_conditional, gh_graphql_polls, gh_rate_backoff, grant_pinned_head, merge, merge_asked, merge_base_accept, merge_ci_budget, merge_costs_setting, merge_freeze, merge_protected_setting, merge_pull_forward, pr_removes_story, pull_bounds, queue_dropped, reconcile_arms, reconcile_combined, reconcile_lock, reconcile_pull, reconcile_read_bounds, record_lock, repo_name_cache, restore_entry, stacked, stacked_restack, state_lock, status_old_version, tidy_board, tidy_lead, tidy_origin, tidy_worktrees, upgrade, upgrade_backlog, upgrade_detached, upgrade_mixed, version_ref, wait_pr, wait_pr_cache, wait_pr_expected, wait_pr_new_head, writer_bounds.
