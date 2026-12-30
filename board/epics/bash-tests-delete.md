---
status: active
parent: no-more-bash
depends_on: []
---

# The bash tests that Go tests already cover are gone

The survey found 53 files, 10,522 lines, whose every case a named Go test catches or that check something gone. A second read then tried to refute each one. Four of them check bash that stays or the bash runner, so they moved to bash-tools-out: this epic deletes 49 files, 9,475 lines.

**Done when:**
1. Each file on the list below is deleted, and its PR names, case by case, the Go test that catches it.
2. For each file, the PR breaks the product once for each rule it checked and shows that Go test going red. A case that fails this is written in Go in the same PR, or its file is taken off this list and named in one of the four moving epics or in bash-tools-out.
3. CI is green, and nothing names a deleted file but scripts/test-map.tsv and the files sibling epics edit or delete, which each story lists. bash-tools-out clears those.

**Out of scope:** files with a case only the bash catches.
**Constraints:** The parent's Constraints hold here. The survey's rows are in `.swarm/no-more-bash/` on the lead's machine: the plan copies what a builder needs into each story.
**Areas:** the files below
**Your part:** agree the list.

**Files** (each is `tests/<name>_test.sh`): bg_running, board_rel, close_arms, dataset, epic_codex, epic_overlap, epic_reconcile, events_tail_flow, events_tail_lead, events_tail_merge, exact_names, fail_lines, flow_sections, herdr_events, ladder_top_rung, lib_path, log_finding, merge_admin, merge_base_update, merge_board_root, merge_lock, merge_requeue, merge_rules, merge_rules_own_release, merge_rules_who, merge_waiter, non_fix_cache, outcome_scan, poll_cache_lock, pr_contents, reader_lists, reconcile_pr_ends, report_snapshot, retro_findings, retro_incidents, retro_recurring, review_head, sonnet_easy, stacked_status, step_up_signal, subagent_cost, tell_arms, unblock_scan, upgrade_merge_hold, wait_lead, wait_lead_drive, wait_lead_outage, wait_locks_mixed, where.
