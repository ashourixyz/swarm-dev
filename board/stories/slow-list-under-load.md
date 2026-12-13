---
kind: chore
status: ready
touches: [Makefile:SLOW]
estimate_lines: 5
---

# Add the three test files most often killed at their limit to SLOW

Found in the v0.46.0 retro. Between v0.45.0 and v0.46.0, builders' local runs killed test files at their limit 79 times (`swarm.sh retro --since v0.45.0`'s reaped list). Most kills came at load averages of 25 to 113 on 14 cores. Three files not in the Makefile's SLOW list account for 44 of them, each killed at the 600 s TEST_FILE_TIMEOUT: tests/epic_briefs_test.sh 23, tests/board_pr_test.sh 11 and tests/nopy_test.sh 10. tests/diff_run_test.sh, already in SLOW, was killed 14 times at 1800 s.

Change: add tests/epic_briefs_test.sh, tests/board_pr_test.sh and tests/nopy_test.sh to SLOW in the Makefile, so each gets three times the limit and starts first.

**Done when:**
- (1) SLOW in the Makefile lists the three files, in the list's order.
- (2) CI's test job passes.
