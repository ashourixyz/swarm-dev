---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [.github/workflows/diff-run.yml, scripts/diff-run-branches.sh, scripts/diff-run-result.sh, scripts/stage-from.sh, scripts/tag-run-pr.sh, scripts/tag-run.sh, tests/diff_allow.py, tests/diff_allow_test.sh, tests/diff_base_test.sh, tests/diff_run.sh, tests/diff_run_branches_test.sh, tests/diff_run_hooks_test.sh, tests/diff_run_order_test.sh, tests/diff_run_part10_test.sh, tests/diff_run_part11_test.sh, tests/diff_run_part12_test.sh, tests/diff_run_part2_test.sh, tests/diff_run_part3_test.sh, tests/diff_run_part4_test.sh, tests/diff_run_part5_test.sh, tests/diff_run_part6_test.sh, tests/diff_run_part7_test.sh, tests/diff_run_part8_test.sh, tests/diff_run_part9_test.sh, tests/diff_run_skip_test.sh, tests/diff_run_test.sh, tests/nopy_list.txt, tests/nopy_part10_test.sh, tests/nopy_part11_test.sh, tests/nopy_part12_test.sh, tests/nopy_part2_test.sh, tests/nopy_part3_test.sh, tests/nopy_part4_test.sh, tests/nopy_part5_test.sh, tests/nopy_part6_test.sh, tests/nopy_part7_test.sh, tests/nopy_part8_test.sh, tests/nopy_part9_test.sh, tests/nopy_test.sh, scripts/stage-from.txt, tests/tag_run_test.sh, tests/stage_from_test.sh, tests/pr_base_test.sh, tests/board_only_test.sh, tests/ci_gate_cases_test.sh, tests/concurrency_check_test.sh, tests/config_test.sh, tests/env_allowlist_test.sh, tests/merge_rules_test.sh, tests/resume_report_test.sh, tests/select_tests_test.sh, tests/speed_run.sh, tests/speed_run_test.sh, tests/swarm_commands.sh, tests/test_helpers.sh, tests/test_helpers_test.sh, tests/test_shard_test.sh, tests/lint_test.sh, tests/doc_check_test.sh, tests/dropped_holds_cases/allow-list.case, tests/dropped_holds_cases/diff-merge-fixtures.case, tests/dropped_holds_cases/diff-run-core.case, tests/dropped_holds_cases/diff-run-hooks.case, tests/dropped_holds_cases/diff-run-order.case, tests/dropped_holds_cases/inventory.tsv, tests/dropped_holds_cases/README.md, tests/port_names_test.sh, tests/skill_test.sh, tests/dropped_holds_cases/port-map-floor.case, scripts/lint, scripts/test.sh:SLOW, scripts/test-map.tsv:comparison run, scripts/board-only.sh, scripts/select-tests.sh:diff, Makefile, AGENTS.md:comparison run, commands/swarm.md:diff-run]
estimate_lines: 9000
easy: false
---

# Delete the comparison run, its tests and the no-Python list

Needs nothing. The user agreed the list in docs/port-leftovers/tools.tsv; the epic quotes the yes. This is steps 1 to 5 of tools.md's order in one PR, without scripts/allow/, since the files read only each other.

Delete what tools.tsv marks `delete` in tests/ (but the diff_fixtures files), scripts/ and .github/workflows/, and the tests and files tools.md's steps 1 to 4 name with them. Before you delete a test, `git grep` its name and mend each reader. Keep every tests/diff_fixtures_*.sh the speed run sources, and leave the fixtures marked `delete` to the fixture stories. The speed run stays and must still pass.

Add one check to scripts/lint: it fails when a file in bin/ or hooks/ calls python3, awk, sed, perl or curl. A call that is there today and must stay (bin/binary.sh's download) is named in the check with its reason.

swarm.sh merge waits on a workflow only when the base runs it for pull requests: say in the PR how you know this PR's own merge does not wait on a run that never comes. Change no required check.

swarm.sh merge matches a changed tests/ path against `touches` exactly, with no wildcard. If the work needs a tests/ file that is not listed, tell the conductor, who adds it in a board PR.

**Done when:**
- `git grep` finds no reader of a deleted file but board/, docs/port-leftovers/ and the header comments of the fixtures that stay or go later; the PR shows the command.
- The new lint check fails on a scratch python3 call in bin/ and in hooks/, and passes without it.
- Every part of tests/diff_run_test.sh, tag_run_test.sh, stage_from_test.sh and pr_base_test.sh that checks something still shipped has another test named in the PR that fails when it breaks; the rest checked only deleted code.
- CI is green, and the PR body gives CI's job count and the slowest test-shard's seconds before and after.
