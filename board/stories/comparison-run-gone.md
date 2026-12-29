---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/nopy_*, tests/diff_run.sh, tests/diff_run_*_test.sh, tests/diff_run_test.sh, tests/diff_allow.py, tests/diff_allow_test.sh, tests/diff_base_test.sh, .github/workflows/diff-run.yml, scripts/tag-run.sh, scripts/tag-run-pr.sh, scripts/stage-from.sh, scripts/stage-from.txt, scripts/diff-run-branches.sh, scripts/diff-run-result.sh, tests/tag_run_test.sh, tests/stage_from_test.sh, tests/pr_base_test.sh, tests/dropped_holds_cases, scripts/lint, scripts/test.sh:SLOW, scripts/test-map.tsv, scripts/board-only.sh, tests/board_only_test.sh, Makefile, AGENTS.md, commands/swarm.md]
estimate_lines: 9000
easy: false
---

# Delete the comparison run, its tests and the no-Python list

Needs nothing. The user agreed the list in docs/port-leftovers/tools.tsv; the epic quotes the yes. This is steps 1 to 5 of tools.md's order in one PR, without scripts/allow/, since the files read only each other.

Delete what tools.tsv marks `delete` in tests/ (but the diff_fixtures files), scripts/ and .github/workflows/, and the tests and files tools.md's steps 1 to 4 name with them. Before you delete a test, `git grep` its name and mend each reader. Keep every tests/diff_fixtures_*.sh the speed run sources, and leave the fixtures marked `delete` to the fixture stories. The speed run stays and must still pass.

Add one check to scripts/lint: it fails when a file in bin/ or hooks/ calls python3, awk, sed, perl or curl. A call that is there today and must stay (bin/binary.sh's download) is named in the check with its reason.

swarm.sh merge waits on a workflow only when the base runs it for pull requests: say in the PR how you know this PR's own merge does not wait on a run that never comes. Change no required check.

**Done when:**
- `git grep` finds no reader of a deleted file but board/, docs/port-leftovers/ and the comments the later stories own; the PR shows the command.
- The new lint check fails on a scratch python3 call in bin/ and in hooks/, and passes without it.
- Every part of tests/diff_run_test.sh, tag_run_test.sh, stage_from_test.sh and pr_base_test.sh that checks something still shipped has another test named in the PR that fails when it breaks; the rest checked only deleted code.
- CI is green, and the PR body gives CI's job count and the slowest test-shard's seconds before and after.
