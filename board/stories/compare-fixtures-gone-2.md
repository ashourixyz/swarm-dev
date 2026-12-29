---
kind: code
status: blocked
port: true
epic: port-leftovers
depends_on: [comparison-run-gone]
needs: comparison-run-gone (tests/diff_run.sh, which ran these fixtures, is gone)
touches: [tests/diff_fixtures_overlap.sh, tests/diff_fixtures_path_hash_body.sh, tests/diff_fixtures_plan_unasked.sh, tests/diff_fixtures_plugin_own.sh, tests/diff_fixtures_pr_fetch.sh, tests/diff_fixtures_pr_words.sh, tests/diff_fixtures_project_rules.sh, tests/diff_fixtures_protected.sh, tests/diff_fixtures_ready_tell.sh, tests/diff_fixtures_reconcile_body.sh, tests/diff_fixtures_red_scan.sh, tests/diff_fixtures_release_confirm.sh, tests/diff_fixtures_release_docs.sh, tests/diff_fixtures_release_grant.sh, tests/diff_fixtures_release_upgrade.sh, tests/diff_fixtures_reset.sh, tests/diff_fixtures_restack.sh, tests/diff_fixtures_retire.sh, tests/diff_fixtures_retired.sh, tests/diff_fixtures_review_body.sh, tests/diff_fixtures_review_checklist.sh, tests/diff_fixtures_review_unread.sh, tests/diff_fixtures_role.sh, tests/diff_fixtures_run_times.sh, tests/diff_fixtures_split_critic.sh, tests/diff_fixtures_stacked.sh, tests/diff_fixtures_stacked_git.sh, tests/diff_fixtures_state.sh, tests/diff_fixtures_status_body.sh, tests/diff_fixtures_story_note.sh, tests/diff_fixtures_story_readers.sh, tests/diff_fixtures_story_refusals.sh, tests/diff_fixtures_storyprs.sh, tests/diff_fixtures_storytext.sh, tests/diff_fixtures_stuck_body.sh, tests/diff_fixtures_swarms_body.sh, tests/diff_fixtures_tab_pane.sh, tests/diff_fixtures_touches_rows.sh, tests/diff_fixtures_unblock.sh, tests/diff_fixtures_wait_forms.sh, tests/diff_fixtures_watch.sh, tests/diff_fixtures_watch_merged.sh, tests/diff_fixtures_where_body.sh, scripts/test-map.tsv:fixtures half 2]
estimate_lines: 3500
easy: false
---

# Delete the comparison fixtures nothing else runs, half 2 of 2

Needs comparison-run-gone: once tests/diff_run.sh is gone, only the speed run sources fixtures, and it names none of these.

Take the tests/diff_fixtures_*.sh rows docs/port-leftovers/tools.tsv marks `delete`, sorted by path: the last 42. A fixture never held a right answer, it only gave the old and new tree the same input. So for each one, name the test that runs the same command to the same outcome. `covered_by` that starts `maybe:` is a guess: read it. Where no test does, add the smallest Go test that does, before you delete the fixture.

swarm.sh merge matches a changed tests/ path against `touches` exactly, with no wildcard. If the work needs a tests/ file that is not listed, tell the conductor, who adds it in a board PR.

**Done when:**
- The PR has one line for each deleted file: its test, and whether that test was there or is new.
- For 5 of them, spread over the half, the PR shows the break and the named test failing.
- `tests/speed_run.sh` still runs, and CI is green.
