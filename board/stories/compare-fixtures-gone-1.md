---
kind: code
status: blocked
port: true
epic: port-leftovers
depends_on: [comparison-run-gone]
needs: comparison-run-gone (tests/diff_run.sh, which ran these fixtures, is gone)
touches: [tests/diff_fixtures_agent_state.sh, tests/diff_fixtures_base_ci.sh, tests/diff_fixtures_base_moved.sh, tests/diff_fixtures_base_union.sh, tests/diff_fixtures_base_update.sh, tests/diff_fixtures_board_worktree.sh, tests/diff_fixtures_clash.sh, tests/diff_fixtures_close_cut.sh, tests/diff_fixtures_close_idle_start.sh, tests/diff_fixtures_close_pane.sh, tests/diff_fixtures_codex_web.sh, tests/diff_fixtures_conduct.sh, tests/diff_fixtures_conduct_brief.sh, tests/diff_fixtures_contents.sh, tests/diff_fixtures_costs_diff.sh, tests/diff_fixtures_dataset_cmd.sh, tests/diff_fixtures_dialog.sh, tests/diff_fixtures_dropped_body.sh, tests/diff_fixtures_epic_env.sh, tests/diff_fixtures_fix_notes.sh, tests/diff_fixtures_flow_review_wait.sh, tests/diff_fixtures_go_paths.sh, tests/diff_fixtures_handover_body.sh, tests/diff_fixtures_hld.sh, tests/diff_fixtures_idle_builder.sh, tests/diff_fixtures_lead_bases.sh, tests/diff_fixtures_lead_heads.sh, tests/diff_fixtures_lead_label.sh, tests/diff_fixtures_lead_plans.sh, tests/diff_fixtures_lists.sh, tests/diff_fixtures_merge_after.sh, tests/diff_fixtures_merge_base.sh, tests/diff_fixtures_merge_readers.sh, tests/diff_fixtures_merge_routes.sh, tests/diff_fixtures_merge_union.sh, tests/diff_fixtures_merges_only.sh, tests/diff_fixtures_net_read.sh, tests/diff_fixtures_next_front.sh, tests/diff_fixtures_notes.sh, tests/diff_fixtures_oosf_body.sh, tests/diff_fixtures_origin.sh, tests/diff_fixtures_outcomes_join.sh, tests/diff_fixtures_outcomes_rows.sh, tests/diff_fixtures_grants.sh, tests/diff_fixtures_outcomes_cmd.sh, tests/diff_fixtures_pull_forward.sh, tests/diff_fixtures_step_up.sh, tests/merge_base_moved_test.sh, tests/merge_fixture.sh, scripts/test-map.tsv:fixtures half 1]
estimate_lines: 3500
easy: false
---

# Delete the comparison fixtures nothing else runs, half 1 of 2

Needs comparison-run-gone: once tests/diff_run.sh is gone, only the speed run sources fixtures, and it names none of these.

Take the tests/diff_fixtures_*.sh rows docs/port-leftovers/tools.tsv marks `delete`, sorted by path: the first 43. A fixture never held a right answer, it only gave the old and new tree the same input. So for each one, name the test that runs the same command to the same outcome. `covered_by` that starts `maybe:` is a guess: read it. Where no test does, add the smallest Go test that does, before you delete the fixture.

swarm.sh merge matches a changed tests/ path against `touches` exactly, with no wildcard. If the work needs a tests/ file that is not listed, tell the conductor, who adds it in a board PR.

**Done when:**
- The PR has one line for each deleted file: its test, and whether that test was there or is new.
- For 5 of them, spread over the half, the PR shows the break and the named test failing.
- `tests/speed_run.sh` still runs, and CI is green.
