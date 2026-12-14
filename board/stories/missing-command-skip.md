---
kind: code
status: blocked
epic: stages-and-releases
risk: high
depends_on: [tag-run-select]
needs: tag-run-select: tests/tag_run_test.sh, which gains the missing-command case.
touches: [tests/diff_run.sh:the missing-command skip, tests/swarm_commands.sh:the header's list of sourcers, tests/diff_run_skip_test.sh, tests/diff_allow_test.sh:the harness copy, tests/diff_base_test.sh:the harness copy, tests/diff_run_hooks_test.sh:the harness copy, tests/diff_run_order_test.sh:the harness copy, tests/diff_run_test.sh:the harness copy, tests/tag_run_test.sh:the missing-command case, docs/port/tests.tsv, scripts/test-map.tsv, scripts/allow/README.md:§ The stage run - the missing-command skip]
estimate_lines: 200
easy: false
---

# A stage run names, and does not compare, a fixture whose command only tree b has

Needs tag-run-select: tests/tag_run_test.sh, which gains one case. Under --stage (with neither --only nor --base), tests/diff_run.sh skips a fixture's compare only when one of two holds, read from tree b's FX_CMD once both builds have run: (a) a word is `<tree>/bin/swarm.sh` and the word right after it is a command tree b's list has and tree a's lacks; (b) a word is `<tree>/<path>` and the path exists (-e) in tree b and not in tree a. Every other shape runs and compares as today: a wrapper given swarm.sh as an argument (tests/diff_fixtures_lead_prs.sh:50), a number, a path or nothing after swarm.sh (tests/diff_fixtures_stacked_git.sh:150, tests/diff_fixtures_test_running.sh:154), a command inside a bash -c string, a path neither tree has, and bin/gh-shim, a directory on both. The lists come from swarm_commands <tree> (tests/swarm_commands.sh:12-32), read once for each tree before any fixture runs. A failed read on either tree stops the run with exit 2. Both trees build and run as today, since FX_CMD exists only once a build has run (tests/diff_run.sh:514-527). A BUILD-FAIL stays exit 2, never a skip, and a skipped fixture adds no DIFF, MISSING or red. The skipped fixtures are named on one line, `skipped (no such command in tree a): <fixture> ...`, or `skipped (no such command in tree a): none`. That line is distinct from diff_allow.py's `skipped (in tree a):` (tests/diff_allow.py:540-541, pinned at tests/diff_allow_test.sh:202-211). Today a missing command shows as an exit and stderr DIFF (tests/diff_run.sh:914-942). The five tests that copy tests/diff_run.sh copy tests/swarm_commands.sh too: tests/diff_allow_test.sh:44, tests/diff_base_test.sh:49, tests/diff_run_hooks_test.sh:45, tests/diff_run_order_test.sh:53 and tests/diff_run_test.sh:54. Add diff_run.sh to the header's list of who sources swarm_commands.sh. tests/port_tests_list_test.sh must pass: if the new source gives the tests that name diff_run.sh a new reach, their docs/port/tests.tsv rows change in this PR. Against today's tag nothing is skipped: the dispatch arms, early case and markers give the same 207 commands on v0.47.2 and on origin/main 287caff76, with no difference between the lists. Risk high: a wrong skip hides a difference from the stage exit.

**Done when:**
- New tests/diff_run_skip_test.sh, on two stand-in trees where tree a lacks command `x` and file bin/y.sh: under --stage, fx_x (`bash <tree>/bin/swarm.sh x`) and fx_path (`<tree>/bin/y.sh`) are on the skipped line with no DIFF, and the run exits 0. fx_same, whose command both trees have and whose output differs, is red. A wrapper fixture shaped like tests/diff_fixtures_lead_prs.sh:50, one like tests/diff_fixtures_stacked_git.sh:150, and one naming a directory both trees have each run and are red on a difference. With nothing skipped the line ends `none`.
- The same fx_x under --base runs and is red, as on main.
- A tree a whose bin/swarm.sh has no dispatch arms makes the run exit 2 naming it, with no fixture skipped. The reader changed to give an empty list for tree a, and the check changed to always find the command, each turn a case red. FAIL lines in the PR body.
- tests/tag_run_test.sh: a new fixture whose command the tag tree lacks is on the skipped line, and the tag run is green.
- make test TESTS= runs the five copying tests, tests/port_tests_list_test.sh, tests/tag_run_test.sh and tests/diff_run_skip_test.sh, all green.
- The PR quotes one dispatch of diff-run.yml on its head with stage=3 and from=v0.47.2: its skipped line ends `none`. Its other results are not this story's.
- scripts/allow/README.md § The stage run names the line and the two shapes.
